// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/vault"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: n/a. A value the last run masked cannot be handed over, so the step that reads it from the server runs again.
func TestPlanRerun_Given_a_value_that_was_masked_Then_the_step_that_reads_it_from_the_server_runs_again(t *testing.T) {
	// Arrange: login keeps a token (masked) and an account; the order needs both and failed; the last step was not reached
	steps := []vm.RunnerStep{
		{ID: "login", Node: "login", On: true, Sets: []string{"token", "account"}},
		{ID: "ping", Node: "ping", On: true},
		{ID: "order", Node: "order", On: true, Reads: []string{"token", "account"}},
		{ID: "after", Node: "after", On: true},
		{ID: "off", Node: "off"},
	}
	last := vm.RunnerResult{Steps: map[string]*vm.RunnerStepResult{
		"login": {State: vm.ResultPassed, Extracted: map[string]any{"token": vault.Mask, "account": "a-1"}},
		"ping":  {State: vm.ResultPassed, Outputs: map[string]any{"status": 200}},
		"order": {State: vm.ResultFailed},
		"after": {State: vm.ResultSkipped},
	}}

	got := vm.PlanRerun(steps, last)

	if !slices.Equal(got.Only, []string{"login", "order", "after"}) || !slices.Equal(got.Again, []string{"login"}) {
		t.Fatalf("only %v again %v", got.Only, got.Again)
	}
	if got.Kept["account"] != "a-1" || got.Kept["token"] != nil || got.Prior["ping"]["status"] != 200 || got.Prior["login"] != nil {
		t.Errorf("kept %v prior %v", got.Kept, got.Prior)
	}
}

func TestMergeRerun_Given_a_rerun_that_passed_while_another_step_stays_failed_Then_the_list_has_not_passed(t *testing.T) {
	base := vm.RunnerResult{Status: "failed", Order: []vm.CallAt{{Node: "a"}, {Node: "b"}}, Steps: map[string]*vm.RunnerStepResult{
		"a": {State: vm.ResultFailed}, "b": {State: vm.ResultFailed}}}
	part := vm.RunnerResult{Status: "passed", Order: []vm.CallAt{{Node: "a"}}, Steps: map[string]*vm.RunnerStepResult{"a": {State: vm.ResultPassed}}}

	got := vm.MergeRerun(base, part, []string{"a"})

	if got.Status != "failed" || got.Steps["a"].State != vm.ResultPassed || got.Steps["b"].State != vm.ResultFailed {
		t.Fatalf("status %s steps %+v", got.Status, got.Steps)
	}
	if !slices.Equal(got.Order, []vm.CallAt{{Node: "b"}, {Node: "a"}}) || base.Steps["a"].State != vm.ResultFailed {
		t.Errorf("order %v, base %v", got.Order, base.Steps["a"].State)
	}
}
