// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
)

func run(status string, d time.Duration, nodes ...flowi.RunNodeSummary) flowi.RunSummary {
	return flowi.RunSummary{Status: status, Duration: d, Nodes: nodes}
}

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// Before: the runs were a list and nothing added them up.
func TestRunTrendOf_Given_runs_that_flip_Then_the_strip_runs_oldest_first_and_the_flow_is_flaky(t *testing.T) {
	// newest first, as the history keeps them
	runs := []flowi.RunSummary{run("passed", ms(100)), run("failed", ms(100)), run("passed", ms(100)), run("passed", ms(100))}

	got := RunTrendOf(runs)

	if got.Strip != "✓✓✗✓" || got.Flips != 2 || !got.Flaky {
		t.Fatalf("%+v", got)
	}
}

func TestRunTrendOf_Given_one_failure_in_a_row_of_passes_Then_it_is_not_called_flaky(t *testing.T) {
	runs := []flowi.RunSummary{run("failed", ms(100)), run("passed", ms(100)), run("passed", ms(100))}

	got := RunTrendOf(runs)

	if got.Flips != 1 || got.Flaky {
		t.Fatalf("a flow that started failing is broken, not flaky: %+v", got)
	}
}

func TestRunTrendOf_Given_a_slow_latest_run_Then_it_is_slower_than_usual_and_names_the_step(t *testing.T) {
	step := func(d int) flowi.RunNodeSummary { return flowi.RunNodeSummary{ID: "s4", Name: "pay", Duration: ms(d)} }
	runs := []flowi.RunSummary{run("passed", ms(2000), step(1900)), run("passed", ms(800), step(700)), run("passed", ms(900), step(800)), run("passed", ms(850), step(750))}

	got := RunTrendOf(runs)

	if !got.Slow || got.SlowStep != "pay" || got.SlowFactor < 2.4 || got.SlowFactor > 2.7 {
		t.Fatalf("%+v", got)
	}
	if note := got.SlowNote(); note != "pay took 2.5 times its usual time in the latest run." {
		t.Fatalf("note %q", note)
	}
}

func TestRunTrendOf_Given_a_steady_flow_Then_nothing_stands_out(t *testing.T) {
	runs := []flowi.RunSummary{run("passed", ms(820)), run("passed", ms(800)), run("passed", ms(810))}

	got := RunTrendOf(runs)

	if got.Slow || got.Flaky || got.SlowNote() != "" || got.Text() != "median 810 ms" {
		t.Fatalf("%+v %q", got, got.Text())
	}
}

func TestRunTrendOf_Given_no_runs_Then_it_is_empty(t *testing.T) {
	if got := RunTrendOf(nil); got.Text() != "" || got.Strip != "" {
		t.Fatalf("%+v", got)
	}
}

func TestRunTrendOf_Given_more_than_ten_runs_Then_only_the_latest_ten_count(t *testing.T) {
	var runs []flowi.RunSummary
	for i := 0; i < 15; i++ {
		runs = append(runs, run("passed", ms(100)))
	}

	if got := RunTrendOf(runs); len([]rune(got.Strip)) != TrendRuns {
		t.Fatalf("strip %q", got.Strip)
	}
}

// Before: the runs of a flow were a line of ticks and crosses, with no times, and a fixed failure passed without a word.
func TestBackToGreen_Given_RunsNewestFirst_When_Read_Then_OnlyAPassAfterFailuresSaysSo(t *testing.T) {
	run := func(status string) flowi.RunSummary { return flowi.RunSummary{Status: status} }

	cases := []struct {
		name string
		runs []flowi.RunSummary
		want string
	}{
		{"one failure", []flowi.RunSummary{run("passed"), run("failed"), run("passed")}, "Back to green: the flow passes again after a failed run."},
		{"two failures", []flowi.RunSummary{run("passed"), run("failed"), run("failed")}, "Back to green: the flow passes again after 2 failed runs."},
		{"a part run between", []flowi.RunSummary{run("passed"), {Status: "passed", Partial: true}, run("failed")}, "Back to green: the flow passes again after a failed run."},
		{"still green", []flowi.RunSummary{run("passed"), run("passed")}, ""},
		{"still red", []flowi.RunSummary{run("failed"), run("failed")}, ""},
		{"first run", []flowi.RunSummary{run("passed")}, ""},
	}

	for _, c := range cases {
		if got := BackToGreen(c.runs); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStepBarsOf_Given_RunsNewestFirst_When_Read_Then_EachStepHasItsRunsOldestFirst(t *testing.T) {
	step := func(status string, took time.Duration) flowi.RunSummary {
		return flowi.RunSummary{Status: status, Duration: took, Nodes: []flowi.RunNodeSummary{
			{ID: "login", Status: status, Duration: took},
			{ID: "pay", Status: "skipped"},
		}}
	}
	runs := []flowi.RunSummary{step("failed", 2*time.Second), step("passed", time.Second)}

	got := StepBarsOf(runs)

	want := []RunBar{{Status: "passed", Took: time.Second}, {Status: "failed", Took: 2 * time.Second}}
	if !slices.Equal(got["login"], want) || len(got["pay"]) != 0 {
		t.Fatalf("%v", got)
	}
}

// Before: a matrix cell that started last counted as news, and the old "Back to green" came up again.
func TestNewestCounted(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	runs := []flowi.RunSummary{{Purpose: "matrix", Started: at.Add(time.Hour)}, {Partial: true, Started: at.Add(time.Minute)}, {Status: "passed", Started: at}}
	if got := NewestCounted(runs); !got.Equal(at) {
		t.Errorf("newest = %v", got)
	}
	if got := NewestCounted(nil); !got.IsZero() {
		t.Errorf("no runs = %v", got)
	}
}
