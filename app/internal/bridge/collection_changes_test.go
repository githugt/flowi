// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestCollection_Changes_Given_a_review_When_asked_Then_items_carry_changes_impact_findings_and_a_node_to_open(t *testing.T) {
	app, b := checksApp(t)
	b.Check.Review = changes.Report{Collection: "Shop", Items: []changes.Item{{
		Kind: changes.KindRequest, State: changes.Modified, ID: "R1", Name: "auth/login", File: "requests/auth/login.req.yaml",
		Summary: "URL changed",
		Changes: []changes.Change{{Section: "url", Label: "URL changed", Before: "/a", After: "/b"}},
		Impact:  []changes.Impact{{Level: changes.LevelBreaks, Text: "Breaks flow checkout.", Users: []changes.User{{Kind: "flow", Name: "checkout", ID: "F1"}}}},
		Secrets: []changes.Finding{{Level: changes.LevelHigh, Where: "header Authorization", Why: "A literal value.", Hint: "Use a secret."}},
	}, {Kind: changes.KindRequest, State: changes.Deleted, ID: "R2", Name: "gone", File: "requests/gone.req.yaml"}}}

	v := app.Collection().Changes("C1")

	if v.State != vm.ChangesOK || v.Collection != "Shop" || len(v.Items) != 2 || len(v.Gates) != 2 {
		t.Fatalf("view %+v", v)
	}
	it := v.Items[0]
	if it.Node != "r:C1:R1" || it.KindLabel != "Request" || it.StateLabel != "Changed" || it.Changes[0].After != "/b" {
		t.Errorf("item %+v", it)
	}
	if u := it.Impact[0].Users[0]; u.Node != "f:C1:F1" || it.Secrets[0].Where != "header Authorization" {
		t.Errorf("impact %+v secrets %+v", it.Impact, it.Secrets)
	}
	if v.Items[1].Node != "" {
		t.Errorf("a deleted request has nothing to open: %+v", v.Items[1])
	}
	if !b.Called("ReviewChanges C1") {
		t.Errorf("calls %v", b.CallLog())
	}
}

func TestCollection_Changes_Given_no_repository_When_asked_Then_the_view_says_so_and_has_no_items(t *testing.T) {
	// Before: nothing in the app could say a collection was not under git.
	app, b := checksApp(t)
	b.Check.ReviewErr = changes.ErrNotRepository

	v := app.Collection().Changes("C1")
	brief := app.Collection().ChangesBrief("C1")

	if v.State != vm.ChangesNotRepository || !strings.Contains(v.Message, "not in a git repository") || v.Items == nil || len(v.Items) != 0 {
		t.Fatalf("view %+v", v)
	}
	if brief.State != vm.ChangesNotRepository || brief.Changed != 0 {
		t.Errorf("brief %+v", brief)
	}
}

func TestCollection_Changes_view_marshals_with_empty_lists_not_null(t *testing.T) {
	app, _ := checksApp(t)

	raw, err := json.Marshal(app.Collection().Changes("C1"))

	if err != nil || strings.Contains(string(raw), "null") {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestCollection_Changes_Given_a_flagged_header_When_viewed_Then_only_a_row_of_a_request_can_be_moved(t *testing.T) {
	// Before: a finding said only what to do in words; nothing could act on it.
	app, b := checksApp(t)
	b.Check.Review = changes.Report{Collection: "Shop", Items: []changes.Item{
		{Kind: changes.KindRequest, State: changes.Modified, ID: "R1", Name: "auth/login", File: "requests/auth/login.req.yaml",
			Secrets: []changes.Finding{
				{Level: changes.LevelHigh, Where: "header X-Api-Key (version 1)", Name: "X-Api-Key", Version: "1", SecretName: "x_api_key", List: "Headers"},
				{Level: changes.LevelHigh, Where: "body field password", Name: "password", SecretName: "password"}}},
		{Kind: changes.KindEnvironment, State: changes.Modified, ID: "E1", Name: "staging", File: "environments/staging.yaml",
			Secrets: []changes.Finding{{Level: changes.LevelHigh, Where: "variable api_key", Name: "api_key", SecretName: "api_key", List: "Variables"}}}}}

	v := app.Collection().Changes("C1")

	row, body, env := v.Items[0].Secrets[0], v.Items[0].Secrets[1], v.Items[1].Secrets[0]
	if !row.Movable || row.List != "Headers" || row.Secret != "x_api_key" || v.Items[0].ID != "R1" {
		t.Errorf("a header row of a request: %+v", row)
	}
	if body.Movable || env.Movable {
		t.Errorf("a body field and an environment's variable are moved by hand: %+v %+v", body, env)
	}
}

func TestCollection_MoveToSecret_Given_a_selected_environment_When_moved_Then_the_backend_gets_the_finding_and_the_environment(t *testing.T) {
	app, b := checksApp(t)
	app.Workspace().SelectEnvironment("staging")

	got, err := app.Collection().MoveToSecret("C1", "R1", "1", "Headers", "X-Api-Key", "x_api_key")

	if err != nil || got.Reference != "{{secret.x_api_key}}" || got.Environment != "staging" {
		t.Fatalf("moved %+v, %v", got, err)
	}
	if !b.Called("MoveValueToSecret R1 Headers X-Api-Key x_api_key staging") {
		t.Errorf("calls %v", b.CallLog())
	}
}

func TestCollection_MoveToSecret_Given_no_environment_When_moved_Then_it_says_to_choose_one_and_changes_nothing(t *testing.T) {
	app, b := checksApp(t)
	app.Workspace().SelectEnvironment("")

	_, err := app.Collection().MoveToSecret("C1", "R1", "1", "Headers", "X-Api-Key", "x_api_key")

	if err == nil || !strings.Contains(err.Error(), "choose an environment") {
		t.Errorf("err %v", err)
	}
	for _, c := range b.CallLog() {
		if strings.HasPrefix(c, "MoveValueToSecret") {
			t.Errorf("the backend was called: %v", b.CallLog())
		}
	}
}

// Before: a draft was told to "put its folder under git", and it has no folder.
func TestCollection_Changes_Given_a_draft_When_asked_Then_it_says_to_save_it_to_a_folder_first(t *testing.T) {
	app, b := checksApp(t)
	b.Check.ReviewErr = changes.ErrNotRepository
	b.DraftIDs = map[model.ID]bool{"C1": true}
	app.Start(t.Context())

	v := app.Collection().Changes("C1")

	if v.Message != vm.ReviewDraftMessage {
		t.Fatalf("message %q", v.Message)
	}
}
