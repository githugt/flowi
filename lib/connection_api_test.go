// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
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
	target, err := w.Requests().NewAsync(w.Collections().List()[0].Manifest.ID, "chat/live", model.ProtocolWS)
	if err != nil {
		t.Fatal(err)
	}
	_, r, _ := w.requestFor(target)
	v := r.Versions[0]
	v.Async.Server = echoServer(t)
	v.Async.Send = &model.AsyncSend{Body: model.Body{Text: "hello"}}

	// Act
	kept, err := w.Sending().OpenConnection(t.Context(), target, v, SendOptions{Env: "local"})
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
	col := w.Collections().List()[0].Manifest.ID
	plain, _ := w.Requests().New(col, "plain/http")
	_, pr, _ := w.requestFor(plain)
	queue, _ := w.Requests().NewAsync(col, "queue/orders", model.ProtocolSQS)
	_, qr, _ := w.requestFor(queue)
	qv := qr.Versions[0]
	qv.Async.Server = "https://sqs.eu-west-1.amazonaws.com/123/orders"

	_, plainErr := w.Sending().OpenConnection(t.Context(), plain, pr.Versions[0], SendOptions{})
	_, queueErr := w.Sending().OpenConnection(t.Context(), queue, qv, SendOptions{Env: "local"})

	if plainErr == nil || !strings.Contains(plainErr.Error(), "message request") {
		t.Errorf("plain: %v", plainErr)
	}
	if queueErr == nil {
		t.Error("a queue service was opened as a connection")
	}
}

// Before: a connection kept open left nothing behind: its messages were gone when it closed.
func TestKeptFinish_Given_messages_were_sent_and_received_Then_they_are_the_latest_saved_response(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, err := w.Requests().NewAsync(w.Collections().List()[0].Manifest.ID, "chat/live", model.ProtocolWS)
	if err != nil {
		t.Fatal(err)
	}
	_, r, _ := w.requestFor(target)
	v := r.Versions[0]
	v.Async.Server = echoServer(t)
	kept, err := w.Sending().OpenConnection(t.Context(), target, v, SendOptions{Env: "local", Version: v.Label})
	if err != nil {
		t.Fatal(err)
	}
	defer kept.Close()
	sent, _ := kept.Session.Send(t.Context(), transport.Message{Body: []byte("one")})
	kept.Note(sent)
	got, _ := kept.Session.Receive(t.Context(), transport.Receive{Count: 1, Timeout: 5 * time.Second})
	kept.Note(got[0])

	// Act
	rec, err := kept.Finish(nil)

	// Assert
	if err != nil || rec == nil || len(rec.Messages) != 2 || rec.Messages[0].Direction != "sent" || rec.Messages[1].Body.Text != "echo: one" || rec.Outcome != "ok" {
		t.Fatalf("record %+v err %v", rec, err)
	}
	saved, ok := w.Responses().Last(target, v.Label)
	if !ok || len(saved.Messages) != 2 {
		t.Fatalf("saved %+v ok %v", saved, ok)
	}
	if again, _ := kept.Finish(nil); again != nil {
		t.Error("a second Finish recorded the connection again")
	}
}

func TestKeptFinish_Given_no_message_Then_nothing_is_recorded_and_a_lost_connection_is_an_error_outcome(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().NewAsync(w.Collections().List()[0].Manifest.ID, "chat/quiet", model.ProtocolWS)
	_, r, _ := w.requestFor(target)
	v := r.Versions[0]
	v.Async.Server = echoServer(t)
	kept, err := w.Sending().OpenConnection(t.Context(), target, v, SendOptions{Env: "local", Version: v.Label})
	if err != nil {
		t.Fatal(err)
	}
	defer kept.Close()

	rec, err := kept.Finish(nil)

	if rec != nil || err != nil {
		t.Fatalf("record %+v err %v", rec, err)
	}
	kept2, _ := w.Sending().OpenConnection(t.Context(), target, v, SendOptions{Env: "local", Version: v.Label})
	defer kept2.Close()
	kept2.Note(transport.Message{Direction: "received", Body: []byte("x")})
	lost, _ := kept2.Finish(errors.New("connection lost"))
	if lost == nil || lost.Outcome != "error" {
		t.Fatalf("record %+v", lost)
	}
}
