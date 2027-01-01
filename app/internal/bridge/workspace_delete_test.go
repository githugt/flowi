// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

func TestDeletedNotice_should_name_one_item_and_count_several(t *testing.T) {
	one := deletedNotice([]flowi.TrashedItem{{ID: "t1", Name: "Login"}})
	unnamed := deletedNotice([]flowi.TrashedItem{{ID: "t2", Path: "auth/login"}})
	many := deletedNotice([]flowi.TrashedItem{{ID: "t3"}, {ID: "t4"}, {ID: "t5"}})
	none := deletedNotice(nil)

	if one.Text != "Deleted Login" || !slices.Equal(one.IDs, []string{"t1"}) {
		t.Errorf("one: %+v", one)
	}
	if unnamed.Text != "Deleted auth/login" {
		t.Errorf("unnamed: %+v", unnamed)
	}
	if many.Text != "Deleted 3 items" || len(many.IDs) != 3 {
		t.Errorf("many: %+v", many)
	}
	if none.Text != "" || len(none.IDs) != 0 {
		t.Errorf("none: %+v", none)
	}
}

// Before: every delete asked "This cannot be undone", including the ones that can now be undone.
func TestLeafDeleteQuestion_should_ask_only_about_what_is_removed_for_good(t *testing.T) {
	if got := leafDeleteQuestion(nil, 3, nil); got != "" {
		t.Errorf("requests and flows go to the trash and need no question: %q", got)
	}
	env := leafDeleteQuestion([]string{"staging"}, 0, nil)
	mixed := leafDeleteQuestion([]string{"staging"}, 2, nil)

	if !strings.Contains(env, "staging") || !strings.Contains(env, "cannot be undone") {
		t.Errorf("environment: %q", env)
	}
	if !strings.Contains(mixed, "Trash") {
		t.Errorf("mixed: %q must say the others can be brought back", mixed)
	}
}

func TestDelete_menu_should_not_ask_about_a_request_but_still_asks_about_an_environment(t *testing.T) {
	app, _, _ := twoCollections(t)
	login := rowOf(t, app, "request", "Login")
	env := rowOf(t, app, "environment", "local")

	confirmOf := func(ids ...string) string {
		for _, e := range app.Workspace().Menu(ids) {
			if e.Action == "delete" {
				return e.Confirm
			}
		}
		t.Fatalf("no delete entry for %v", ids)
		return ""
	}

	if got := confirmOf(login); got != "" {
		t.Errorf("a request: %q", got)
	}
	if got := confirmOf(env); !strings.Contains(got, "cannot be undone") {
		t.Errorf("an environment: %q", got)
	}
}

func TestDelete_then_Undo_should_bring_the_request_back_and_announce_the_delete(t *testing.T) {
	app, pub, _ := twoCollections(t)
	login := rowOf(t, app, "request", "Login")

	app.Workspace().Do("delete", []string{login}, "", "")

	d, ok := pub.last["deleted"].(Deleted)
	if !ok || len(d.IDs) != 1 || !strings.HasPrefix(d.Text, "Deleted ") {
		t.Fatalf("the window was told %+v", pub.last["deleted"])
	}
	if len(app.Workspace().Tree().Roots) == 0 || hasRow(app, "request", "Login") {
		t.Fatal("the request must be gone from the tree")
	}
	if problem := app.Trash().Undo(d.IDs); problem != "" {
		t.Fatalf("undo: %s", problem)
	}
	if !hasRow(app, "request", "Login") {
		t.Fatal("undo must put the request back in the tree")
	}
}

func hasRow(app *App, kind, label string) bool {
	var walk func([]TreeNode) bool
	walk = func(nodes []TreeNode) bool {
		for _, n := range nodes {
			if n.Kind == kind && n.Label == label || walk(n.Children) {
				return true
			}
		}
		return false
	}
	return walk(app.Workspace().Tree().Roots)
}

func TestEnvEffects_Given_secrets_and_children_Then_the_question_names_them(t *testing.T) {
	// Before: the question named the environment and nothing of what depended on it.
	none := envEffects("staging", flowi.EnvImpact{})
	both := envEffects("staging", flowi.EnvImpact{Secrets: []string{"token", "key"}, Dependents: []string{"prod"}})
	several := envEffects("staging", flowi.EnvImpact{Dependents: []string{"a", "b"}})

	if none != "" {
		t.Errorf("nothing to say: %q", none)
	}
	for _, want := range []string{"2 secrets", "token, key", "stored values", "prod builds on staging"} {
		if !strings.Contains(both, want) {
			t.Errorf("%q is missing %q", both, want)
		}
	}
	if !strings.Contains(several, "a, b build on staging") {
		t.Errorf("several: %q", several)
	}
	q := leafDeleteQuestion([]string{"staging"}, 0, []string{both})
	if !strings.Contains(q, "cannot be undone") || !strings.Contains(q, "token, key") {
		t.Errorf("question %q", q)
	}
}

func TestDelete_menu_for_an_environment_should_name_its_secrets_and_the_environments_that_build_on_it(t *testing.T) {
	app, _, b := twoCollections(t)
	env := rowOf(t, app, "environment", "local")
	b.EnvImpacts = map[string]flowi.EnvImpact{app.workspace.Node(env).File: {Secrets: []string{"password"}, Dependents: []string{"qa"}}}

	var got string
	for _, e := range app.Workspace().Menu([]string{env}) {
		if e.Action == "delete" {
			got = e.Confirm
		}
	}

	for _, want := range []string{"cannot be undone", "password", "stored values", "qa builds on local"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing %q", got, want)
		}
	}
}

func deleteEntry(t *testing.T, app *App, ids ...string) MenuEntry {
	t.Helper()
	for _, e := range app.Workspace().Menu(ids) {
		if e.Action == "delete" {
			return e
		}
	}
	t.Fatalf("no delete entry for %v", ids)
	return MenuEntry{}
}

func TestUsesText_Given_steps_Then_names_each_place_and_what_happens(t *testing.T) {
	// Before: deleting a request that flows ran said nothing, and each of them showed "unknown request id" afterwards.
	none := usesText(nil, false)
	one := usesText([]deleteUse{{Request: "Login", Where: "Shop › signup, step login"}}, false)
	many := usesText([]deleteUse{{"Login", "Shop › a, step x", false}, {"Login", "Shop › b, step y", false}}, false)
	mixed := usesText([]deleteUse{{"Login", "Shop › a, step x", false}, {"Verify", "Shop › a, step z", false}}, false)

	if none != "" {
		t.Errorf("nothing uses it: %q", none)
	}
	for _, want := range []string{"Login is used by 1 step:", "• Shop › signup, step login", "show an error"} {
		if !strings.Contains(one, want) {
			t.Errorf("one: %q is missing %q", one, want)
		}
	}
	if !strings.Contains(many, "Login is used by 2 steps:") {
		t.Errorf("many: %q", many)
	}
	if !strings.Contains(mixed, "2 steps run the requests you are deleting:") || !strings.Contains(mixed, "(Verify)") {
		t.Errorf("mixed: %q", mixed)
	}
}

func TestUsesText_Given_more_steps_than_it_lists_Then_counts_the_rest(t *testing.T) {
	var uses []deleteUse
	for i := range maxUsesListed + 3 {
		uses = append(uses, deleteUse{Request: "Login", Where: fmt.Sprintf("Shop › flow%d, step s", i)})
	}

	got := usesText(uses, false)

	if !strings.Contains(got, "and 3 more") || strings.Contains(got, fmt.Sprintf("flow%d,", maxUsesListed)) {
		t.Errorf("got %q", got)
	}
}

func TestDelete_menu_Given_a_flow_runs_the_request_Then_the_question_names_the_flow_and_the_button_says_anyway(t *testing.T) {
	// Before: a request went to the trash without a word, and the flow that ran it broke.
	app, _, b := twoCollections(t)
	login := rowOf(t, app, "request", "Login")
	n := app.workspace.Node(login)
	b.CallersOf = map[flowi.RequestTarget][]analysis.Caller{
		{Collection: n.Collection, Request: n.Request}: {{Collection: "Shop", File: "/s/flows/signup.arazzo.yaml", Flow: "signup", Node: "login"}},
	}

	e := deleteEntry(t, app, login)

	for _, want := range []string{"Login is used by 1 step", "Shop › signup, step login", "Undo brings the request back"} {
		if !strings.Contains(e.Confirm, want) {
			t.Errorf("%q is missing %q", e.Confirm, want)
		}
	}
	if e.ConfirmAction != "Delete anyway" || e.ConfirmTitle == "" {
		t.Errorf("title %q, button %q", e.ConfirmTitle, e.ConfirmAction)
	}
}

func TestDelete_menu_Given_the_only_user_is_a_flow_deleted_too_Then_nothing_is_asked(t *testing.T) {
	// Before: a step that goes with its flow counted as left pointing at nothing.
	app, _, b := twoCollections(t)
	login := rowOf(t, app, "request", "Login")
	flow := firstRow(t, app, "flow")
	n := app.workspace.Node(login)
	b.CallersOf = map[flowi.RequestTarget][]analysis.Caller{
		{Collection: n.Collection, Request: n.Request}: {{Collection: "Shop", File: app.workspace.Node(flow).File, Flow: "signup", Node: "login"}},
	}

	e := deleteEntry(t, app, login, flow)

	if e.Confirm != "" || e.ConfirmAction != "" {
		t.Errorf("both go together, so no step is left behind: %q %q", e.Confirm, e.ConfirmAction)
	}
}

func TestDelete_menu_Given_no_flow_runs_the_request_Then_it_still_goes_without_a_question(t *testing.T) {
	app, _, _ := twoCollections(t)
	login := rowOf(t, app, "request", "Login")

	e := deleteEntry(t, app, login)

	if e.Confirm != "" || e.ConfirmAction != "" || e.ConfirmTitle != "" {
		t.Errorf("%+v", e)
	}
}

// firstRow finds the first tree row of a kind, whatever its label.
func firstRow(t *testing.T, app *App, kind string) string {
	t.Helper()
	var walk func([]TreeNode) string
	walk = func(nodes []TreeNode) string {
		for _, n := range nodes {
			if n.Kind == kind {
				return n.ID
			}
			if id := walk(n.Children); id != "" {
				return id
			}
		}
		return ""
	}
	if id := walk(app.Workspace().Tree().Roots); id != "" {
		return id
	}
	t.Fatalf("no %s row", kind)
	return ""
}

func TestDelete_menu_Given_a_hook_and_a_subflow_step_run_the_flow_Then_the_question_names_both_in_words(t *testing.T) {
	// Before: deleting a flow that another flow calls or a hook runs gave no warning, and each of them then failed with
	// FLW-REF-002.
	app, _, b := twoCollections(t)
	flow := firstRow(t, app, "flow")
	n := app.workspace.Node(flow)
	b.FlowCallersOf = map[flowi.FlowTarget][]analysis.Caller{
		{Collection: n.Collection, Flow: n.Flow}: {
			{Collection: "Shop", File: "/s/flows/checkout.arazzo.yaml", Flow: "checkout", FlowName: "Happy checkout", Node: "t", StepName: "Get token"},
			{Collection: "Shop", File: "/s/collection.yaml", HookPhase: "post", HookOf: "request auth/login", Hook: "post · request auth/login · flow x"},
		},
	}

	e := deleteEntry(t, app, flow)

	for _, want := range []string{" is used by 2 steps:", "• Shop › Happy checkout, step Get token", "• Shop › post-hook of request auth/login", "pick another flow"} {
		if !strings.Contains(e.Confirm, want) {
			t.Errorf("%q is missing %q", e.Confirm, want)
		}
	}
	if e.ConfirmTitle != "Delete a flow in use" || e.ConfirmAction != "Delete anyway" {
		t.Errorf("title %q, button %q", e.ConfirmTitle, e.ConfirmAction)
	}
}

func TestDelete_menu_Given_the_only_caller_of_a_flow_goes_with_it_Then_nothing_is_asked(t *testing.T) {
	app, _, b := twoCollections(t)
	flow := firstRow(t, app, "flow")
	n := app.workspace.Node(flow)
	b.FlowCallersOf = map[flowi.FlowTarget][]analysis.Caller{
		{Collection: n.Collection, Flow: n.Flow}: {{Collection: "Shop", File: n.File, Flow: "itself", Node: "again"}},
	}

	e := deleteEntry(t, app, flow)

	if e.Confirm != "" {
		t.Errorf("%q", e.Confirm)
	}
}

func TestCallerPlace_Given_names_Then_the_names_are_used_and_else_the_path_and_the_id(t *testing.T) {
	named := callerPlace(analysis.Caller{Collection: "Shop", Flow: "checkout/happy", FlowName: "Happy checkout", Node: "n3", StepName: "Get token"})
	plain := callerPlace(analysis.Caller{Collection: "Shop", Flow: "checkout/happy", Node: "n3"})
	inline := callerPlace(analysis.Caller{Collection: "Shop", Node: "again", HookPhase: "pre", HookOf: "collection Shop", Hook: "pre · collection Shop · inline #0"})

	if named != "Shop › Happy checkout, step Get token" || plain != "Shop › checkout/happy, step n3" || inline != "Shop › pre-hook of collection Shop, step again" {
		t.Errorf("%q | %q | %q", named, plain, inline)
	}
}

func TestMoveQuestion_Given_a_request_that_flows_run_moves_to_another_collection_Then_the_steps_are_named_and_the_button_says_anyway(t *testing.T) {
	// Before: MoveInto asked nothing, and the flows then showed "unknown request".
	app, _, b := twoCollections(t)
	login := rowOf(t, app, "request", "Login")
	n := app.workspace.Node(login)
	b.CallersOf = map[flowi.RequestTarget][]analysis.Caller{
		{Collection: n.Collection, Request: n.Request}: {{Collection: "Shop", File: "/s/flows/signup.arazzo.yaml", Flow: "signup", Node: "login"}},
	}
	billing := rowOf(t, app, "collection", "Billing")

	q := app.Workspace().MoveQuestion([]string{login}, billing)

	for _, want := range []string{"Login is used by 1 step", "Shop › signup, step login", "from its new collection"} {
		if !strings.Contains(q.Text, want) {
			t.Errorf("%q is missing %q", q.Text, want)
		}
	}
	if q.Action != "Move anyway" || q.Title != "Move a request in use" {
		t.Errorf("title %q, button %q", q.Title, q.Action)
	}
}

func TestMoveQuestion_Given_a_move_inside_one_collection_Then_nothing_is_asked(t *testing.T) {
	app, _, b := twoCollections(t)
	login := rowOf(t, app, "request", "Login")
	n := app.workspace.Node(login)
	b.CallersOf = map[flowi.RequestTarget][]analysis.Caller{
		{Collection: n.Collection, Request: n.Request}: {{Collection: "Shop", Flow: "signup", Node: "login"}},
	}
	same := rowOf(t, app, "collection", "Shop")

	q := app.Workspace().MoveQuestion([]string{login}, same)

	if q != (DeleteQuestion{}) {
		t.Errorf("the id keeps the flow pointing at it: %+v", q)
	}
}

func TestDeleteQuestion_Given_a_request_in_use_Then_the_editor_gets_the_same_question_as_the_tree(t *testing.T) {
	// Before: the editor's "Delete this request…" asked a bare "Delete X?" and skipped the warning.
	app, _, b := twoCollections(t)
	login := rowOf(t, app, "request", "Login")
	n := app.workspace.Node(login)
	b.CallersOf = map[flowi.RequestTarget][]analysis.Caller{
		{Collection: n.Collection, Request: n.Request}: {{Collection: "Shop", File: "/s/flows/signup.arazzo.yaml", Flow: "signup", Node: "login"}},
	}

	q := app.Workspace().DeleteQuestion([]string{login})

	menu := deleteEntry(t, app, login)
	if q.Text != menu.Confirm || q.Title != menu.ConfirmTitle || q.Action != "Delete anyway" {
		t.Errorf("editor %+v, menu %q %q %q", q, menu.Confirm, menu.ConfirmTitle, menu.ConfirmAction)
	}
}

func TestDelete_Given_a_folder_Then_it_goes_to_the_trash_and_Undo_brings_it_back(t *testing.T) {
	// Before: a folder was removed for good, with "This cannot be undone" and no Undo.
	app, pub, b := twoCollections(t)
	folder := rowOf(t, app, "folder", "invoices")
	menu := deleteEntry(t, app, folder)

	app.Workspace().Do("delete", []string{folder}, "", "")

	d, ok := pub.last["deleted"].(Deleted)
	if !ok || len(d.IDs) != 1 || !b.Called("DeleteFolderToTrash requests/invoices") {
		t.Fatalf("told %+v; calls %v", pub.last["deleted"], b.CallLog())
	}
	// Before: it also asked "Delete the folder … and everything in it? … Undo brings it back": a question and an Undo for
	// the same delete. A folder that goes to the Trash is not asked about; the toast offers Undo.
	if menu.Confirm != "" {
		t.Errorf("a trashable folder asks nothing, because Undo is offered: %q", menu.Confirm)
	}
}

func TestTrashView_Given_items_Then_each_row_says_where_it_came_from_and_where_Restore_puts_it(t *testing.T) {
	// Before: a row said what it was and when, not which collection it came from or where it would land.
	mounted := map[model.ID]string{"C1": "Shop"}
	at := time.Now()

	here := trashRow(flowi.TrashedItem{ID: "1", Kind: flowi.TrashRequest, Name: "Login", Collection: "C1", CollectionName: "Shop", TrashedAt: at}, mounted)
	gone := trashRow(flowi.TrashedItem{ID: "2", Kind: flowi.TrashFlow, Name: "Signup", Collection: "C9", CollectionName: "Old API", TrashedAt: at}, mounted)
	swept := trashRow(flowi.TrashedItem{ID: "3", Kind: flowi.TrashRequest, Name: "untitled", TrashedAt: at}, mounted)
	draft := trashRow(flowi.TrashedItem{ID: "4", Kind: flowi.TrashCollection, Name: "Sketch", Collection: "C5", TrashedAt: at}, mounted)

	if here.From != "Shop" || here.Lands != "Shop" || here.LandsNote != "" {
		t.Errorf("here %+v", here)
	}
	if gone.From != "Old API" || gone.Lands != "Drafts" || !strings.Contains(gone.LandsNote, "Old API is not open any more") {
		t.Errorf("gone %+v", gone)
	}
	if swept.From != "" || swept.Lands != "Drafts" || swept.LandsNote != "" {
		t.Errorf("swept %+v", swept)
	}
	if draft.Lands != "Collections, as a draft" {
		t.Errorf("draft %+v", draft)
	}
}

func TestDeletedNotice_Given_a_collection_Then_the_toast_says_where_it_was_deleted_from(t *testing.T) {
	one := deletedNotice([]flowi.TrashedItem{{ID: "t1", Name: "Login", CollectionName: "Shop"}})
	same := deletedNotice([]flowi.TrashedItem{{ID: "t1", CollectionName: "Shop"}, {ID: "t2", CollectionName: "Shop"}})
	mixed := deletedNotice([]flowi.TrashedItem{{ID: "t1", CollectionName: "Shop"}, {ID: "t2", CollectionName: "Billing"}})

	if one.Text != "Deleted Login from Shop" || same.Text != "Deleted 2 items from Shop" || mixed.Text != "Deleted 2 items" {
		t.Errorf("%q | %q | %q", one.Text, same.Text, mixed.Text)
	}
}

func TestDiscardQuestion_Given_flows_in_another_collection_run_its_requests_Then_the_question_names_them(t *testing.T) {
	// Before: discarding a collection said "everything in it" and nothing of the flows elsewhere that ran its requests.
	app, _, b := twoCollections(t)
	b.CallersOf = map[flowi.RequestTarget][]analysis.Caller{
		{Collection: "C2", Request: "R7"}: {
			{Collection: "Shop", CollectionID: "C1", File: "/s/flows/nightly.arazzo.yaml", Flow: "nightly", FlowName: "Nightly", Node: "list", StepName: "List invoices"},
			{Collection: "Billing", CollectionID: "C2", File: "/b/flows/own.arazzo.yaml", Flow: "own", Node: "x"}, // goes with it
		},
	}

	q := app.Manager().DiscardQuestion("C2")

	for _, want := range []string{"draft collection Billing", "Trash", "List is used by 1 step", "Shop › Nightly, step List invoices"} {
		if !strings.Contains(q.Text, want) {
			t.Errorf("%q is missing %q", q.Text, want)
		}
	}
	if strings.Contains(q.Text, "own") || q.Action != "Delete anyway" {
		t.Errorf("a step in the collection itself is not left behind: %q, button %q", q.Text, q.Action)
	}
}

func TestDiscardQuestion_Given_nothing_runs_it_Then_it_is_the_plain_question(t *testing.T) {
	app, _, _ := twoCollections(t)

	q := app.Manager().DiscardQuestion("C2")

	if !strings.Contains(q.Text, "1 request, 0 flows") || q.Action != "" {
		t.Errorf("%+v", q)
	}
}
