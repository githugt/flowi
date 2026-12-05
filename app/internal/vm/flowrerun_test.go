// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/vault"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// again makes the next run end passed with the variable x as the first run left it.
func again(b *vmtest.Backend) {
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed, Report: report.Run{Vars: map[string]any{"x": "1"}}}}
}

// The fixture's step "a" sets vars.x and its step "b" logs vars.x, so a run from "b" reads x from the last run.
func TestFlowRun_PartInputs_Given_a_variable_set_before_the_part_Then_it_is_offered_with_the_value_the_last_run_ended_with(t *testing.T) {
	// Before: a run from a step could not be given another value; the only way to try one was to edit the flow.
	r, _, w := skipFixture(t, nil)
	r.Run("staging", nil)
	w.Wait()

	got := r.PartInputs("b", vm.ScopeFrom)

	if len(got) != 1 || got[0].Name != "x" || got[0].Value != "1" || !slices.Equal(got[0].Readers, []string{"b"}) {
		t.Fatalf("inputs %+v", got)
	}
}

func TestFlowRun_PartInputs_Given_the_part_sets_the_variable_itself_Then_it_is_not_offered(t *testing.T) {
	// A change to x would be overwritten by step "a" before anything read it.
	r, _, w := skipFixture(t, nil)
	r.Run("staging", nil)
	w.Wait()

	got := r.PartInputs("a", vm.ScopeFrom)

	if len(got) != 0 {
		t.Fatalf("inputs %+v", got)
	}
}

func TestFlowRun_PartInputs_Given_no_run_or_an_unknown_step_Then_there_is_nothing_to_offer(t *testing.T) {
	r, _, _ := skipFixture(t, nil)

	none := r.PartInputs("b", vm.ScopeFrom)
	unknown := r.PartInputs("zzz", vm.ScopeFrom)

	if none == nil || len(none) != 0 || unknown == nil || len(unknown) != 0 {
		t.Fatalf("no run %v, unknown step %v", none, unknown)
	}
}

func TestFlowRun_RunPartEdited_should_start_the_part_with_the_changed_variable_and_keep_it_a_part_run(t *testing.T) {
	// Before: Run from here read the last run's variables as they were; the debugger could change one only while paused.
	r, b, w := skipFixture(t, nil)
	r.Run("staging", nil)
	w.Wait()
	again(b)

	ok := r.RunPartEdited("staging", nil, "b", vm.ScopeFrom, map[string]string{"x": "7"})
	w.Wait()

	got := b.LastRunOptions
	if !ok || got.PriorVars["x"] != float64(7) || got.Purpose != engine.PurposeStep || !slices.Contains(got.Only, "b") || slices.Contains(got.Only, "a") {
		t.Fatalf("ok %v options %+v", ok, got)
	}
}

func TestFlowRun_RunPartEdited_Given_text_that_is_not_JSON_Then_the_variable_is_that_text_and_the_edit_is_not_kept(t *testing.T) {
	r, b, w := skipFixture(t, nil)
	r.Run("staging", nil)
	w.Wait()
	again(b)

	r.RunPartEdited("staging", nil, "b", vm.ScopeFrom, map[string]string{"x": "MUG-01"})
	w.Wait()
	edited := b.LastRunOptions.PriorVars["x"]
	again(b)
	r.RunPart("staging", nil, "b", vm.ScopeFrom)
	w.Wait()

	if edited != "MUG-01" || b.LastRunOptions.PriorVars["x"] != "1" {
		t.Fatalf("edited run read %v, the next plain run read %v: an edit must last for one run only", edited, b.LastRunOptions.PriorVars["x"])
	}
}

func TestFlowRun_RunPartEdited_Given_unknown_step_Then_runs_nothing(t *testing.T) {
	r, b, _ := skipFixture(t, nil)

	ok := r.RunPartEdited("staging", nil, "zzz", vm.ScopeFrom, map[string]string{"x": "7"})

	if ok || b.Called("RunFlow") {
		t.Fatalf("ok %v calls %v", ok, b.CallLog())
	}
}

func TestFlowRun_RunPartEditedFrom_should_read_the_variables_and_results_of_the_saved_run_not_this_windows(t *testing.T) {
	// Before: edit and re-run was only for the run this window had just made; a failure from yesterday, a schedule or
	// the command line could not be tried again from its step with another value.
	// Arrange
	r, b, w := skipFixture(t, nil) // this window never ran: it has no results of its own
	b.RunDetails = map[string]flowi.RunDetail{"old": {ID: "old", Vars: map[string]any{"x": "from-old"}, Outputs: map[string]map[string]any{"a": {"n": 5}}}}

	// Act
	ok, err := r.RunPartEditedFrom("old", "staging", nil, "b", vm.ScopeFrom, nil)
	w.Wait()

	// Assert
	got := b.LastRunOptions
	if err != nil || !ok || got.PriorVars["x"] != "from-old" || got.Prior["a"]["n"] != 5 || got.Purpose != engine.PurposeStep {
		t.Fatalf("ok %v err %v options %+v", ok, err, got)
	}
}

func TestFlowRun_RunPartEditedFrom_Given_a_masked_variable_Then_the_mask_is_not_passed_on_and_an_edit_replaces_it(t *testing.T) {
	// Before: a secret masked out of a saved run ("••••••") was handed to the re-run as the variable's value, so the
	// request went out with a made-up credential and failed in a way that looked like the server's fault.
	// Arrange
	r, b, w := skipFixture(t, nil)
	b.RunDetails = map[string]flowi.RunDetail{"old": {ID: "old",
		Vars:    map[string]any{"x": "Bearer " + vault.Mask, "keep": "ok"},
		Outputs: map[string]map[string]any{"a": {"token": vault.Mask, "n": 1}}}}

	// Act
	plain, _ := r.RunPartEditedFrom("old", "staging", nil, "b", vm.ScopeFrom, nil)
	w.Wait()
	first := b.LastRunOptions
	typed, _ := r.RunPartEditedFrom("old", "staging", nil, "b", vm.ScopeFrom, map[string]string{"x": "fresh"})
	w.Wait()

	// Assert
	if !plain || !typed {
		t.Fatalf("ran %v %v", plain, typed)
	}
	if _, has := first.PriorVars["x"]; has || first.PriorVars["keep"] != "ok" {
		t.Errorf("vars %v: the masked one must not be passed on", first.PriorVars)
	}
	if _, has := first.Prior["a"]["token"]; has || first.Prior["a"]["n"] != 1 {
		t.Errorf("outputs %v", first.Prior["a"])
	}
	if b.LastRunOptions.PriorVars["x"] != "fresh" {
		t.Errorf("an edit must give the variable its value back: %v", b.LastRunOptions.PriorVars)
	}
}

func TestFlowRun_SavedPartInputs_Given_a_masked_variable_Then_it_is_offered_as_masked_without_its_value(t *testing.T) {
	// Arrange
	r, b, _ := skipFixture(t, nil)
	b.RunDetails = map[string]flowi.RunDetail{"old": {ID: "old", Vars: map[string]any{"x": vault.Mask}}}

	// Act
	got, err := r.SavedPartInputs("old", "b", vm.ScopeFrom)

	// Assert
	if err != nil || len(got) != 1 || !got[0].Masked || got[0].Value != "" {
		t.Fatalf("inputs %+v err %v", got, err)
	}
}

func TestFlowRun_RunPartEditedFrom_Given_a_run_that_is_not_there_Then_nothing_runs(t *testing.T) {
	// Arrange
	r, b, _ := skipFixture(t, nil)

	// Act
	ok, err := r.RunPartEditedFrom("gone", "staging", nil, "b", vm.ScopeFrom, nil)

	// Assert
	if ok || err == nil || b.Called("RunFlow") {
		t.Fatalf("ok %v err %v calls %v", ok, err, b.CallLog())
	}
}
