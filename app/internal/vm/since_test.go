// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestSinceSummary_Given_runs_before_and_after_the_moment_When_counted_Then_only_the_later_ones_count(t *testing.T) {
	// Before: nothing said what happened while the person was away.
	now := at().Add(2 * time.Hour) // the report of E, 7 h old, has no ending: unfinished
	part := run("P", "failed", "app", "staging", time.Hour)
	part.Partial = true
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{
		"F1": {run("A", "failed", "schedule:n", "staging", 2*time.Hour), run("B", "passed", "schedule:n", "staging", 4*time.Hour), run("C", "passed", "schedule:n", "staging", 30*time.Hour), part},
		"F2": {run("D", "passed", "trigger:ci", "staging", 3*time.Hour), run("E", "", "app", "staging", 5*time.Hour)},
	}}
	since := at().Add(-6 * time.Hour)

	got := vm.SinceSummary(b, shopCollections(), []model.Schedule{{Name: "n", Flow: "soak"}}, since, now)

	want := vm.Since{Runs: 4, Passed: 2, Failed: 2, Scheduled: 2, ScheduledFailed: 1, FlowsFailed: 2, Schedules: 1}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	chips := got.Chips()
	if len(chips) != 3 || chips[0].Text != "2 flows failed" || chips[0].Level != "fail" || chips[1].Text != "2 scheduled runs fired, 1 failed" || chips[1].Level != "warn" || chips[2].Text != "2 runs by hand, the command line or a trigger" {
		t.Errorf("chips %+v", chips)
	}
}

func TestSinceSummary_Given_schedules_that_never_fired_Then_it_says_so_and_a_quiet_one_has_no_chips(t *testing.T) {
	b := &standingBackend{Backend: &vmtest.Backend{}}

	quiet := vm.SinceSummary(b, shopCollections(), nil, at().Add(-time.Hour), at())
	silent := vm.SinceSummary(b, shopCollections(), []model.Schedule{{Name: "n", Flow: "soak"}}, at().Add(-time.Hour), at())

	if !quiet.Quiet() || len(quiet.Chips()) != 0 {
		t.Errorf("no schedules and no runs: %+v", quiet.Chips())
	}
	if c := silent.Chips(); len(c) != 1 || c[0].Text != "no scheduled run fired" || c[0].Level != "warn" {
		t.Errorf("a schedule is on and none fired: %+v", c)
	}
}

func TestSinceSummary_Given_a_flow_with_a_full_page_of_new_runs_Then_the_counts_are_marked_as_a_floor(t *testing.T) {
	var runs []flowi.RunSummary
	for i := 0; i < 50; i++ {
		runs = append(runs, run("R", "passed", "app", "staging", time.Duration(i)*time.Minute))
	}
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{"F1": runs}}

	got := vm.SinceSummary(b, shopCollections(), nil, at().Add(-48*time.Hour), at())

	if !got.Capped || got.Chips()[0].Text[:8] != "at least" {
		t.Errorf("%+v %+v", got, got.Chips())
	}
}
