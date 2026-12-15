// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// skipFixture is a flow where step b reads the variable step a writes.
func skipFixture(t *testing.T, events []engine.Event) (*vm.FlowRun, *vmtest.Backend, *vm.Worker) {
	t.Helper()
	b, f := flowFixture()
	f.Nodes[1].Params = []model.Field{{Key: "value", Value: "{{vars.x}}"}}
	b.Cols[0].Flows = []model.Flow{f}
	b.NextRun = &vmtest.Running{EventList: events, Result: engine.RunResult{Status: engine.StatusPassed, Report: report.Run{Vars: map[string]any{"x": "1"}}}}
	w := vmtest.SyncWorker()
	d := vm.NewFlowDoc(b, w, b.Cols[0], f)
	w.Wait()
	return vm.NewFlowRun(b, w, d), b, w
}

func toggleSkip(t *testing.T, r *vm.FlowRun, step string) {
	t.Helper()
	if err := r.ToggleSkip(step); err != nil {
		t.Fatal(err)
	}
}

func TestToggleSkip_Given_a_step_read_later_Then_the_problem_list_names_the_reader(t *testing.T) {
	// Arrange
	r, _, _ := skipFixture(t, nil)

	// Act
	toggleSkip(t, r, "a")
	problems := r.SkipProblems()

	// Assert
	if !slices.Equal(r.Skipped(), []string{"a"}) {
		t.Fatalf("skipped %v", r.Skipped())
	}
	if len(problems) != 1 || problems[0].Reader != "b" || problems[0].Skipped != "a" || !problems[0].Required {
		t.Fatalf("problems %+v", problems)
	}
	if !strings.Contains(problems[0].Text, `"b" reads vars.x`) {
		t.Errorf("text %q should say who reads what", problems[0].Text)
	}
}

func TestToggleSkip_Given_a_step_nothing_reads_Then_there_is_no_problem_and_a_second_toggle_unskips(t *testing.T) {
	// Arrange
	r, _, _ := skipFixture(t, nil)

	// Act
	toggleSkip(t, r, "b")
	problems := r.SkipProblems()
	skippedOnce := r.Skipped()
	toggleSkip(t, r, "b")

	// Assert
	if len(problems) != 0 || len(skippedOnce) != 1 || len(r.Skipped()) != 0 {
		t.Fatalf("problems %+v skipped %v then %v", problems, skippedOnce, r.Skipped())
	}
}

func TestRun_Given_a_skip_Then_the_run_input_carries_it(t *testing.T) {
	// Arrange
	r, b, w := skipFixture(t, nil)
	toggleSkip(t, r, "b")

	// Act
	r.Run("staging", nil)
	w.Wait()

	// Assert
	if !slices.Equal(b.LastRunOptions.Skip, []string{"b"}) {
		t.Fatalf("skip %v", b.LastRunOptions.Skip)
	}
}

func TestSetHold_Given_a_last_run_with_the_skipped_steps_values_Then_the_problem_goes_and_the_run_holds_them(t *testing.T) {
	// Arrange
	events := []engine.Event{engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Outputs: map[string]any{"x": "1"}}}
	r, b, w := skipFixture(t, events)
	r.Run("staging", nil)
	w.Wait()
	toggleSkip(t, r, "a")
	before := len(r.SkipProblems())

	// Act
	r.SetHold(true)
	after := len(r.SkipProblems())
	r.Run("staging", nil)
	w.Wait()

	// Assert
	if before != 1 || after != 0 {
		t.Fatalf("problems before hold %d, after %d", before, after)
	}
	if b.LastRunOptions.Prior["a"]["x"] != "1" || b.LastRunOptions.PriorVars["x"] != "1" {
		t.Fatalf("prior %v vars %v", b.LastRunOptions.Prior, b.LastRunOptions.PriorVars)
	}
}

func TestSetHold_Given_no_last_run_Then_the_problem_stays(t *testing.T) {
	// Arrange
	r, _, _ := skipFixture(t, nil)
	toggleSkip(t, r, "a")

	// Act
	r.SetHold(true)

	// Assert
	if len(r.SkipProblems()) != 1 {
		t.Fatalf("a hold with nothing to hold should not hide the problem: %+v", r.SkipProblems())
	}
}

func TestToggleSkip_Given_a_skip_When_the_flow_is_saved_Then_the_saved_flow_marks_the_step(t *testing.T) {
	// Before: the skip list lived only in the open flow, so it was gone when the flow was opened again.
	// Arrange
	r, b, w := skipFixture(t, nil)

	// Act
	if err := r.ToggleSkip("b"); err != nil {
		t.Fatal(err)
	}
	r.Doc().Save(false)
	w.Wait()

	// Assert
	saved := b.SavedFlows[len(b.SavedFlows)-1]
	if saved.Nodes[0].Skipped || !saved.Nodes[1].Skipped {
		t.Fatalf("saved skipped marks: %v %v", saved.Nodes[0].Skipped, saved.Nodes[1].Skipped)
	}
}

func TestToggleSkip_Given_a_step_that_is_not_in_the_flow_Then_it_says_so(t *testing.T) {
	// Arrange
	r, _, _ := skipFixture(t, nil)

	// Act
	err := r.ToggleSkip("nope")

	// Assert
	if err == nil || len(r.Skipped()) != 0 {
		t.Fatalf("err %v skipped %v", err, r.Skipped())
	}
}

func TestPartProblems_Given_no_earlier_run_Then_a_step_run_alone_is_warned_about_what_it_reads(t *testing.T) {
	// Arrange
	r, _, _ := skipFixture(t, nil)

	// Act
	only := r.PartProblems("b", vm.ScopeOnly)
	from := r.PartProblems("a", vm.ScopeFrom)

	// Assert
	if len(only) != 1 || !strings.Contains(only[0], "b reads vars.x, and a has no result yet") {
		t.Errorf("run alone: %q should name the reader and the step with no result", only)
	}
	if len(from) != 0 {
		t.Errorf("run from the start: %q should have nothing missing", from)
	}
}

func TestPartProblems_Given_the_earlier_step_has_a_result_Then_there_is_nothing_to_warn_about(t *testing.T) {
	// Arrange
	events := []engine.Event{
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Outputs: map[string]any{"x": "1"}},
		engine.RunFinished{Status: engine.StatusPassed},
	}
	r, _, w := skipFixture(t, events)
	r.Run("staging", nil)
	w.Wait()

	// Act
	got := r.PartProblems("b", vm.ScopeOnly)

	// Assert
	if len(got) != 0 {
		t.Errorf("problems %q after a run that gave a its outputs", got)
	}
}

// Before: a part run of a flow that had not run in this window had nothing to read, and failed halfway.
func TestFlowRun_RunPart_Given_no_run_in_this_window_Then_the_saved_run_gives_the_earlier_results(t *testing.T) {
	// Arrange
	r, b, w := skipFixture(t, nil)
	b.RunList = []flowi.RunSummary{{ID: "run1", Status: "passed", Started: time.Date(2026, 1, 2, 14, 3, 0, 0, time.UTC)}}
	b.RunDetails = map[string]flowi.RunDetail{"run1": {ID: "run1", Outputs: map[string]map[string]any{"a": {"x": "1"}}, Vars: map[string]any{"x": "1"}}}

	// Act
	problems := r.PartProblems("b", vm.ScopeOnly)
	note := r.PartSeedNote("b", vm.ScopeOnly)
	ok := r.RunPart("staging", nil, "b", vm.ScopeOnly)
	w.Wait()

	// Assert
	if len(problems) != 0 {
		t.Errorf("problems %q: the saved run has a's result", problems)
	}
	if !strings.Contains(note, "saved run at") {
		t.Errorf("note %q should name the saved run", note)
	}
	got := b.LastRunOptions
	if !ok || got.Prior["a"]["x"] != "1" || got.PriorVars["x"] != "1" {
		t.Errorf("options %+v: the saved results did not seed the run", got)
	}
}

func TestFlowRun_RunPart_Given_only_a_part_run_saved_Then_it_does_not_stand_in(t *testing.T) {
	// Arrange
	r, b, _ := skipFixture(t, nil)
	b.RunList = []flowi.RunSummary{{ID: "run1", Status: "passed", Partial: true}}
	b.RunDetails = map[string]flowi.RunDetail{"run1": {ID: "run1", Outputs: map[string]map[string]any{"a": {"x": "1"}}}}

	// Act
	problems := r.PartProblems("b", vm.ScopeOnly)

	// Assert
	if len(problems) != 1 {
		t.Errorf("problems %q: a part run is not a run of the flow", problems)
	}
}

func TestFlowRun_LoadSavedSeed_Given_it_was_loaded_Then_the_part_questions_answer_from_memory(t *testing.T) {
	// Before: each PartProblems and PartSeedNote read up to 50 run reports from disk on the UI goroutine.
	r, b, w := skipFixture(t, nil)
	b.RunList = []flowi.RunSummary{{ID: "run1", Status: "passed", Started: time.Date(2026, 1, 2, 14, 3, 0, 0, time.UTC)}}
	b.RunDetails = map[string]flowi.RunDetail{"run1": {ID: "run1", Outputs: map[string]map[string]any{"a": {"x": "1"}}}}
	loaded := make(chan struct{}, 1)
	r.LoadSavedSeed(func() { loaded <- struct{}{} })
	w.Wait()
	<-loaded
	b.Mu.Lock()
	b.RunList = nil // the disk no longer has it
	b.Mu.Unlock()

	note := r.PartSeedNote("b", vm.ScopeOnly)

	if !strings.Contains(note, "saved run at") {
		t.Fatalf("note %q: the kept saved run was not used", note)
	}
}
