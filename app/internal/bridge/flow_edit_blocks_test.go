// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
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

func TestFlowService_AddAttached_Given_a_request_step_Then_the_new_step_is_drawn_with_it_and_runs_before_or_after_it(t *testing.T) {
	// Arrange
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "verify")

	// Act
	before, errBefore := flows.AddAttached(v.Node, "log", false)
	flows.Select(v.Node, "verify")
	below, errBelow := flows.AddAttachedAt(v.Node, "log", "below")
	got := lastView(pub)

	// Assert
	if errBefore != nil || errBelow != nil || before == "" || below == "" || before == below {
		t.Fatalf("before %q (%v), below %q (%v)", before, errBefore, below, errBelow)
	}
	ids := strings.Split(order(got), ",")
	at := func(id string) int { return slices.Index(ids, id) }
	if at(before) >= at("verify") || at("verify") >= at(below) {
		t.Errorf("run order %v: %s should come before verify and %s after it", ids, before, below)
	}
}

func TestFlowService_AddAttached_Given_a_step_that_is_not_a_request_or_subflow_Then_it_is_refused_and_nothing_is_added(t *testing.T) {
	// Arrange
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "wait")
	before := order(lastViewOr(pub, v))

	// Act
	_, err := flows.AddAttached(v.Node, "log", true)
	_, errAt := flows.AddAttachedAt(v.Node, "log", "above")

	// Assert
	if err == nil || !strings.Contains(err.Error(), "request or subflow") || errAt == nil {
		t.Fatalf("errors %v, %v", err, errAt)
	}
	if after := order(lastViewOr(pub, v)); after != before {
		t.Errorf("a refused add changed the flow: %q to %q", before, after)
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
