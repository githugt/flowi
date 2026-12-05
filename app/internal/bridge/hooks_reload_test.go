// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: a hook document has no file of its own, but every workspace reload (the one after saving the request
// included) looked each open document up as a flow of the collection, found none and wrote "this flow was removed or
// its file no longer loads (see Problems)" into both phases.
func TestHooksService_Given_the_workspace_reloads_Then_the_hook_documents_show_no_error(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := NewApp(b, NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req := firstRow(t, app, "request")
	if _, err := app.Requests().Open(req); err != nil {
		t.Fatal(err)
	}
	v, err := app.Hooks().Open(req)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().Insert(v.Post, "log", "$.nodes", 0)
	if problem := app.Hooks().Save(req); problem != "" {
		t.Fatalf("save: %q", problem)
	}

	app.actor.Do(app.workspace.Load) // what the file watcher triggers after the request file is written

	for _, row := range []string{v.Pre, v.Post} {
		got, err := app.Flows().Open(row)
		if err != nil || got.Error != "" {
			t.Errorf("%s after a reload: error %q (open error %v)", row, got.Error, err)
		}
	}
}
