// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// treeFixture is the sample collection opened, with its backend, the events and a way to find its rows.
func treeFixture(t *testing.T, edit func(*vmtest.Backend)) (*bridge.App, *vmtest.Backend, *published) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	if edit != nil {
		edit(b)
	}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	return app, b, pub
}

func rowOf(t *testing.T, app *bridge.App, kind string) bridge.TreeNode {
	t.Helper()
	n, ok := findNode(app.Workspace().Tree().Roots, kind)
	if !ok {
		t.Fatalf("no %q row in the tree", kind)
	}
	return n
}

func TestWorkspaceService_Do_Given_a_row_and_a_name_When_a_creating_action_runs_Then_the_backend_creates_it_and_the_window_is_asked_to_open_it(t *testing.T) {
	cases := []struct {
		action, protocol, text, call string
	}{
		{"newAsync", "mqtt", "alerts", "NewAsyncRequest alerts mqtt"},
		{"newGraphQL", "", "orders", "NewGraphQLRequest orders"},
		{"newGRPC", "", "pay", "NewGRPCRequest pay"},
		{"newRequest", "", "ping", "NewRequest ping"},
	}
	for _, c := range cases {
		t.Run(c.action, func(t *testing.T) {
			app, b, pub := treeFixture(t, nil)
			coll := app.Workspace().Tree().Roots[0]

			app.Workspace().Do(c.action, []string{coll.ID}, "  "+c.text+"  ", c.protocol)

			if opened, _ := pub.last["open"].(string); opened == "" || !b.Called(c.call) {
				t.Fatalf("open %q, calls %v (the name is trimmed before it is used)", opened, b.CallLog())
			}
		})
	}
}

func TestWorkspaceService_Do_Given_the_library_refuses_Then_the_person_gets_an_error_notice_and_nothing_opens(t *testing.T) {
	app, _, pub := treeFixture(t, func(b *vmtest.Backend) { b.NewErr = errors.New("a file with that name exists already") })
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().Do("newRequest", []string{coll.ID}, "health", "")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "error" || !strings.Contains(notice.Text, "exists already") {
		t.Fatalf("notice %+v", notice)
	}
	if _, opened := pub.last["open"]; opened {
		t.Fatal("a request that was not created was opened")
	}
}

func TestWorkspaceService_Do_Given_an_action_that_does_not_exist_Then_an_info_notice_says_so_and_nothing_changes(t *testing.T) {
	app, b, pub := treeFixture(t, nil)
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().Do("teleport", []string{coll.ID}, "", "")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "info" || !strings.Contains(notice.Text, "teleport") || len(writes(b)) != 0 {
		t.Fatalf("notice %+v, writes %v", notice, writes(b))
	}
}

func TestWorkspaceService_Do_Given_no_rows_Then_nothing_happens(t *testing.T) {
	app, b, pub := treeFixture(t, nil)

	app.Workspace().Do("delete", nil, "", "")

	if len(writes(b)) != 0 || pub.last["notice"] != nil {
		t.Fatalf("writes %v, notice %v", writes(b), pub.last["notice"])
	}
}

func TestWorkspaceService_Do_duplicate_Given_a_flow_or_a_request_Then_a_copy_is_made_and_opened(t *testing.T) {
	for _, kind := range []string{"flow", "request"} {
		t.Run(kind, func(t *testing.T) {
			app, b, pub := treeFixture(t, nil)
			row := rowOf(t, app, kind)

			app.Workspace().Do("duplicate", []string{row.ID}, "copy-of-it", "")

			want := map[string]string{"flow": "DuplicateFlow copy-of-it", "request": "DuplicateRequest copy-of-it"}[kind]
			if opened, _ := pub.last["open"].(string); opened == "" || !b.Called(want) {
				t.Fatalf("open %q, calls %v", opened, b.CallLog())
			}
		})
	}
}

func TestWorkspaceService_Do_rename_Given_a_flow_Then_it_moves_and_Given_the_same_or_an_empty_name_Then_nothing_is_called(t *testing.T) {
	app, b, _ := treeFixture(t, nil)
	flow := rowOf(t, app, "flow")

	app.Workspace().Do("rename", []string{flow.ID}, "", "")
	app.Workspace().Do("rename", []string{flow.ID}, "signup", "") // its own name
	unchanged := len(writes(b)) == 0
	app.Workspace().Do("rename", []string{flow.ID}, "register", "")

	if !unchanged {
		t.Fatalf("an empty or unchanged name still called the backend: %v", writes(b))
	}
	if !b.Called("MoveFlow register") {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestWorkspaceService_Do_newFolder_and_newEnvironment_Then_they_are_created_and_an_empty_environment_name_is_ignored(t *testing.T) {
	app, b, _ := treeFixture(t, nil)
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().Do("newEnvironment", []string{coll.ID}, "", "")
	none := b.Called("NewEnvironment ")
	app.Workspace().Do("newEnvironment", []string{coll.ID}, "prod", "")
	app.Workspace().Do("newFolder", []string{coll.ID}, "payments", "")

	if none || !b.Called("NewEnvironment prod") {
		t.Fatalf("calls %v", b.CallLog())
	}
	if !callContains(b, "payments") {
		t.Fatalf("no folder was created: %v", b.CallLog())
	}
}

// writes are the calls that changed something: what the tree menu must not make when it refuses.
func writes(b *vmtest.Backend) []string {
	var out []string
	for _, c := range b.CallLog() {
		for _, p := range []string{"New", "Create", "Duplicate", "Move", "Rename", "Delete", "Trash"} {
			if strings.HasPrefix(c, p) {
				out = append(out, c)
			}
		}
	}
	return out
}

func callContains(b *vmtest.Backend, part string) bool {
	for _, c := range b.CallLog() {
		if strings.Contains(c, part) {
			return true
		}
	}
	return false
}

func TestWorkspaceService_Do_mermaid_Given_a_flow_Then_the_chart_goes_to_the_clipboard(t *testing.T) {
	app, _, pub := treeFixture(t, nil)
	flow := rowOf(t, app, "flow")

	app.Workspace().Do("mermaid", []string{flow.ID}, "", "")

	chart, _ := pub.last["clipboard"].(string)
	if !strings.Contains(chart, "flowchart") {
		t.Fatalf("clipboard %q", chart)
	}
}

func TestWorkspaceService_NewIn_Given_an_unknown_kind_Then_an_error_notice_names_it(t *testing.T) {
	app, _, pub := treeFixture(t, nil)
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().NewIn("spreadsheet", coll.ID, "x", "")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "error" || !strings.Contains(notice.Text, "spreadsheet") {
		t.Fatalf("notice %+v", notice)
	}
}

func TestWorkspaceService_NewScratchFlow_Then_an_untitled_flow_is_created_and_opened(t *testing.T) {
	app, b, pub := treeFixture(t, nil)

	app.Workspace().NewScratchFlow()

	if opened, _ := pub.last["open"].(string); opened == "" || !callContains(b, "NewUntitledFlow") {
		t.Fatalf("open %q, calls %v", opened, b.CallLog())
	}
}

func TestWorkspaceService_NewScratchFlow_Given_the_library_refuses_Then_an_error_notice_is_shown(t *testing.T) {
	app, _, pub := treeFixture(t, func(b *vmtest.Backend) { b.NewErr = errors.New("the scratch folder is read-only") })

	app.Workspace().NewScratchFlow()

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "error" || !strings.Contains(notice.Text, "read-only") {
		t.Fatalf("notice %+v", notice)
	}
}

func TestWorkspaceService_Inside_Given_a_collection_or_a_folder_Then_it_lists_the_request_rows_below_it_and_for_a_screen_none(t *testing.T) {
	app, _, _ := treeFixture(t, nil)
	coll := app.Workspace().Tree().Roots[0]

	all := app.Workspace().Inside(coll.ID)
	none := app.Workspace().Inside("screen:welcome")

	if len(all) != 3 {
		t.Fatalf("the sample collection has three requests, got %v", all)
	}
	if none == nil || len(none) != 0 {
		t.Fatalf("a screen has no requests inside it, got %#v (it must be an empty list, not null)", none)
	}
}

func TestWorkspaceService_RevealLocation_Given_a_collection_Then_the_file_manager_is_asked_and_otherwise_the_reason_is_given(t *testing.T) {
	app, _, _ := treeFixture(t, nil)
	req := rowOf(t, app, "request")
	var shown []string

	noShell := app.Workspace().RevealLocation(req.ID)
	noFolder := app.Workspace().RevealLocation("screen:welcome")
	app.SetPickers(bridge.Pickers{Reveal: func(folder string) error { shown = append(shown, folder); return nil }})
	ok := app.Workspace().RevealLocation(req.ID)
	app.SetPickers(bridge.Pickers{Reveal: func(string) error { return errors.New("no file manager") }})
	failed := app.Workspace().RevealLocation(req.ID)

	if ok != nil || len(shown) != 1 || shown[0] != "/c" {
		t.Fatalf("err %v, shown %v", ok, shown)
	}
	if noFolder == nil || noShell == nil {
		t.Fatalf("a row that is not in a collection has no folder to show (%v), and a build without a file manager cannot show one (%v)", noFolder, noShell)
	}
	if failed == nil || !strings.Contains(failed.Error(), "showing the folder") || !strings.Contains(failed.Error(), "no file manager") {
		t.Fatalf("err %v", failed)
	}
}

func TestPanelsService_DeleteHistory_Given_two_responses_When_one_is_deleted_Then_only_that_one_goes(t *testing.T) {
	// Arrange
	reqs, v, _, app, _ := openLoginWith(t)
	reqs.Send(v.Node, "")
	reqs.Send(v.Node, "")
	both := app.Panels().State().History

	// Act
	app.Panels().DeleteHistory(both[0].ID)

	// Assert
	left := app.Panels().State().History
	if len(both) != 2 || len(left) != 1 || left[0].ID != both[1].ID {
		t.Fatalf("before %+v, after %+v", both, left)
	}
}
