// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/transport"
)

// echoServer answers every WebSocket frame with "echo: <frame>".
func echoServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }() // the test is over with this connection
		for {
			kind, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if err := c.Write(r.Context(), kind, append([]byte("echo: "), data...)); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// Before: a WebSocket request sent one message, waited for a count and closed: nothing could be typed to a live socket.
func TestOpenConnection_Given_a_websocket_request_Then_messages_go_and_come_over_one_connection_until_it_is_closed(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, err := w.NewAsyncRequest(w.Collections()[0].Manifest.ID, "chat/live", model.ProtocolWS)
	if err != nil {
		t.Fatal(err)
	}
	_, r, _ := w.requestFor(target)
	v := r.Versions[0]
	v.Async.Server = echoServer(t)
	v.Async.Send = &model.AsyncSend{Body: model.Body{Text: "hello"}}

	// Act
	kept, err := w.OpenConnection(t.Context(), target, v, SendOptions{Env: "local"})
	if err != nil {
		t.Fatal(err)
	}
	defer kept.Close()
	_, sendErr := kept.Session.Send(t.Context(), transport.Message{Body: []byte("one")})
	_, sendErr2 := kept.Session.Send(t.Context(), transport.Message{Body: []byte("two")})
	got, recvErr := kept.Session.Receive(t.Context(), transport.Receive{Count: 2, Timeout: 5 * time.Second})

	// Assert
	if sendErr != nil || sendErr2 != nil || recvErr != nil || len(got) != 2 || string(got[0].Body) != "echo: one" || string(got[1].Body) != "echo: two" {
		t.Fatalf("send %v %v receive %v got %+v", sendErr, sendErr2, recvErr, got)
	}
	if kept.Prefill != "hello" || !kept.CanSend || kept.Protocol != model.ProtocolWS {
		t.Errorf("kept %+v: the request's own message should prefill the composer, and the connection should send", kept)
	}
}

func TestOpenConnection_Given_a_request_that_is_not_a_message_request_or_cannot_be_kept_open_Then_it_says_so(t *testing.T) {
	w := demoWorkspace(t)
	col := w.Collections()[0].Manifest.ID
	plain, _ := w.NewRequest(col, "plain/http")
	_, pr, _ := w.requestFor(plain)
	queue, _ := w.NewAsyncRequest(col, "queue/orders", model.ProtocolSQS)
	_, qr, _ := w.requestFor(queue)
	qv := qr.Versions[0]
	qv.Async.Server = "https://sqs.eu-west-1.amazonaws.com/123/orders"

	_, plainErr := w.OpenConnection(t.Context(), plain, pr.Versions[0], SendOptions{})
	_, queueErr := w.OpenConnection(t.Context(), queue, qv, SendOptions{Env: "local"})

	if plainErr == nil || !strings.Contains(plainErr.Error(), "message request") {
		t.Errorf("plain: %v", plainErr)
	}
	if queueErr == nil {
		t.Error("a queue service was opened as a connection")
	}
}
