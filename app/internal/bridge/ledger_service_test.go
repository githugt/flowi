// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

type memoryLedger struct {
	entries []flowi.LedgerEntry
	cleaned flowi.FlowTarget
	run     string
	only    []int
	result  flowi.CleanupResult
	err     error
}

func (m *memoryLedger) Ledger(model.ID) ([]flowi.LedgerEntry, error) { return m.entries, m.err }
func (m *memoryLedger) CleanUpOnly(_ context.Context, t flowi.FlowTarget, run string, only []int) (flowi.CleanupResult, error) {
	m.cleaned, m.run, m.only = t, run, only
	return m.result, m.err
}

func ledgerEntry(run, label, state string, secret bool, at time.Time) flowi.LedgerEntry {
	return flowi.LedgerEntry{Flow: "F1", FlowPath: "orders", FlowName: "Orders", Run: run, Env: "staging", Started: at, Resource: report.Resource{
		Label: label, Request: "orders/delete", With: map[string]string{"kind": "order", "id": label}, State: state, Secret: secret}}
}

func ledgerApp(t *testing.T, m *memoryLedger) *bridge.App {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithLedger(m))
	app.Start(t.Context())
	return app
}

// Before: n/a. What a run left behind was only in that run's report.
func TestLedgerService_State_Given_entries_of_two_runs_Then_they_are_grouped_by_run_in_order_with_the_values_as_one_line(t *testing.T) {
	now := time.Now()
	m := &memoryLedger{entries: []flowi.LedgerEntry{
		ledgerEntry("r2", "o-2", report.ResourceFailed, false, now), ledgerEntry("r2", "o-1", report.ResourcePending, false, now), ledgerEntry("r1", "o-0", report.ResourcePending, true, now.Add(-time.Hour)),
	}}
	app := ledgerApp(t, m)

	v := app.Ledger().State()

	if len(v.Scopes) != 1 || len(v.Scopes[0].Runs) != 2 {
		t.Fatalf("view %+v", v)
	}
	r2, r1 := v.Scopes[0].Runs[0], v.Scopes[0].Runs[1]
	if r2.Run != "r2" || len(r2.Entries) != 2 || r2.Entries[0].With != "id=o-2, kind=order" || !r2.Removable || r2.FlowName != "Orders" {
		t.Errorf("r2 %+v", r2)
	}
	if r1.Removable || r1.Entries[0].Removable {
		t.Errorf("a run whose only entry held a secret cannot be removed: %+v", r1)
	}
}

func TestLedgerService_State_Given_the_library_cannot_read_the_runs_Then_the_scope_says_why_and_the_rest_still_shows(t *testing.T) {
	app := ledgerApp(t, &memoryLedger{err: errors.New("reading the saved runs: permission denied")})

	v := app.Ledger().State()

	if len(v.Scopes) != 1 || v.Scopes[0].Error == "" || len(v.Scopes[0].Runs) != 0 {
		t.Fatalf("view %+v", v)
	}
}

func TestLedgerService_Clean_Given_a_run_Then_it_names_the_collection_flow_and_run_and_reports_the_counts(t *testing.T) {
	m := &memoryLedger{result: flowi.CleanupResult{Removed: 2, Failed: 1, Skipped: 1, Problems: []string{"o-9: the server answered 500"}}}
	app := ledgerApp(t, m)

	// Before: a run's leftovers could only be removed all at once.
	got := app.Ledger().Clean("C1", "F1", "r2", []int{1})

	if m.cleaned.Collection != "C1" || m.cleaned.Flow != "F1" || m.run != "r2" || !slices.Equal(m.only, []int{1}) {
		t.Errorf("asked for %+v %q", m.cleaned, m.run)
	}
	if got.Removed != 2 || got.Failed != 1 || got.Skipped != 1 || len(got.Problems) != 1 || got.Error != "" {
		t.Errorf("result %+v", got)
	}
}

func TestLedgerService_Clean_Given_an_error_Then_it_comes_back_as_text_and_given_no_ledger_it_says_so(t *testing.T) {
	failing := ledgerApp(t, &memoryLedger{err: errors.New("the saved run r2 could not be read")})
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	failed := failing.Ledger().Clean("C1", "F1", "r2", []int{0})
	without := app.Ledger().Clean("C1", "F1", "r2", []int{0})

	if failed.Error == "" || without.Error == "" || len(app.Ledger().State().Scopes) != 0 {
		t.Fatalf("failed %+v without %+v", failed, without)
	}
}
