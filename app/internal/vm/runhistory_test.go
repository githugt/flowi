// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func node(id, status string, d time.Duration) flowi.RunNodeSummary {
	return flowi.RunNodeSummary{ID: id, Status: status, Duration: d}
}

func TestCompareRuns_should_line_up_nodes_with_status_changes_and_time_gaps(t *testing.T) {
	before := flowi.RunSummary{Nodes: []flowi.RunNodeSummary{
		node("a", "passed", 100*time.Millisecond), node("b", "passed", 50*time.Millisecond), node("gone", "passed", 0)}}
	after := flowi.RunSummary{Nodes: []flowi.RunNodeSummary{
		node("a", "passed", 100*time.Millisecond), node("b", "failed", 20*time.Millisecond), node("new", "passed", 0)}}

	rows := vm.CompareRuns(before, after)

	want := []vm.DiffRow{
		{Node: "a", Before: "passed", After: "passed"},
		{Node: "b", Before: "passed", After: "failed", DurationGap: "-30ms", Changed: true},
		{Node: "new", After: "passed", Changed: true},
		{Node: "gone", Before: "passed", Changed: true},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows %+v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("row %d: got %+v want %+v", i, rows[i], want[i])
		}
	}
}

func TestRunHistory_should_load_newest_first_and_compare_older_runs_with_the_newest(t *testing.T) {
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	b.RunList = []flowi.RunSummary{
		{ID: "new", Nodes: []flowi.RunNodeSummary{node("a", "failed", 0)}},
		{ID: "old", Nodes: []flowi.RunNodeSummary{node("a", "passed", 0)}},
	}
	w := vmtest.SyncWorker()
	doc := vm.NewFlowDoc(b, w, b.Cols[0], f)
	h := vm.NewRunHistory(b, w, doc)
	changed := 0
	h.OnChange(func() { changed++ })

	h.Load()

	rows := h.CompareWithLatest(1)
	if changed != 1 || len(h.Runs()) != 2 || len(rows) != 1 || !rows[0].Changed || rows[0].Before != "passed" {
		t.Fatalf("changed %d runs %d rows %+v", changed, len(h.Runs()), rows)
	}
	if h.CompareWithLatest(0) != nil || h.CompareWithLatest(5) != nil {
		t.Fatal("the newest run has nothing to compare with")
	}
}

func TestRunHistory_should_compare_any_two_runs_in_depth(t *testing.T) {
	// Arrange
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	b.RunList = []flowi.RunSummary{
		{ID: "c", Nodes: []flowi.RunNodeSummary{node("a", "passed", 0)}},
		{ID: "b", Nodes: []flowi.RunNodeSummary{node("a", "passed", 0)}},
		{ID: "a", Nodes: []flowi.RunNodeSummary{node("a", "failed", 0)}},
	}
	b.RunDetails = map[string]flowi.RunDetail{
		"a": {Outputs: map[string]map[string]any{"a": {"body": "one"}}, Vars: map[string]any{"n": 1}},
		"b": {Outputs: map[string]map[string]any{"a": {"body": "two"}}, Vars: map[string]any{"n": 2}},
	}
	w := vmtest.SyncWorker()
	h := vm.NewRunHistory(b, w, vm.NewFlowDoc(b, w, b.Cols[0], f))
	h.Load()

	// Act
	rows := h.Between(2, 1)
	var got vm.RunComparison
	var gotErr error
	h.CompareInDepth(2, 1, func(c vm.RunComparison, err error) { got, gotErr = c, err })

	// Assert
	if len(rows) != 1 || rows[0].Before != "failed" || rows[0].After != "passed" {
		t.Fatalf("rows %+v: the earlier run is the one compared from", rows)
	}
	if gotErr != nil || len(got.Nodes["a"]) == 0 || len(got.Vars) != 1 || got.Vars[0].Name != "n" {
		t.Fatalf("comparison %+v err %v", got, gotErr)
	}
}

func TestRunHistory_Given_a_report_that_cannot_be_read_Then_the_comparison_says_so(t *testing.T) {
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	b.RunList = []flowi.RunSummary{{ID: "x"}, {ID: "y"}}
	w := vmtest.SyncWorker()
	h := vm.NewRunHistory(b, w, vm.NewFlowDoc(b, w, b.Cols[0], f))
	h.Load()
	var gotErr error

	h.CompareInDepth(0, 1, func(_ vm.RunComparison, err error) { gotErr = err })

	if gotErr == nil {
		t.Fatal("a run whose report is gone must be reported, not shown as no difference")
	}
}

func TestRunLabel_Given_a_run_with_steps_Then_the_label_counts_them(t *testing.T) {
	// Before: the label gave the time but not the number of steps, so a run that stopped early looked like a quick one.
	one := flowi.RunSummary{Status: "passed", Duration: 3200 * time.Millisecond, Nodes: []flowi.RunNodeSummary{node("a", "passed", time.Second)}}
	many := flowi.RunSummary{Status: "failed", Duration: time.Second, Env: "local", Nodes: []flowi.RunNodeSummary{node("a", "passed", 0), node("b", "failed", 0)}}

	if got := vm.RunLabel(one); got != "passed · 3.2s · 1 step" {
		t.Fatalf("one step: %q", got)
	}
	if got := vm.RunLabel(many); got != "failed · 1s · 2 steps · local" {
		t.Fatalf("two steps: %q", got)
	}
}

func TestRunLabel_Given_a_run_that_left_steps_out_Then_the_label_counts_them(t *testing.T) {
	// Before: a run with two steps skipped looked like one that ran everything.
	s := flowi.RunSummary{Status: "passed", Duration: time.Second, Nodes: []flowi.RunNodeSummary{node("a", "passed", 0), node("b", "skipped", 0), node("c", "skipped", 0)}}

	if got := vm.RunLabel(s); got != "passed · 1s · 3 steps · 2 skipped" {
		t.Fatalf("%q", got)
	}
}

func TestRunLabel_Given_a_run_made_for_something_else_Then_the_label_says_what(t *testing.T) {
	// Before: a run of one step or a matrix cell was listed like a run of the flow, though it does not count for it.
	tests := map[string]struct {
		s    flowi.RunSummary
		want string
	}{
		"one part": {flowi.RunSummary{Status: "passed", Duration: time.Second, Partial: true, Purpose: "step"}, "passed · 1s · one part of the flow"},
		"a cell":   {flowi.RunSummary{Status: "failed", Duration: time.Second, Purpose: "matrix"}, "failed · 1s · matrix cell"},
		"partial":  {flowi.RunSummary{Status: "passed", Duration: time.Second, Partial: true}, "passed · 1s · part of the flow"},
		"the flow": {flowi.RunSummary{Status: "passed", Duration: time.Second}, "passed · 1s"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := vm.RunLabel(tt.s); got != tt.want {
				t.Fatalf("%q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunTrendOf_Given_runs_made_for_something_else_Then_they_are_left_out(t *testing.T) {
	// Before: each matrix cell and each run of one step was in the strip and lowered the median time.
	runs := []flowi.RunSummary{
		{Status: "failed", Duration: time.Second, Purpose: "matrix"},
		{Status: "passed", Duration: 10 * time.Millisecond, Partial: true, Purpose: "step"},
		{Status: "passed", Duration: 3 * time.Second},
		{Status: "passed", Duration: 2 * time.Second},
		{Status: "passed", Duration: time.Second},
	}

	got := vm.RunTrendOf(runs)

	if got.Strip != "✓✓✓" || got.Median != 2*time.Second || got.Flips != 0 {
		t.Fatalf("strip %q median %v flips %d", got.Strip, got.Median, got.Flips)
	}
}

func TestRunLabel_Given_a_run_with_a_trigger_Then_the_label_says_who_started_it(t *testing.T) {
	// Before: the list did not say who started a run, so a failure from the HTTP trigger looked like one of your own.
	s := flowi.RunSummary{Status: "passed", Duration: time.Second, Trigger: "trigger"}

	if got := vm.RunLabel(s); got != "passed · 1s · by trigger" {
		t.Fatalf("%q", got)
	}
}

func TestRunLabel_Given_a_run_started_by_a_schedule_Then_the_label_names_the_schedule(t *testing.T) {
	// Before: a scheduled run was recorded as "trigger", so the list could not tell it from a call to the HTTP trigger.
	s := flowi.RunSummary{Status: "failed", Duration: time.Second, Trigger: "schedule:nightly"}

	if got := vm.RunLabel(s); got != "failed · 1s · by schedule nightly" {
		t.Fatalf("%q", got)
	}
}

func historyOf(t *testing.T, ids ...string) (*vm.RunHistory, *vmtest.Backend) {
	t.Helper()
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	for _, id := range ids {
		b.RunList = append(b.RunList, flowi.RunSummary{ID: id, Status: "passed"})
	}
	w := vmtest.SyncWorker()
	h := vm.NewRunHistory(b, w, vm.NewFlowDoc(b, w, b.Cols[0], f))
	h.Load()
	return h, b
}

func TestRunHistory_Given_saved_runs_When_one_is_deleted_Then_the_list_loses_only_it(t *testing.T) {
	// Before: the Runs tab could only show saved runs, never remove one.
	h, _ := historyOf(t, "c", "b", "a")
	var gotErr error

	h.Delete("b", func(err error) { gotErr = err })

	runs := h.Runs()
	if gotErr != nil || len(runs) != 2 || runs[0].ID != "c" || runs[1].ID != "a" {
		t.Fatalf("err %v runs %+v", gotErr, runs)
	}
}

func TestRunHistory_Given_saved_runs_When_cleared_Then_the_list_is_empty_and_the_count_is_reported(t *testing.T) {
	h, _ := historyOf(t, "c", "b", "a")
	var count int
	var gotErr error

	h.Clear(func(n int, err error) { count, gotErr = n, err })

	if gotErr != nil || count != 3 || len(h.Runs()) != 0 {
		t.Fatalf("count %d err %v runs %+v", count, gotErr, h.Runs())
	}
}

func TestRunHistory_Given_the_backend_fails_When_cleared_Then_the_error_is_reported(t *testing.T) {
	h, b := historyOf(t, "a")
	b.NewErr = errors.New("disk is read-only")
	var gotErr error

	h.Clear(func(_ int, err error) { gotErr = err })

	if gotErr == nil {
		t.Fatal("a failed clear must say so")
	}
}

func TestRunHistory_Given_a_saved_run_When_its_steps_are_read_Then_they_come_back_and_an_unknown_run_says_so(t *testing.T) {
	h, b := historyOf(t, "a")
	b.RunStepList = map[string]flowi.RunSteps{"a": {ID: "a", Steps: []flowi.RunStep{{ID: "login", Status: "passed"}}}}
	var got flowi.RunSteps
	var gotErr, missErr error

	h.Steps("a", func(r flowi.RunSteps, err error) { got, gotErr = r, err })
	h.Steps("zzz", func(_ flowi.RunSteps, err error) { missErr = err })

	if gotErr != nil || len(got.Steps) != 1 || got.Steps[0].ID != "login" || missErr == nil {
		t.Fatalf("got %+v err %v miss %v", got, gotErr, missErr)
	}
}

// Before: a failed run in the list did not say why, so it had to be opened to find out.
func TestRunHistory_Given_a_failed_run_When_loaded_Then_its_row_says_the_code_and_the_first_problem(t *testing.T) {
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	b.RunList = []flowi.RunSummary{{ID: "new", Status: "failed", Nodes: []flowi.RunNodeSummary{node("a", "failed", 0)}}}
	b.RunStepList = map[string]flowi.RunSteps{"new": {Steps: []flowi.RunStep{{ID: "a", Code: 402}}}}
	b.RunDetails = map[string]flowi.RunDetail{"new": {Steps: map[string]flowi.RunStepDetail{"a": {Problems: []string{"FLW-RUN-001: assertion failed: status is 201"}}}}}
	w := vmtest.SyncWorker()
	h := vm.NewRunHistory(b, w, vm.NewFlowDoc(b, w, b.Cols[0], f))

	h.Load()

	if note := h.Row(0, time.Now()).Note; note != "a · 402 · status is 201" {
		t.Errorf("note = %q", note)
	}
}
