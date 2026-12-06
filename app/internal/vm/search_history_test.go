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

func record(id string, status int, ago time.Duration, body string) engine.Record {
	return engine.Record{ID: id, CollectionID: "C1", RequestID: model.ID("R-" + id[:1]), RequestPath: "orders/" + id, At: at().Add(-ago), Status: status,
		Request: engine.SentRequest{Method: "GET", URL: "https://api.test/orders"}, Body: engine.Body{Text: body}}
}

func historyBackend() *standingBackend {
	return &standingBackend{
		Backend: &vmtest.Backend{Records: []engine.Record{
			record("a1", 503, time.Hour, `{"error":"upstream timeout while reading the ledger"}`),
			record("a2", 200, 2*time.Hour, `{"ok":true,"token":"eyJhbGciOiJIUzI1NiJ9abcdefghij1234"}`),
			record("b1", 404, 30*time.Hour, `{"error":"order not found"}`),
		}},
		runs: map[model.ID][]flowi.RunSummary{
			"F1": {run("R2", "failed", "schedule:nightly", "staging", time.Hour), run("R1", "passed", "schedule:nightly", "staging", 25*time.Hour)},
			"F2": {run("R9", "passed", "app", "local", 3*time.Hour)},
		},
	}
}

func TestSearchHistory_Given_saved_responses_When_a_word_is_in_a_body_Then_the_response_is_found_with_a_stretch_around_it(t *testing.T) {
	// Before: a response could not be found by what it said.
	got := vm.SearchHistory(historyBackend(), shopCollections(), vm.HistoryQuery{Words: []string{"LEDGER"}, Response: []string{"5xx"}}, at())

	if len(got) != 1 || got[0].Kind != vm.HistoryResponse || got[0].Status != "503" || !got[0].Bad || got[0].Node != "r:C1:R-a" {
		t.Fatalf("hits %+v", got)
	}
	if got[0].SnippetLabel != "Response" || !strings.Contains(got[0].Snippet, "ledger") {
		t.Errorf("snippet %q (%s)", got[0].Snippet, got[0].SnippetLabel)
	}
}

func TestSearchHistory_Given_a_token_in_a_response_Then_it_is_neither_found_nor_shown(t *testing.T) {
	got := vm.SearchHistory(historyBackend(), shopCollections(), vm.HistoryQuery{Words: []string{"abcdefghij1234"}, Response: []string{"ok"}}, at())
	shown := vm.SearchHistory(historyBackend(), shopCollections(), vm.HistoryQuery{Words: []string{"token"}, Response: []string{"200"}}, at())

	if len(got) != 0 {
		t.Errorf("a credential-looking run of characters was searchable: %+v", got)
	}
	if len(shown) != 1 || strings.Contains(shown[0].Snippet, "eyJ") || !strings.Contains(shown[0].Snippet, "•••") {
		t.Errorf("snippet %+v", shown)
	}
}

func TestSearchHistory_Given_response_terms_When_filtered_Then_the_status_prefix_or_class_decides(t *testing.T) {
	prefix := vm.SearchHistory(historyBackend(), shopCollections(), vm.HistoryQuery{Response: []string{"404"}}, at())
	failed := vm.SearchHistory(historyBackend(), shopCollections(), vm.HistoryQuery{Response: []string{"failed"}}, at())

	if len(prefix) != 1 || prefix[0].Status != "404" {
		t.Errorf("404: %+v", prefix)
	}
	if len(failed) != 2 || failed[0].Status != "503" { // newest first
		t.Errorf("failed: %+v", failed)
	}
}

func TestSearchHistory_Given_runs_When_last_failed_Then_only_each_flows_newest_run_counts(t *testing.T) {
	got := vm.SearchHistory(historyBackend(), shopCollections(), vm.HistoryQuery{Last: []string{"failed"}}, at())

	// Both responses with an error status would also be listed; the runs are what is asked about here.
	var runs []vm.HistoryHit
	for _, h := range got {
		if h.Kind == vm.HistoryRun {
			runs = append(runs, h)
		}
	}
	if len(runs) != 1 || runs[0].Run != "R2" || runs[0].Node != "f:C1:F1" || !runs[0].Bad {
		t.Fatalf("runs %+v", runs)
	}
}

func TestSearchHistory_Given_a_span_When_last_is_hours_Then_older_runs_and_responses_are_left_out(t *testing.T) {
	got := vm.SearchHistory(historyBackend(), shopCollections(), vm.HistoryQuery{Last: []string{"2h"}}, at())

	ids := map[string]bool{}
	for _, h := range got {
		ids[h.ID] = true
	}
	if !ids["run:R2"] || ids["run:R1"] || ids["run:R9"] || ids["response:b1"] {
		t.Errorf("ids %v", ids)
	}
}

func TestSearchHistory_Given_no_word_and_no_term_Then_nothing_is_found_and_a_run_is_found_by_a_step_name(t *testing.T) {
	b := historyBackend()
	r := run("R3", "failed", "trigger:ci", "staging", time.Hour)
	r.Nodes = []flowi.RunNodeSummary{{ID: "pay", Name: "Pay invoice", Status: "failed"}}
	b.runs["F2"] = []flowi.RunSummary{r}

	none := vm.SearchHistory(b, shopCollections(), vm.HistoryQuery{}, at())
	byStep := vm.SearchHistory(b, shopCollections(), vm.HistoryQuery{Words: []string{"invoice"}}, at())

	if len(none) != 0 {
		t.Errorf("hits %+v", none)
	}
	if len(byStep) != 1 || byStep[0].Run != "R3" || byStep[0].SnippetLabel != "Step" {
		t.Errorf("by step %+v", byStep)
	}
}
