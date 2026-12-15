// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"
)

// Before: the workspace was open before the window was, so a first answer never waited for it.
func TestFirstLoad_Given_a_workspace_still_opening_When_waited_for_Then_it_waits_for_both_the_opening_and_the_load(t *testing.T) {
	opened := make(chan struct{})
	f := newFirstLoad(opened)
	returned := make(chan struct{})

	go func() {
		f.wait()
		close(returned)
	}()
	f.mark() // the view-model loaded
	select {
	case <-returned:
		t.Fatal("returned before the workspace was open")
	case <-time.After(20 * time.Millisecond):
	}
	close(opened)

	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("did not return once the workspace was open and the view-model loaded")
	}
}

func TestFirstLoad_Given_no_opening_When_loaded_Then_wait_returns_at_once(t *testing.T) {
	f := newFirstLoad(nil)
	f.mark()

	done := make(chan struct{})
	go func() {
		f.wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("wait did not return")
	}
}

func TestApp_SetOpenProblems_Then_the_panels_view_tells_what_opening_found(t *testing.T) {
	app, sent := panelsApp(t)
	found := diag.List{diag.New(diag.CodeFileUnreadable, diag.Location{File: "c"}, map[string]string{"name": "c", "detail": "x"})}

	app.SetOpenProblems(found)

	got := (*sent)[len(*sent)-1]
	p, ok := got.data.(Panels)
	if got.name != "panels" || !ok || p.Opening != "1 problem was found while opening the workspace." {
		t.Fatalf("event %s %+v", got.name, got.data)
	}
}
