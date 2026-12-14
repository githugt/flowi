// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// requestEvents collects the views of one request as the window is sent them.
type requestEvents struct {
	mu    sync.Mutex
	views []bridge.RequestView
	got   chan struct{} // holds a token when a view came since the last wait
}

func (e *requestEvents) emit(name string, data any) {
	if v, ok := data.(bridge.RequestView); ok && name == "request" {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.views = append(e.views, v)
		select {
		case e.got <- struct{}{}:
		default:
		}
	}
}

func (e *requestEvents) take() []bridge.RequestView {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.views
	e.views = nil
	return out
}

// answer makes the next send of the backend come back with status.
func answer(b *vmtest.Backend, status int) {
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed,
		Record: &engine.Record{Status: status, Version: "1", RequestPath: "auth/login", Body: engine.Body{Text: `{"ok":true}`, JSON: map[string]any{"ok": true}}}}}
}

// sentAndSettled sends the request and returns every view the window got until the send was over.
func sentAndSettled(t *testing.T, app *bridge.App, events *requestEvents, node string, status int) []bridge.RequestView {
	t.Helper()
	app.Requests().Send(node, "")
	var got []bridge.RequestView
	timeout := time.After(10 * time.Second)
	for {
		got = append(got, events.take()...)
		if n := len(got); n > 0 && !got[n-1].Sending && answeredWith(got, status) {
			return got
		}
		select {
		case <-events.got:
		case <-timeout:
			t.Fatalf("the send did not finish: %d views", len(got))
			return nil
		}
	}
}

func answeredWith(views []bridge.RequestView, status int) bool {
	for _, v := range views {
		if v.Response != nil && v.Response.Code == strconv.Itoa(status) {
			return true
		}
	}
	return false
}

func openForSending(t *testing.T) (*bridge.App, *vmtest.Backend, *requestEvents, string) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	events := &requestEvents{got: make(chan struct{}, 1)}
	app := bridge.NewApp(b, bridge.NewInlineActor(), events.emit)
	app.Start(t.Context())
	var node string
	for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children {
		for _, leaf := range n.Children {
			if node == "" {
				node = leaf.ID
			}
		}
	}
	if _, err := app.Requests().Open(node); err != nil {
		t.Fatal(err)
	}
	return app, b, events, node
}

func TestRequestEvents_Given_a_send_Then_the_new_response_is_sent_to_the_window_once(t *testing.T) {
	// Before: every change during a send carried the whole response again.
	// Arrange
	app, b, events, node := openForSending(t)
	answer(b, 200)
	sentAndSettled(t, app, events, node, 200)
	answer(b, 201)
	events.take()

	// Act
	got := sentAndSettled(t, app, events, node, 201)

	// Assert
	carried := map[int]int{} // rev → how many views carried it
	last := 0
	for i, v := range got {
		switch {
		case v.Response != nil:
			carried[v.Response.Rev]++
			last = v.Response.Rev
		case v.ResponseKept == 0 || (last != 0 && v.ResponseKept != last):
			t.Errorf("view %d: no response, and names rev %d (the last sent was %d)", i, v.ResponseKept, last)
		}
	}
	if len(carried) != 1 || carried[last] != 1 {
		t.Errorf("responses carried, by rev: %v; want the new one, once", carried)
	}
}

func TestRequestEvents_Given_a_response_on_screen_When_it_is_shown_another_way_Then_it_is_sent_again(t *testing.T) {
	// Arrange
	app, b, events, node := openForSending(t)
	answer(b, 200)
	sentAndSettled(t, app, events, node, 200)
	before, err := app.Requests().Open(node)
	if err != nil || before.Response == nil {
		t.Fatalf("Open = %+v, %v", before.Response, err)
	}
	events.take()

	// Act
	app.Requests().SetFormat(node, "raw")

	// Assert
	got := events.take()
	if len(got) != 1 || got[0].Response == nil || got[0].Response.Rev == before.Response.Rev {
		t.Fatalf("views = %+v", got)
	}
}

func TestRequestService_Response_Given_a_response_already_sent_When_the_window_asks_for_it_Then_it_is_all_there(t *testing.T) {
	// A window that missed the one update carrying a response asks like this.
	// Arrange
	app, b, events, node := openForSending(t)
	answer(b, 200)
	sentAndSettled(t, app, events, node, 200)

	// Act
	r := app.Requests().Response(node)
	closed := app.Requests().Response("no such tab")

	// Assert
	if r == nil || r.Code != "200" || r.Rev == 0 || closed != nil {
		t.Fatalf("Response = %+v, of a request that is not open = %+v", r, closed)
	}
}
