// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestDraftsOf_Given_try_out_requests_and_a_flow_Then_each_is_named_by_what_was_typed_newest_first(t *testing.T) {
	// Before: Home did not list the drafts, and said nothing was set up while there were some.
	typed := model.RequestVersion{Method: "POST", URL: "https://api.test/orders?token=abc123def456"}
	c := model.Collection{
		Manifest: model.Manifest{Meta: model.Meta{ID: "S", Name: "Scratch"}},
		Requests: []model.Request{
			{Meta: model.Meta{ID: "1", Name: "untitled"}, Path: "untitled", Versions: []model.RequestVersion{{Label: "1", Method: "GET"}}},
			{Meta: model.Meta{ID: "2", Name: "untitled-2"}, Path: "untitled-2", Versions: []model.RequestVersion{{Label: "1", Method: "GET"}}, Edit: &typed, EditBase: "1"},
		},
		Flows: []model.Flow{{Meta: model.Meta{ID: "F", Name: "Try signup"}, Path: "try-signup"}},
	}

	got := vm.DraftsOf(c)

	want := []vm.DraftItem{
		{Node: "r:S:2", Kind: vm.JournalRequest, Verb: "POST", Title: "api.test/orders"},
		{Node: "r:S:1", Kind: vm.JournalRequest, Verb: "GET", Title: "untitled"},
		{Node: "f:S:F", Kind: vm.JournalFlow, Verb: "FLOW", Title: "Try signup"},
	}
	if len(got) != len(want) {
		t.Fatalf("drafts %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("draft %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
