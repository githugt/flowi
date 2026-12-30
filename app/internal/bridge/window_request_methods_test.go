// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// The methods of this file are offered to the window and were not called by any test.

func openSampleRequest(t *testing.T) (*bridge.App, *vmtest.Backend, string) {
	t.Helper()
	app, b := checksApp(t)
	node, ok := findNode(app.Workspace().Tree().Roots, "request")
	if !ok {
		t.Fatal("no request in the sample collection")
	}
	if _, err := app.Requests().Open(node.ID); err != nil {
		t.Fatal(err)
	}
	return app, b, node.ID
}

func requestNow(t *testing.T, app *bridge.App, node string) bridge.RequestView {
	t.Helper()
	v, err := app.Requests().Open(node)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Before: no test called Save or Revert as the window does.
func TestRequestService_Save_Given_an_edited_request_When_saved_Then_it_is_written_and_no_longer_dirty(t *testing.T) {
	app, b, node := openSampleRequest(t)
	app.Requests().SetURL(node, "https://api.test/changed")
	if !requestNow(t, app, node).Dirty {
		t.Fatal("the edit did not mark the request dirty")
	}

	app.Requests().Save(node)

	if v := requestNow(t, app, node); v.Dirty || v.Current.URL != "https://api.test/changed" || v.Error != "" {
		t.Errorf("after save: dirty %v url %q error %q", v.Dirty, v.Current.URL, v.Error)
	}
	if !slices.Contains(b.Calls, "SaveRequest") {
		t.Errorf("calls %v", b.Calls)
	}
}

func TestRequestService_Revert_Given_an_edited_request_When_reverted_Then_the_saved_address_is_back(t *testing.T) {
	app, _, node := openSampleRequest(t)
	was := requestNow(t, app, node).Current.URL
	app.Requests().SetURL(node, "https://api.test/changed")

	app.Requests().Revert(node)

	if v := requestNow(t, app, node); v.Dirty || v.Current.URL != was {
		t.Errorf("after revert: dirty %v url %q, want %q", v.Dirty, v.Current.URL, was)
	}
}

func TestRequestService_Save_Given_a_file_with_comments_When_the_drop_is_declined_or_accepted_Then_only_accepting_writes(t *testing.T) {
	app, b, node := openSampleRequest(t)
	b.SaveErr = diag.List{diag.New(diag.CodeWriteDropsComments, diag.Location{}, map[string]string{"file": "get.req.yaml"})}.Err()
	app.Requests().SetURL(node, "https://api.test/changed")

	app.Requests().Save(node)
	if !requestNow(t, app, node).NeedsDrop {
		t.Fatal("saving a file with comments did not ask")
	}
	app.Requests().DeclineDrop(node)
	declined := requestNow(t, app, node)

	app.Requests().Save(node)
	app.Requests().SaveDroppingComments(node)
	accepted := requestNow(t, app, node)

	if declined.NeedsDrop || !declined.Dirty {
		t.Errorf("declined: needsDrop %v dirty %v, want the edit kept and no question", declined.NeedsDrop, declined.Dirty)
	}
	if accepted.NeedsDrop || accepted.Dirty {
		t.Errorf("accepted: needsDrop %v dirty %v", accepted.NeedsDrop, accepted.Dirty)
	}
}

func TestRequestService_SetDefault_Given_another_version_When_it_is_made_the_default_Then_the_view_says_so(t *testing.T) {
	app, _, node := openSampleRequest(t)
	versions := requestNow(t, app, node).Versions
	if len(versions) < 2 {
		if err := app.Requests().NewVersion(node, "2"); err != nil {
			t.Fatal(err)
		}
		versions = requestNow(t, app, node).Versions
	}
	other := versions[len(versions)-1]
	app.Requests().SelectVersion(node, other)

	app.Requests().SetDefault(node)

	if v := requestNow(t, app, node); v.Default != other || !v.Dirty {
		t.Errorf("default %q (dirty %v), want %q", v.Default, v.Dirty, other)
	}
}

func TestRequestService_SuggestSavePath_Given_an_open_request_Then_a_path_from_its_name_is_offered(t *testing.T) {
	app, _, node := openSampleRequest(t)

	if got := app.Requests().SuggestSavePath(node); got == "" {
		t.Error("no path suggested")
	}
}

func TestRequestService_SetTraceChecks_Given_one_good_and_one_bad_row_Then_the_good_one_is_kept_and_the_bad_one_explained(t *testing.T) {
	app, _, node := openSampleRequest(t)

	problems := app.Requests().SetTraceChecks(node, []vm.TraceRow{{Span: "db.query", Exists: "yes"}, {Span: "http", MaxDuration: "soon"}})

	if !slices.ContainsFunc(problems, func(p string) bool { return p != "" }) {
		t.Errorf("problems %q, want the bad duration explained", problems)
	}
	if got := requestNow(t, app, node).Current.Trace; len(got) == 0 || got[0].Span != "db.query" {
		t.Errorf("trace checks %+v", got)
	}
}

func TestRequestService_SetGraphQLReceive_Given_a_bound_on_messages_Then_the_request_holds_it(t *testing.T) {
	app, _, node := openSampleRequest(t)
	app.Requests().Edit(node, model.RequestVersion{Label: "1", Method: "POST", URL: "https://api.test/graphql", Body: model.Body{GraphQL: &model.GraphQL{Query: "subscription { tick }"}}})

	app.Requests().SetGraphQLReceive(node, &model.AsyncReceive{Count: 3})

	got := requestNow(t, app, node).Current.Body.GraphQL
	if got == nil || got.Receive == nil || got.Receive.Count != 3 {
		t.Errorf("graphql body %+v", got)
	}
}

func TestRequestService_PrettyJSON_Given_json_and_not_json_Then_only_the_first_is_laid_out(t *testing.T) {
	app, _, _ := openSampleRequest(t)

	pretty, ok := app.Requests().PrettyJSON(`{"a":1}`)
	same, bad := app.Requests().PrettyJSON(`{"a":`)

	if !ok || pretty != "{\n  \"a\": 1\n}" {
		t.Errorf("pretty %q ok %v", pretty, ok)
	}
	if bad || same != `{"a":` {
		t.Errorf("bad input: %q ok %v", same, bad)
	}
}

// Before: nothing checked that these leave a request that is not listening alone, or that a node that is not open is
// ignored: the window calls them on tab changes, whenever they happen.
func TestRequestService_Given_a_request_that_is_not_listening_Or_not_open_When_the_live_controls_are_used_Then_nothing_breaks(t *testing.T) {
	app, _, node := openSampleRequest(t)
	before := requestNow(t, app, node)

	for _, n := range []string{node, "r:no-such-node"} {
		app.Requests().LivePause(n)
		app.Requests().LiveResume(n)
		app.Requests().LiveRead(n)
		app.Requests().LiveClear(n)
		app.Requests().Cancel(n)
		app.Requests().CapturePage(n, 2)
		app.Requests().SetSnippetExclude(n, true)
		app.Requests().PickMethod(n, "no.Such/Method")
	}

	if after := requestNow(t, app, node); after.Dirty != before.Dirty || after.Error != "" {
		t.Errorf("dirty %v error %q", after.Dirty, after.Error)
	}
}
