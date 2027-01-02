// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func journalCollections() []model.Collection {
	cols := shopCollections()
	cols[0].Requests = []model.Request{
		{Meta: model.Meta{ID: "R1", Name: "Create an order"}, Path: "orders/create", Versions: []model.RequestVersion{{Label: "1", Method: "POST"}}},
		{Meta: model.Meta{ID: "R2", Name: "Login"}, Path: "login", Versions: []model.RequestVersion{{Label: "1", Method: "POST"}}},
	}
	return cols
}

func saved(id string, request model.ID, status int, ago time.Duration) engine.Record {
	return engine.Record{ID: id, RunID: "run-" + id, CollectionID: "C1", RequestID: request, At: at().Add(-ago), Status: status,
		Request: engine.SentRequest{Method: "POST", URL: "https://api.test/orders"}}
}

func sentNow(rec engine.Record, status engine.Status, checks ...engine.CheckEval) vm.Exchange {
	return vm.Exchange{At: rec.At, Target: flowi.RequestTarget{Collection: rec.CollectionID, Request: rec.RequestID},
		Result: engine.SendResult{RunID: rec.RunID, Status: status, Record: &rec, Checks: checks}}
}

func journalBackend(records ...engine.Record) *standingBackend {
	return &standingBackend{Backend: &vmtest.Backend{Records: records}, runs: map[model.ID][]flowi.RunSummary{}}
}

func TestJournal_Given_a_send_of_this_session_and_saved_responses_Then_each_is_listed_once_newest_first(t *testing.T) {
	// Before: Home listed nothing of what had been sent.
	login := saved("s1", "R2", 200, time.Hour)
	order := saved("s2", "R1", 201, time.Minute)
	b := journalBackend(login, order)

	got := vm.Journal(b, journalCollections(), nil, []vm.Exchange{sentNow(order, engine.StatusPassed)}, at())

	if len(got) != 2 || got[0].Title != "Create an order" || got[1].Title != "Login" {
		t.Fatalf("entries %+v", got)
	}
	first := got[0]
	if first.Verb != "POST" || first.Where != "Shop / orders" || first.Status != "201" || first.Level != vm.JournalOK || first.Node != "r:C1:R1" {
		t.Errorf("first entry %+v", first)
	}
	if got[1].Where != "Shop" {
		t.Errorf("a request at the top of its collection is in %q", got[1].Where)
	}
}

func TestJournal_Given_a_rejected_field_Then_the_entry_says_which(t *testing.T) {
	rec := saved("s1", "R1", 422, time.Hour)
	rec.Header = []engine.Header{{Name: "Content-Type", Value: "application/json"}}
	rec.Body = engine.Body{Text: `{"errors":[{"field":"sku","message":"is out of stock"}]}`, JSON: map[string]any{"errors": []any{map[string]any{"field": "sku", "message": "is out of stock"}}}}

	got := vm.Journal(journalBackend(rec), journalCollections(), nil, nil, at())

	if len(got) != 1 || got[0].Level != vm.JournalFail || got[0].Status != "422" || !strings.Contains(got[0].Reason, "is out of stock") {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournal_Given_a_check_that_failed_a_200_Then_the_send_counts_as_failed_and_names_the_check(t *testing.T) {
	rec := saved("s1", "R1", 200, time.Hour)
	failed := engine.CheckEval{Line: "status == 201", Verdict: "failed", Note: "status is 200"}

	got := vm.Journal(journalBackend(), journalCollections(), nil, []vm.Exchange{sentNow(rec, engine.StatusFailed, failed)}, at())

	if len(got) != 1 || got[0].Level != vm.JournalFail || got[0].Reason != "check failed: status == 201 (status is 200)" {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournal_Given_a_404_that_the_checks_expect_Then_it_is_not_a_failure(t *testing.T) {
	rec := saved("s1", "R1", 404, time.Hour)
	passed := engine.CheckEval{Line: "status == 404", Verdict: "passed"}

	got := vm.Journal(journalBackend(), journalCollections(), nil, []vm.Exchange{sentNow(rec, engine.StatusPassed, passed)}, at())

	if len(got) != 1 || got[0].Level != vm.JournalOK || got[0].Reason != "" {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournal_Given_a_slow_answer_Then_it_is_marked_slow(t *testing.T) {
	rec := saved("s1", "R1", 200, time.Hour)
	rec.Timings.Total = 4200 * time.Millisecond

	got := vm.Journal(journalBackend(rec), journalCollections(), nil, nil, at())

	if len(got) != 1 || got[0].Level != vm.JournalWarn || !strings.HasPrefix(got[0].Status, "slow 4.2") {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournal_Given_a_failed_flow_run_Then_it_names_the_step_and_its_step_responses_are_not_listed_apart(t *testing.T) {
	step := saved("s1", "R1", 422, time.Hour)
	step.RunID = "R7"
	b := journalBackend(step)
	failed := run("R7", "failed", "app", "staging", time.Hour)
	failed.Nodes = []flowi.RunNodeSummary{{ID: "login", Name: "Login", Status: "passed"}, {ID: "place", Name: "Place order", Status: "failed"}}
	b.runs["F2"] = []flowi.RunSummary{failed}
	b.RunStepList = map[string]flowi.RunSteps{"R7": {Steps: []flowi.RunStep{{ID: "place", Code: 422}}}}

	got := vm.Journal(b, journalCollections(), nil, nil, at())

	if len(got) != 1 {
		t.Fatalf("entries %+v", got)
	}
	e := got[0]
	if e.Kind != vm.JournalFlow || e.Verb != "FLOW" || e.Title != "checkout" || e.Where != "Shop · 2 steps · staging" || e.Run != "R7" || e.Node != "f:C1:F2" {
		t.Errorf("entry %+v", e)
	}
	if e.Level != vm.JournalFail || e.Reason != "Place order failed with 422" {
		t.Errorf("%s %q", e.Level, e.Reason)
	}
}

func TestJournal_Given_a_pinned_example_and_a_deleted_request_Then_neither_is_listed(t *testing.T) {
	example := engine.Record{RequestID: "R1", Status: 200} // an example has no time
	gone := saved("s1", "R9", 200, time.Hour)

	got := vm.Journal(journalBackend(example, gone), journalCollections(), nil, nil, at())

	if len(got) != 0 {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournal_Given_a_request_moved_since_it_was_sent_Then_the_send_is_listed_where_the_request_is_now(t *testing.T) {
	// Before: saving a draft into a collection took its sends off the page.
	rec := saved("s1", "R1", 200, time.Hour)
	rec.CollectionID = "GONE" // where it was sent from

	got := vm.Journal(journalBackend(), journalCollections(), nil, []vm.Exchange{sentNow(rec, engine.StatusPassed)}, at())

	if len(got) != 1 || got[0].Node != "r:C1:R1" || got[0].Where != "Shop / orders" {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournal_Given_a_try_out_request_Then_what_was_sent_names_it_without_its_secrets(t *testing.T) {
	cols := []model.Collection{{
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1", Name: "Scratch"}},
		Requests: []model.Request{{Meta: model.Meta{ID: "R1", Name: "untitled"}, Path: "untitled", Versions: []model.RequestVersion{{Label: "1", Method: "GET"}}}},
	}}
	rec := saved("s1", "R1", 200, time.Hour)
	rec.Request = engine.SentRequest{Method: "GET", URL: "https://api.test/orders?token=abc123def456"}
	r := cols[0].Requests[0]
	r.Name = ""
	cols[0].Requests[0] = r

	got := vm.Journal(journalBackend(rec), cols, map[model.ID]bool{"C1": true}, nil, at())

	if len(got) != 1 || got[0].Where != "Drafts" || !strings.HasPrefix(got[0].Title, "api.test/orders") || strings.Contains(got[0].Title, "abc123def456") {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournalDay_Given_times_around_now_Then_they_are_named_as_a_person_would(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local) // a Wednesday
	cases := map[string]time.Time{
		"Today":           now.Add(-9 * time.Hour),
		"Yesterday":       now.Add(-11 * time.Hour),
		"Saturday":        now.AddDate(0, 0, -4),
		"2 December":      now.AddDate(0, 0, -7),
		"9 December 2025": now.AddDate(-1, 0, 0),
	}

	for want, when := range cases {
		if got := vm.JournalDay(when, now); got != want {
			t.Errorf("JournalDay(%v) = %q, want %q", when, got, want)
		}
	}
}

func TestJournal_Given_the_same_run_id_under_two_flows_Then_the_entries_still_have_keys_of_their_own(t *testing.T) {
	// A list keyed by an id that repeats does not draw at all.
	b := journalBackend()
	b.runs["F1"] = []flowi.RunSummary{run("R1", "passed", "app", "local", time.Hour)}
	b.runs["F2"] = []flowi.RunSummary{run("R1", "passed", "app", "local", time.Hour)}

	got := vm.Journal(b, journalCollections(), nil, nil, at())

	if len(got) != 2 || got[0].ID == got[1].ID {
		t.Fatalf("entries %+v", got)
	}
}

func TestJournal_Given_a_draft_with_a_name_or_an_id_in_its_address_Then_it_stays_recognisable(t *testing.T) {
	// Before: a named draft was listed by its address, and an id in the path left only "•••" of that.
	cols := journalCollections()
	cols[0].Requests = []model.Request{
		{Meta: model.Meta{ID: "R1", Name: "webhook site"}, Path: "untitled", Versions: []model.RequestVersion{{Label: "1", Method: "GET"}}},
		{Meta: model.Meta{ID: "R2"}, Path: "untitled-2", Versions: []model.RequestVersion{{Label: "1", Method: "GET"}}},
	}
	named, bare := saved("s1", "R1", 200, time.Minute), saved("s2", "R2", 200, time.Hour)
	named.Request.URL = "https://webhook.site/1f3c9a70-52e1-4c6b-9d0e-7a1b2c3d4e5f"
	bare.Request.URL = named.Request.URL

	got := vm.Journal(journalBackend(named, bare), cols, map[model.ID]bool{"C1": true}, nil, at())

	if len(got) != 2 || got[0].Title != "webhook site" || got[1].Title != "webhook.site/•••" {
		t.Fatalf("entries %+v", got)
	}
	if got[1].Address != "POST https://webhook.site/•••" && got[1].Address != "GET https://webhook.site/•••" {
		t.Errorf("address %q", got[1].Address)
	}
}

// Before: Home named the selected environment over sends made in any other.
func TestJournal_Given_a_send_in_an_environment_Then_the_entry_says_which(t *testing.T) {
	rec := saved("s1", "R2", 200, time.Hour)
	rec.Env = "staging"
	sent := sentNow(rec, engine.StatusPassed)

	got := vm.Journal(journalBackend(), journalCollections(), nil, []vm.Exchange{sent}, at())

	if len(got) != 1 || !strings.HasSuffix(got[0].Where, " · staging") {
		t.Errorf("entries %+v", got)
	}
}
