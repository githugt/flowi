// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestSavedRunViewOf_Given_steps_on_the_runs_clock_Then_the_bars_are_ordered_and_the_result_lines_read_like_a_live_run(t *testing.T) {
	// Before: the Steps list and the Timeline could only show the live run, so an earlier run's steps were out of reach.
	run := flowi.RunSteps{ID: "01A", Status: "failed", Steps: []flowi.RunStep{
		{ID: "pay", Status: "failed", Instances: 2, Code: 500, Start: time.Second, End: 1700 * time.Millisecond},
		{ID: "login", Status: "passed", Instances: 1, Code: 200, Start: 0, End: 200 * time.Millisecond},
		{ID: "note", Status: "skipped", Instances: 1},
	}}

	v := savedRunViewOf(run)

	if len(v.Timeline) != 2 || v.Timeline[0].Step != "login" || v.Timeline[1].Step != "pay" || v.Timeline[1].StartMs != 1000 || v.Timeline[1].EndMs != 1700 {
		t.Fatalf("timeline %+v", v.Timeline)
	}
	if v.Results["login"] != "200 · 200ms" || v.Results["pay"] != "failed · 500 · 2 runs · 700ms" || v.Results["note"] != "skipped" {
		t.Fatalf("results %+v", v.Results)
	}
	if v.Statuses["pay"] != "failed" || v.Statuses["note"] != "skipped" {
		t.Fatalf("statuses %+v", v.Statuses)
	}
}

func TestSavedStepDataOf_Given_a_step_with_outputs_and_checks_Then_the_box_lists_them_and_a_step_that_did_not_run_has_no_status(t *testing.T) {
	// Before: a saved run could not be opened on the canvas, so the box under a card only ever showed the live run.
	run := vm.SavedRun{
		Steps: flowi.RunSteps{Steps: []flowi.RunStep{{ID: "pay", Status: "failed", Instances: 2, Start: time.Second, End: 1700 * time.Millisecond}}},
		Detail: flowi.RunDetail{Steps: map[string]flowi.RunStepDetail{"pay": {
			Status: "failed", Outputs: map[string]any{"status": 500},
			Checks:   []report.Check{{Line: "status == 201", Verdict: "failed", Note: "was 500"}, {Line: "body.id", Verdict: "passed"}},
			Problems: []string{"the server said no"},
		}}},
	}

	got := savedStepDataOf(run, "pay")
	missing := savedStepDataOf(run, "later")

	if got.Status != "failed" || got.Instances != 2 || got.Duration != "700ms" || len(got.Output) != 1 || got.Output[0].Lang != vm.LangJSON {
		t.Fatalf("data %+v", got)
	}
	if len(got.Tests) != 2 || got.Tests[0].Passed || got.Tests[0].Detail != "was 500" || !got.Tests[1].Passed || len(got.Diags) != 1 {
		t.Errorf("checks %+v diags %v", got.Tests, got.Diags)
	}
	if missing.Status != "" || missing.Tests == nil || missing.Output == nil {
		t.Errorf("a step that did not run: %+v", missing)
	}
}
