// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

func savedRunOf(id string, started time.Time, statuses ...string) flowi.RunSummary {
	s := flowi.RunSummary{ID: id, Status: "passed", Started: started, Duration: time.Second}
	names := []string{"login", "create", "pay", "done"}
	for i, status := range statuses {
		if status == "failed" {
			s.Status = status
		}
		s.Nodes = append(s.Nodes, flowi.RunNodeSummary{ID: names[i], Status: status})
	}
	return s
}

// Before: a run in the list did not say which step failed, so each had to be opened.
func TestRunRowOf_Given_a_failed_run_When_described_Then_it_names_the_step_its_place_and_why(t *testing.T) {
	now := time.Date(2026, 3, 4, 10, 0, 0, 0, time.Local)
	run := savedRunOf("R1", now.Add(-24*time.Hour), "passed", "passed", "failed", "skipped")
	run.Trigger = "schedule:nightly"

	row := RunRowOf(run, RunReason{Code: 402, Text: "card declined"}, now)

	if row.FailedStep != "pay" || row.At != 3 || row.Of != 4 {
		t.Errorf("failed step = %q at %d of %d", row.FailedStep, row.At, row.Of)
	}
	if row.Note != "pay · 402 · card declined" || row.Day != "Yesterday" || row.Source != SourceSchedule || row.Who != "schedule nightly" {
		t.Errorf("row = %+v", row)
	}
}

// Before: nothing said what had changed since the flow last passed.
func TestFailingOf_Given_a_pass_before_the_failure_When_described_Then_it_says_what_changed(t *testing.T) {
	at := time.Date(2026, 3, 4, 1, 32, 0, 0, time.Local)
	runs := []flowi.RunSummary{
		savedRunOf("R2", at.Add(time.Hour), "passed", "passed", "failed", "skipped"),
		savedRunOf("R1", at, "passed", "passed", "passed", "passed"),
	}

	f := FailingOf(runs, map[string]RunReason{"R2": {Code: 402}}, RunReason{Code: 201})

	want := "Passed at 01:32. Since then pay answers 402 where it answered 201, so the step after it no longer runs."
	if f == nil || f.Change != want || f.LastPassed != 1 || f.At != 3 {
		t.Fatalf("failing = %+v", f)
	}
}

func TestFailingOf_Given_the_latest_run_passed_When_described_Then_there_is_nothing(t *testing.T) {
	runs := []flowi.RunSummary{savedRunOf("R1", time.Now(), "passed")}

	f := FailingOf(runs, nil, RunReason{})

	if f != nil {
		t.Errorf("failing = %+v", f)
	}
}

// Before: a timeline of a 30-step flow was 30 rows.
func TestTimelineOf_Given_a_long_flow_When_laid_out_Then_it_folds_to_the_failure_and_the_slowest(t *testing.T) {
	var s flowi.RunSummary
	var steps flowi.RunSteps
	var at time.Duration
	for i := range 20 {
		id, status, took := string(rune('a'+i)), "passed", 10*time.Millisecond
		if i == 2 {
			took = time.Second
		}
		if i == 10 {
			status = "failed"
		}
		if i > 10 {
			status, took = "skipped", 0
		}
		s.Nodes = append(s.Nodes, flowi.RunNodeSummary{ID: id, Status: status})
		steps.Steps = append(steps.Steps, flowi.RunStep{ID: id, Status: status, Start: at, End: at + took})
		at += took
	}

	v := TimelineOf(s, steps)

	shown, hidden := map[string]bool{}, 0
	for _, l := range v.Short {
		hidden += l.Gap
		if l.Gap == 0 {
			shown[l.Step.Name] = true
		}
	}
	if len(v.Steps) != 20 || !shown["c"] || !shown["j"] || !shown["k"] || hidden+len(shown) != 20 {
		t.Errorf("shown = %v, hidden = %d", shown, hidden)
	}
}

func TestHeadlineOf_Given_a_failed_call_When_described_Then_the_code_and_the_reason_lead(t *testing.T) {
	d := NodeDetail{Status: "failed", Diags: []string{"FLW-RUN-002: request failed"},
		Record: &engine.Record{Status: 402, Timings: engine.Timings{Connect: 5 * time.Millisecond, TTFB: 30 * time.Millisecond, Total: 40 * time.Millisecond}}}

	h := HeadlineOf(model.Node{}, d)

	if h.Code != "402" || h.Text != "Payment Required" || !h.Bad || h.Reason != "request failed" {
		t.Errorf("headline = %+v", h)
	}
	if len(h.Phases) != 3 || h.Phases[1].Took != 25*time.Millisecond {
		t.Errorf("phases = %+v", h.Phases)
	}
}

func TestOutputValue_Given_a_nested_path_When_read_Then_it_is_found_or_said_missing(t *testing.T) {
	d := NodeDetail{Outputs: map[string]any{"items": []any{map[string]any{"id": "o-3"}}}}

	got, ok := OutputValue(d, "items[0].id")
	_, missing := OutputValue(d, "items[1].id")

	if got != "o-3" || !ok || missing {
		t.Errorf("got %q %v, missing %v", got, ok, missing)
	}
}

// Before: a step that did not run said only "skipped". The steps are asked in the flow's order, not the ids' order,
// where "done" would come before "pay".
func TestStoppedBy_Given_a_failure_before_a_step_When_asked_Then_it_names_the_failed_step(t *testing.T) {
	nodes := []model.Node{{ID: "pay"}, {ID: "done"}}
	detail := func(id string) (NodeDetail, bool) { return NodeDetail{Status: "failed"}, id == "pay" }

	got, first := StoppedBy(nodes, "done", detail), StoppedBy(nodes, "pay", detail)

	if got != "pay" || first != "" {
		t.Errorf("done stopped by %q, pay by %q", got, first)
	}
}

func TestRunRowOf_Given_a_run_Then_it_names_itself_in_a_line(t *testing.T) {
	// Before: a run had a label and a note, but nothing said "15:30: passed in 1.90 s, started by you".
	started := time.Date(2026, 12, 27, 15, 30, 12, 0, time.Local)
	run := flowi.RunSummary{ID: "r1", Status: "passed", Started: started, Duration: 1900 * time.Millisecond}

	row := RunRowOf(run, RunReason{}, started.Add(time.Hour))

	if row.Short != "15:30" {
		t.Errorf("short = %q", row.Short)
	}
	if want := "15:30: passed in 1.90 s, started by you"; row.Title != want {
		t.Errorf("title = %q, want %q", row.Title, want)
	}
	if got := RunRowOf(run, RunReason{}, started.AddDate(0, 0, 1)).Short; got != "Yesterday 15:30" {
		t.Errorf("yesterday's run = %q", got)
	}
}
