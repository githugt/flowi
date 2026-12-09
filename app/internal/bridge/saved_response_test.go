// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func firstRequestRow(nodes []bridge.TreeNode) string {
	for _, n := range nodes {
		if n.Kind == "request" {
			return n.ID
		}
		if row := firstRequestRow(n.Children); row != "" {
			return row
		}
	}
	return ""
}

// Before: the saved response was read after the tab had its first view, and no event followed: a request that had been
// sent said "Not sent" until it was opened again, or until something else happened to redraw it.
func TestRequestService_Open_Given_a_saved_response_Then_the_tab_is_told_when_it_has_been_read(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, SavedRecord: &engine.Record{Status: 201, Version: "1"}}
	events := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), events.emit)
	app.Start(t.Context())

	_, err := app.Requests().Open(firstRequestRow(app.Workspace().Tree().Roots))

	told, ok := events.last["request"].(bridge.RequestView)
	if err != nil || !ok || told.Response == nil || told.Response.Origin != "saved earlier" {
		t.Fatalf("err %v told %v response %+v", err, ok, told.Response)
	}
}

// Before: the first view of a tab never had the saved response; it followed in an event, which a window that is still
// starting can miss, so the tabs a session brought back said "Not sent". The real actor is used: the inline one runs
// the read before the view is made, and hid this.
func TestRequestService_Open_Given_a_saved_response_Then_the_first_view_holds_it(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, SavedRecord: &engine.Record{Status: 201, Version: "1"}}
	app := bridge.NewApp(b, bridge.NewActor(t.Context()), (&published{}).emit)
	app.Start(t.Context())
	row := ""
	for deadline := time.Now().Add(5 * time.Second); row == "" && time.Now().Before(deadline); {
		row = firstRequestRow(app.Workspace().Tree().Roots) // the workspace loads in the background
	}

	view, err := app.Requests().Open(row)

	if err != nil || view.Response == nil || view.Response.Origin != "saved earlier" {
		t.Fatalf("row %q err %v response %+v", row, err, view.Response)
	}
}
