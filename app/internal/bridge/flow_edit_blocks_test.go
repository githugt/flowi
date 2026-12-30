// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
)

func TestFlowService_AddStepInto_Given_a_parallel_with_a_lane_Then_the_step_lands_in_it_and_a_lane_that_does_not_exist_is_refused(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	id := flows.AddStep(v.Node, "parallel", 0, 0, 0, false)
	flows.AddLane(v.Node)

	// Act
	inside, err := flows.AddStepInto(v.Node, "log", id, 1)
	_, noLane := flows.AddStepInto(v.Node, "log", id, 9)
	_, noContainer := flows.AddStepInto(v.Node, "log", "ghost", 0)
	got := lastView(pub)

	// Assert
	var unit string
	for _, u := range got.Diagram.Units {
		if u.ID == inside {
			unit = u.Parent
		}
	}
	if err != nil || inside == "" || unit != id || got.Selected != inside {
		t.Fatalf("step %q (%v): parent %q, selected %q", inside, err, unit, got.Selected)
	}
	if noLane == nil || !strings.Contains(noLane.Error(), "no lane 9") || noContainer == nil {
		t.Errorf("lane that does not exist: %v, container that does not exist: %v", noLane, noContainer)
	}
}

func TestFlowService_AddPresetStep_Given_a_mode_Then_a_set_step_starts_with_its_values_after_the_selected_step(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "a")

	// Act
	id := flows.AddPresetStep(v.Node, "generate")
	got := lastView(pub)

	// Assert
	if id == "" || order(got) != "a,"+id+",b" || got.Selected != id || got.Form.Step == nil || got.Form.Step.Type != "set" || len(got.Form.Step.Values) == 0 {
		t.Fatalf("id %q, order %q, step %+v", id, order(got), got.Form.Step)
	}
}

func TestFlowService_SetFailRoute_Given_a_mode_and_a_target_Then_the_step_says_what_it_does_when_it_fails(t *testing.T) {
	// Arrange
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")

	// Act
	flows.SetFailRoute(v.Node, "goto", "verify")
	routed := lastView(pub).Form.Step
	flows.SetFailRoute(v.Node, "stop", "")
	stopped := lastView(pub).Form.Step

	// Assert
	if routed == nil || routed.FailMode != "goto" || routed.FailTarget != "verify" {
		t.Fatalf("routed %+v", routed)
	}
	if stopped == nil || stopped.FailMode == "goto" || stopped.FailTarget != "" {
		t.Errorf("stopped %+v", stopped)
	}
}

func TestFlowService_SetBranchPolicy_Given_a_policy_Then_the_flow_form_shows_it_and_undo_brings_the_old_one_back(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	before := v.Form.Flow.OnBranchError

	// Act
	flows.SetBranchPolicy(v.Node, "continue")
	set := lastView(pub)
	flows.Undo(v.Node)
	undone := lastView(pub)

	// Assert
	if set.Form.Flow.OnBranchError != "continue" || !set.Dirty || !set.CanUndo {
		t.Fatalf("after the change: policy %q, dirty %v, can undo %v", set.Form.Flow.OnBranchError, set.Dirty, set.CanUndo)
	}
	if undone.Form.Flow.OnBranchError != before {
		t.Errorf("undo left policy %q, was %q", undone.Form.Flow.OnBranchError, before)
	}
}
