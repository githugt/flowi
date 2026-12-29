// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// debugFixture is the skip fixture's flow (steps a, b, p) whose runs pass and leave x = 1.
func debugFixture(t *testing.T) (*vm.FlowRun, *vmtest.Backend, *vm.Worker) {
	t.Helper()
	r, b, w := skipFixture(t, []engine.Event{engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Outputs: map[string]any{"x": "1"}}})
	return r, b, w
}

func onlyOf(b *vmtest.Backend, call int) []string { return b.RunOptionsLog[call].Only }

func TestDebug_Given_a_breakpoint_Then_the_run_goes_up_to_it_and_pauses_before_it(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("b")

	// Act
	r.Debug("staging", nil)
	w.Wait()

	// Assert
	if !slices.Equal(onlyOf(b, 0), []string{"a"}) || r.Paused() != "b" || r.Running() {
		t.Fatalf("only %v paused %q running %v", onlyOf(b, 0), r.Paused(), r.Running())
	}
}

func TestDebug_Given_a_pause_When_continued_Then_the_rest_runs_from_the_paused_step_and_the_session_ends(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("b")
	r.Debug("staging", nil)
	w.Wait()

	// Act
	r.Continue()
	w.Wait()

	// Assert
	if len(b.RunOptionsLog) != 2 || !slices.Equal(onlyOf(b, 1), []string{"b", "p"}) || r.Paused() != "" {
		t.Fatalf("runs %d only %v paused %q", len(b.RunOptionsLog), onlyOf(b, 1), r.Paused())
	}
	if b.RunOptionsLog[1].Prior["a"]["x"] != "1" {
		t.Errorf("the second part stands on what the first left: %v", b.RunOptionsLog[1].Prior)
	}
}

func TestDebug_Given_two_breakpoints_Then_each_segment_stops_at_the_next(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("a")
	_ = r.ToggleBreak("p")

	// Act
	r.Debug("staging", nil)
	w.Wait()
	atStart := r.Paused()
	callsAtStart := len(b.RunOptionsLog)
	r.Continue()
	w.Wait()
	secondStop := r.Paused()
	r.Continue()
	w.Wait()

	// Assert
	if atStart != "a" || callsAtStart != 0 {
		t.Errorf("a breakpoint on the first step pauses before anything runs: paused %q after %d runs", atStart, callsAtStart)
	}
	if secondStop != "p" || !slices.Equal(onlyOf(b, 0), []string{"a", "b"}) || !slices.Equal(onlyOf(b, 1), []string{"p"}) || r.Paused() != "" {
		t.Fatalf("second stop %q, runs %v / %v, paused now %q", secondStop, onlyOf(b, 0), onlyOf(b, 1), r.Paused())
	}
}

func TestStep_Given_a_pause_Then_one_step_runs_and_it_pauses_before_the_next(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("a")
	r.Debug("staging", nil)
	w.Wait()

	// Act
	r.Step()
	w.Wait()

	// Assert
	if !slices.Equal(onlyOf(b, 0), []string{"a"}) || r.Paused() != "b" {
		t.Fatalf("only %v paused %q", onlyOf(b, 0), r.Paused())
	}
}

func TestDebug_Given_no_breakpoint_Then_it_is_an_ordinary_run(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)

	// Act
	r.Debug("staging", nil)
	w.Wait()

	// Assert
	if len(b.RunOptionsLog) != 1 || b.RunOptionsLog[0].Only != nil || r.Paused() != "" {
		t.Fatalf("runs %+v paused %q", b.RunOptionsLog, r.Paused())
	}
}

func TestDebug_Given_a_segment_that_fails_Then_it_does_not_pause_for_the_next_breakpoint(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	b.NextRun.Result = engine.RunResult{Status: engine.StatusFailed}
	_ = r.ToggleBreak("b")

	// Act
	r.Debug("staging", nil)
	w.Wait()

	// Assert
	if r.Paused() != "" {
		t.Fatalf("a failed run must stop, not pause: %q", r.Paused())
	}
}

func TestSetVar_Given_a_pause_When_a_variable_is_changed_Then_the_next_part_runs_with_the_new_value(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("b")
	r.Debug("staging", nil)
	w.Wait()

	// Act
	r.SetVar("x", "99")
	r.SetVar("flag", "true")
	r.Continue()
	w.Wait()

	// Assert
	got := b.RunOptionsLog[1].PriorVars
	if got["x"] != float64(99) || got["flag"] != true {
		t.Fatalf("vars %v: a typed value reads as JSON", got)
	}
}

func TestSetOutput_Given_a_pause_When_a_steps_output_is_changed_Then_later_steps_read_the_new_value(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("b")
	r.Debug("staging", nil)
	w.Wait()

	// Act
	r.SetOutput("a", "x", `"patched"`)
	r.Continue()
	w.Wait()

	// Assert
	if b.RunOptionsLog[1].Prior["a"]["x"] != "patched" {
		t.Fatalf("prior %v", b.RunOptionsLog[1].Prior)
	}
}

func TestStopDebugging_Given_a_pause_Then_the_session_ends_and_continue_does_nothing(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("b")
	r.Debug("staging", nil)
	w.Wait()

	// Act
	r.StopDebugging()
	r.Continue()
	w.Wait()

	// Assert
	if r.Paused() != "" || len(b.RunOptionsLog) != 1 {
		t.Fatalf("paused %q runs %d", r.Paused(), len(b.RunOptionsLog))
	}
}

func TestToggleBreak_Given_steps_Then_they_are_listed_in_flow_order_and_a_second_toggle_removes(t *testing.T) {
	// Arrange
	r, _, _ := debugFixture(t)

	// Act
	_ = r.ToggleBreak("p")
	_ = r.ToggleBreak("a")
	_ = r.ToggleBreak("ghost")
	order := r.Breaks()
	_ = r.ToggleBreak("p")

	// Assert
	if !slices.Equal(order, []string{"a", "p"}) || !slices.Equal(r.Breaks(), []string{"a"}) {
		t.Fatalf("breaks %v then %v", order, r.Breaks())
	}
}

var _ = report.Run{}

func TestToggleBreak_Given_a_step_inside_another_Then_it_is_refused_naming_the_step_that_holds_it(t *testing.T) {
	// Before: a breakpoint on a step inside a loop or a branch was dropped without a word, and the run never paused.
	r, _, _ := debugFixture(t)

	err := r.ToggleBreak("x")

	if err == nil || !strings.Contains(err.Error(), "x is inside p") || !strings.Contains(err.Error(), "put it on p") {
		t.Fatalf("err %v", err)
	}
	if len(r.Breaks()) != 0 {
		t.Fatalf("breaks %v", r.Breaks())
	}
	if err := r.ToggleBreak("ghost"); err == nil || !strings.Contains(err.Error(), "no step ghost") {
		t.Fatalf("an unknown step: %v", err)
	}
}

func TestRun_Given_a_session_paused_When_run_is_pressed_Then_the_session_ends_and_the_whole_flow_runs_once(t *testing.T) {
	// Before: Run during a pause started a whole run and the session then paused again at the next breakpoint, its
	// parts out of step with the results.
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("b")
	_ = r.ToggleBreak("p")
	r.Debug("staging", nil)
	w.Wait()

	r.Run("staging", nil)
	w.Wait()

	if r.Paused() != "" || len(b.RunOptionsLog) != 2 || b.RunOptionsLog[1].Only != nil {
		t.Fatalf("paused %q, runs %d, last only %v", r.Paused(), len(b.RunOptionsLog), b.RunOptionsLog[len(b.RunOptionsLog)-1].Only)
	}
	r.Continue() // there is no session left to continue
	w.Wait()
	if len(b.RunOptionsLog) != 2 {
		t.Fatalf("Continue ran after the session ended: %d runs", len(b.RunOptionsLog))
	}
}

func TestRunPart_Given_a_session_paused_Then_running_a_part_by_hand_ends_it(t *testing.T) {
	r, _, w := debugFixture(t)
	_ = r.ToggleBreak("b")
	r.Debug("staging", nil)
	w.Wait()

	ok := r.RunPart("staging", nil, "a", vm.ScopeOnly)
	w.Wait()

	if !ok || r.Paused() != "" {
		t.Fatalf("ok %v paused %q", ok, r.Paused())
	}
}

func TestDebug_Given_several_parts_Then_they_all_use_the_seed_of_the_first_so_generated_values_agree(t *testing.T) {
	// Arrange
	r, b, w := debugFixture(t)
	b.NextRun.Result.Seed = 777
	_ = r.ToggleBreak("b")
	_ = r.ToggleBreak("p")

	// Act
	r.Debug("staging", nil)
	w.Wait()
	r.Continue()
	w.Wait()
	r.Continue()
	w.Wait()

	// Assert
	if len(b.RunOptionsLog) != 3 {
		t.Fatalf("runs %d", len(b.RunOptionsLog))
	}
	if b.RunOptionsLog[0].Seed != 0 || b.RunOptionsLog[1].Seed != 777 || b.RunOptionsLog[2].Seed != 777 {
		t.Fatalf("seeds %d %d %d: the first part picks one, the rest repeat it", b.RunOptionsLog[0].Seed, b.RunOptionsLog[1].Seed, b.RunOptionsLog[2].Seed)
	}
}

// failingFirstPart makes the first part's steps a (passed) and b (failed), as a flow that stops at b does.
func failingFirstPart(b *vmtest.Backend) {
	b.NextRun = &vmtest.Running{
		EventList: []engine.Event{
			engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Outputs: map[string]any{"x": "1"}},
			engine.NodeFinished{Path: "b", Node: "b", Status: engine.StatusFailed},
		},
		Result: engine.RunResult{Status: engine.StatusFailed, Report: report.Run{Vars: map[string]any{"x": "1"}}},
	}
}

func TestDebug_Given_a_step_that_fails_Then_the_session_pauses_at_it_and_says_so(t *testing.T) {
	// Before: a failed part ended the session, and the person started over from the top to try a correction.
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("p")
	failingFirstPart(b)

	r.Debug("staging", nil)
	w.Wait()

	if r.Paused() != "b" || !r.PausedOnFailure() || r.Running() {
		t.Fatalf("paused %q on failure %v running %v", r.Paused(), r.PausedOnFailure(), r.Running())
	}
}

func TestDebug_Given_a_failure_When_a_variable_is_fixed_and_continued_Then_the_failed_step_runs_again_with_it(t *testing.T) {
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("p")
	failingFirstPart(b)
	r.Debug("staging", nil)
	w.Wait()
	r.SetVar("x", "2")
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed}}

	r.Continue()
	w.Wait()

	if !slices.Equal(onlyOf(b, 1), []string{"b"}) || b.RunOptionsLog[1].PriorVars["x"] != float64(2) {
		t.Fatalf("second part only %v vars %v", onlyOf(b, 1), b.RunOptionsLog[1].PriorVars)
	}
	if r.Paused() != "p" || r.PausedOnFailure() {
		t.Errorf("the corrected step passed, so the session goes on to the next breakpoint: paused %q on failure %v", r.Paused(), r.PausedOnFailure())
	}
}

func TestDebug_Given_a_failure_When_the_retry_fails_again_Then_it_pauses_at_the_step_again(t *testing.T) {
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("p")
	failingFirstPart(b)
	r.Debug("staging", nil)
	w.Wait()
	failingFirstPart(b)

	r.Step()
	w.Wait()

	if r.Paused() != "b" || !r.PausedOnFailure() {
		t.Fatalf("paused %q on failure %v", r.Paused(), r.PausedOnFailure())
	}
}

func TestDebug_Given_a_failure_When_stopped_Then_the_session_ends(t *testing.T) {
	r, b, w := debugFixture(t)
	_ = r.ToggleBreak("p")
	failingFirstPart(b)
	r.Debug("staging", nil)
	w.Wait()

	r.StopDebugging()
	r.Continue()
	w.Wait()

	if r.Paused() != "" || r.PausedOnFailure() || len(b.RunOptionsLog) != 1 {
		t.Fatalf("paused %q runs %d", r.Paused(), len(b.RunOptionsLog))
	}
}

func TestSetBreakCondition_Given_a_false_condition_Then_the_run_goes_past_the_breakpoint(t *testing.T) {
	// Before: a breakpoint always paused, even when what the person wanted to look at was not there yet.
	r, b, w := debugFixture(t)
	if err := r.SetBreakCondition("b", `vars.x == "2"`); err != nil {
		t.Fatal(err)
	}

	r.Debug("staging", nil)
	w.Wait()

	if r.Paused() != "" || len(b.RunOptionsLog) != 2 || !slices.Equal(onlyOf(b, 1), []string{"b", "p"}) {
		t.Fatalf("paused %q runs %d second %v", r.Paused(), len(b.RunOptionsLog), onlyOf(b, 1))
	}
}

func TestSetBreakCondition_Given_a_true_condition_Then_it_pauses(t *testing.T) {
	r, _, w := debugFixture(t)
	_ = r.SetBreakCondition("b", `vars.x == "1" && nodes.a.x == "1"`)

	r.Debug("staging", nil)
	w.Wait()

	if r.Paused() != "b" {
		t.Fatalf("paused %q: the condition reads both the variables and a step's output", r.Paused())
	}
}

func TestSetBreakCondition_Given_a_condition_on_the_first_step_Then_it_is_checked_before_anything_has_run(t *testing.T) {
	r, b, w := debugFixture(t)
	_ = r.SetBreakCondition("a", `1 == 2`)

	r.Debug("staging", nil)
	w.Wait()

	if r.Paused() != "" || len(b.RunOptionsLog) != 1 || len(onlyOf(b, 0)) != 3 {
		t.Fatalf("paused %q runs %d: a false condition on the first step lets the whole flow run", r.Paused(), len(b.RunOptionsLog))
	}
}

func TestSetBreakCondition_Given_a_step_Then_it_gets_a_breakpoint_and_clearing_the_condition_keeps_it(t *testing.T) {
	r, _, _ := debugFixture(t)

	if err := r.SetBreakCondition("b", `vars.x == "1"`); err != nil {
		t.Fatal(err)
	}
	with := r.BreakCondition("b")
	_ = r.SetBreakCondition("b", "")

	if with != `vars.x == "1"` || r.BreakCondition("b") != "" || !slices.Equal(r.Breaks(), []string{"b"}) {
		t.Fatalf("condition %q then %q, breaks %v", with, r.BreakCondition("b"), r.Breaks())
	}
}

func TestSetBreakCondition_Given_an_expression_that_cannot_be_read_Then_it_is_refused_and_nothing_changes(t *testing.T) {
	r, _, _ := debugFixture(t)

	err := r.SetBreakCondition("b", `vars.x ==`)

	if err == nil || len(r.Breaks()) != 0 || r.BreakCondition("b") != "" {
		t.Fatalf("err %v breaks %v", err, r.Breaks())
	}
}

func TestToggleBreak_Given_a_condition_When_the_breakpoint_is_removed_Then_the_condition_goes_too(t *testing.T) {
	r, _, _ := debugFixture(t)
	_ = r.SetBreakCondition("b", `vars.x == "1"`)

	_ = r.ToggleBreak("b")
	_ = r.ToggleBreak("b")

	if r.BreakCondition("b") != "" {
		t.Fatalf("a breakpoint put back came with the old condition %q", r.BreakCondition("b"))
	}
}

func TestStep_Given_a_false_condition_on_the_next_step_Then_stepping_still_pauses_before_it(t *testing.T) {
	r, _, w := debugFixture(t)
	_ = r.ToggleBreak("a")
	_ = r.SetBreakCondition("b", `vars.x == "nope"`)
	r.Debug("staging", nil)
	w.Wait()

	r.Step()
	w.Wait()

	if r.Paused() != "b" {
		t.Fatalf("paused %q: a step pauses before the next step whatever its condition says", r.Paused())
	}
}

// A condition that reads something not set yet is not false: it is a mistake or a step that has not run, and the
// person is told rather than left with a breakpoint that never fires.
func TestDebug_Given_a_condition_that_cannot_be_evaluated_Then_it_pauses_and_says_why(t *testing.T) {
	r, _, w := debugFixture(t)
	_ = r.SetBreakCondition("b", `vars.x > nodes.ghost.value`)

	r.Debug("staging", nil)
	w.Wait()

	if r.Paused() != "b" || r.PauseNote() == "" {
		t.Fatalf("paused %q note %q", r.Paused(), r.PauseNote())
	}
}
