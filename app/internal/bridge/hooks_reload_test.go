// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	"github.com/githugt/flowi/lib/blueprint"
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

func TestHooksService_Given_a_hook_blueprint_When_it_is_added_now_Then_the_request_has_its_steps_and_is_saved(t *testing.T) {
	col := vmtest.SampleCollection()
	col.Blueprints = []model.Blueprint{{Meta: model.Meta{ID: "B-log", Name: "Log the call"}, Path: "hooks/log", Phase: "post", Body: model.Flow{Nodes: []model.Node{{ID: "note", Type: "log"}}}}}
	b := &vmtest.Backend{Cols: []model.Collection{col}}
	app := NewApp(b, NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req := firstRow(t, app, "request")
	if _, err := app.Requests().Open(req); err != nil {
		t.Fatal(err)
	}

	choices := app.Hooks().Blueprints()
	if len(choices) != 1+len(blueprint.AddOns()) || choices[0].Label != "Log the call (post)" { // its own, then the add-ons
		t.Fatalf("choices %+v", choices)
	}
	if got := app.Hooks().AddBlueprintNow(req, choices[0].ID, false); got != "" {
		t.Fatalf("add: %q", got)
	}

	view, err := app.Requests().Open(req) // the open request again: its view as it is now
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range view.Pipeline {
		found = found || (row.Kind == "node" && row.Title == "note")
	}
	if !found {
		t.Errorf("the pipeline after adding has no step 'note': %+v", view.Pipeline)
	}
}

func TestHooksService_Given_the_hook_editor_is_open_When_a_blueprint_is_added_now_Then_it_says_so(t *testing.T) {
	col := vmtest.SampleCollection()
	col.Blueprints = []model.Blueprint{{Meta: model.Meta{ID: "B-log", Name: "Log the call"}, Path: "hooks/log", Phase: "post", Body: model.Flow{Nodes: []model.Node{{ID: "note", Type: "log"}}}}}
	b := &vmtest.Backend{Cols: []model.Collection{col}}
	app := NewApp(b, NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req := firstRow(t, app, "request")
	if _, err := app.Requests().Open(req); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Hooks().Open(req); err != nil {
		t.Fatal(err)
	}

	if got := app.Hooks().AddBlueprintNow(req, app.Hooks().Blueprints()[0].ID, false); got != "editor-open" {
		t.Errorf("got %q, want editor-open", got)
	}
}
