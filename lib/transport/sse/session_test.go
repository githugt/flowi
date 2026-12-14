// SPDX-License-Identifier: Apache-2.0

package sse_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/sse"
)

// Before: an event stream could only be read for a fixed count of events and then it was gone.
func TestOpen_Given_a_stream_that_goes_on_Then_events_that_arrive_between_asks_are_held_and_the_stream_stays_open(t *testing.T) {
	// Arrange
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: one\n\n"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
			_, _ = w.Write([]byte("event: tick\ndata: two\n\n"))
			w.(http.Flusher).Flush()
		case <-r.Context().Done():
			return
		}
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	sess, err := sse.New().Open(t.Context(), transport.Operation{Server: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	// Act
	first, err1 := sess.Receive(t.Context(), transport.Receive{Timeout: 5 * time.Second})
	close(release)
	second, err2 := sess.Receive(t.Context(), transport.Receive{Timeout: 5 * time.Second})

	// Assert
	if err1 != nil || err2 != nil || string(first[0].Body) != "one" || string(second[0].Body) != "two" || second[0].Type != "tick" {
		t.Fatalf("first %+v %v, second %+v %v", first, err1, second, err2)
	}
}

func TestOpen_Given_the_server_ends_the_stream_Then_what_was_held_is_read_and_then_the_end_is_said(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: last\n\n"))
	}))
	t.Cleanup(srv.Close)
	sess, err := sse.New().Open(t.Context(), transport.Operation{Server: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	got, err := sess.Receive(t.Context(), transport.Receive{Count: 2, Timeout: 5 * time.Second})

	if len(got) != 1 || string(got[0].Body) != "last" || err == nil || !strings.Contains(err.Error(), "closed the event stream") {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestOpen_Given_a_refused_stream_or_a_send_Then_each_says_why(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusUnauthorized) }))
	t.Cleanup(refusing.Close)
	open := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(open.Close)

	_, refused := sse.New().Open(t.Context(), transport.Operation{Server: refusing.URL})
	sess, err := sse.New().Open(t.Context(), transport.Operation{Server: open.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, sendErr := sess.Send(t.Context(), transport.Message{Body: []byte("x")})
	closeErr := errors.Join(sess.Close(), sess.Close())

	if refused == nil || !strings.Contains(refused.Error(), "401") {
		t.Errorf("refused: %v", refused)
	}
	if sendErr == nil || closeErr != nil {
		t.Errorf("send %v close %v", sendErr, closeErr)
	}
}

func TestSession_Unread_should_count_the_events_no_receive_has_taken(t *testing.T) {
	// Before: nothing said how many events a stream held when it was closed, so a flow that never read them could not be told.
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: one\n\ndata: two\n\ndata: three\n\n"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	sess, err := sse.New().Open(t.Context(), transport.Operation{Server: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	unread := sess.(transport.Unreader)

	// Act
	_, recvErr := sess.Receive(t.Context(), transport.Receive{Count: 1, Timeout: 5 * time.Second})
	deadline := time.Now().Add(5 * time.Second)
	for unread.Unread() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond) // real socket: the reader goroutine buffers events with no hook
	}

	// Assert
	if recvErr != nil || unread.Unread() != 2 {
		t.Fatalf("receive %v, unread %d, want 2", recvErr, unread.Unread())
	}
}
