// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// requestRow is the tree row of the request called label, in whatever collection it is.
func requestRow(t *testing.T, nodes []bridge.TreeNode, label string) string {
	t.Helper()
	var walk func([]bridge.TreeNode) string
	walk = func(list []bridge.TreeNode) string {
		for _, n := range list {
			if n.Kind == "request" && n.Label == label {
				return n.ID
			}
			if id := walk(n.Children); id != "" {
				return id
			}
		}
		return ""
	}
	if id := walk(nodes); id != "" {
		return id
	}
	t.Fatalf("no request row %q", label)
	return ""
}

// twoShops is the sample collection and a second one with a request of its own, in one workspace.
func twoShops(t *testing.T) (*bridge.App, *vmtest.Backend) {
	t.Helper()
	first := vmtest.SampleCollection()
	second := vmtest.SampleCollection()
	second.Manifest.ID, second.Manifest.Name, second.Manifest.File, second.Root = "C2", "Blog", "/b/flowi.yaml", "/b"
	second.Flows = nil
	second.Requests = []model.Request{{Meta: model.Meta{ID: "B1", Name: "Publish"}, Path: "posts/publish", File: "/b/requests/posts/publish.req.yaml", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base_url}}/p"}}}}
	b := &vmtest.Backend{Cols: []model.Collection{first, second}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	return app, b
}

func TestRunner_OpenGroup_Given_requests_of_two_collections_Then_the_window_lists_them_in_the_order_given(t *testing.T) {
	// Before: the Runner opened only from a collection, a folder, a request or a flow of one collection.
	app, _ := twoShops(t)
	roots := app.Workspace().Tree().Roots
	rows := []string{requestRow(t, roots, "Publish"), requestRow(t, roots, "Login"), "r:not-a-row"}

	v, err := app.Run().OpenGroup(rows, "Both", "")

	if err != nil {
		t.Fatal(err)
	}
	if v.Scope != "group" || v.Title != "Both" || v.Total != 2 || v.Ticked != 2 || v.Phase != "setup" {
		t.Fatalf("view %+v", v)
	}
	if got := rowIDs(v); !slices.Equal(got, []string{"B1", "R1"}) {
		t.Fatalf("rows %v", got)
	}
	if v.Collection != "C2" {
		t.Fatalf("the run is made in the collection of the first request: %q", v.Collection)
	}
}

func TestRunner_OpenGroup_Given_rows_that_are_not_requests_Then_it_says_there_is_nothing_to_run(t *testing.T) {
	app, _ := twoShops(t)

	_, err := app.Run().OpenGroup([]string{"r:none"}, "Nothing", "")

	if err == nil || !strings.Contains(err.Error(), "no request") {
		t.Fatalf("err %v", err)
	}
}

func TestRunner_Start_Given_a_group_of_two_collections_Then_the_try_may_reach_the_other_and_nothing_else(t *testing.T) {
	app, b := twoShops(t)
	roots := app.Workspace().Tree().Roots
	b.NextRun = passedRun("login", "publish")
	_, _ = app.Run().OpenGroup([]string{requestRow(t, roots, "Login"), requestRow(t, roots, "Publish")}, "Both", "")

	v, err := ended(app)(app.Run().Start(false))

	if err != nil || v.Phase != "finished" {
		t.Fatalf("view %+v err %v", v, err)
	}
	if !slices.Equal(b.LastTryOptions.Reach, []model.ID{"C2"}) {
		t.Fatalf("reach %v", b.LastTryOptions.Reach)
	}
	other := b.LastTryDraft.Nodes[1].Request.Request
	if b.LastTryDraft.Nodes[0].Request.Request.Collection != "" || other.Collection != "C2" || other.ID != "B1" {
		t.Fatalf("draft %+v", b.LastTryDraft.Nodes)
	}
}

func TestRunner_Start_Given_a_group_of_one_collection_Then_nothing_is_reached(t *testing.T) {
	app, b := twoShops(t)
	roots := app.Workspace().Tree().Roots
	b.NextRun = passedRun("login", "verify")
	_, _ = app.Run().OpenGroup([]string{requestRow(t, roots, "Login"), requestRow(t, roots, "Verify")}, "Auth", "")

	_, err := ended(app)(app.Run().Start(false))

	if err != nil || len(b.LastTryOptions.Reach) != 0 {
		t.Fatalf("err %v reach %v", err, b.LastTryOptions.Reach)
	}
}

func TestRunner_Writes_Given_a_group_of_two_collections_Then_each_collection_is_asked_about_its_own_steps(t *testing.T) {
	// A collection can look up only its own requests (and its dependencies'), so a question about what the steps change
	// that went to one collection would find nothing for the other's: the protected-environment question must not miss them.
	app, b := twoShops(t)
	roots := app.Workspace().Tree().Roots
	b.FlowWritesOf = []flowi.FlowWrite{{Step: "x", Request: "r", What: "POST"}}
	_, _ = app.Run().OpenGroup([]string{requestRow(t, roots, "Login"), requestRow(t, roots, "Publish")}, "Both", "")
	asked := func() int { return strings.Count(strings.Join(b.CallLog(), "\n"), "DraftFlowWrites") }
	before := asked()

	lines, err := app.Run().Writes()

	if err != nil {
		t.Fatal(err)
	}
	if got := asked() - before; got != 2 || len(lines) == 0 {
		t.Fatalf("asked %d times, lines %v, calls %v", got, lines, b.CallLog())
	}
}

func TestRunner_SaveAsFlow_Given_a_group_of_two_collections_Then_it_is_refused_with_the_reason(t *testing.T) {
	// A saved flow may name only requests of its own collection or of one it depends on: keeping this one would write a
	// flow that does not validate.
	app, b := twoShops(t)
	roots := app.Workspace().Tree().Roots
	_, _ = app.Run().OpenGroup([]string{requestRow(t, roots, "Login"), requestRow(t, roots, "Publish")}, "Both", "")

	v, _ := app.Run().SaveAsFlow("both shops")

	if !strings.Contains(v.Notice, "more than one collection") || b.Called("CreateFlowBuilt") {
		t.Fatalf("notice %q calls %v", v.Notice, b.CallLog())
	}
}

func TestRunner_SaveAsFlow_Given_a_group_of_one_collection_Then_it_is_kept_as_a_flow(t *testing.T) {
	app, _ := twoShops(t)
	roots := app.Workspace().Tree().Roots
	_, _ = app.Run().OpenGroup([]string{requestRow(t, roots, "Login"), requestRow(t, roots, "Verify")}, "Auth", "")

	v, err := app.Run().SaveAsFlow("auth pair")

	if err != nil || v.Notice != "" || !v.Kept.Saved {
		t.Fatalf("view %+v err %v", v.Kept, err)
	}
}
