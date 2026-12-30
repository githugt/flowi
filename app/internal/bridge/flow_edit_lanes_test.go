// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
)

func TestFlowService_AddLane_Given_a_selected_condition_and_a_parallel_Then_a_case_and_a_branch_are_added_and_can_be_removed(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	cond := flows.AddStep(v.Node, "condition", 0, 0, 0, false)
	lanesWith := func() int { return len(lastView(pub).Diagram.Lanes) }
	flows.Select(v.Node, cond)
	start := lanesWith()

	// Act
	flows.AddLane(v.Node)
	grown := lanesWith()
	flows.RemoveLane(v.Node, 1)
	shrunk := lanesWith()

	// Assert
	if cond == "" || start == 0 || grown != start+1 || shrunk != start {
		t.Fatalf("condition %q lanes: start %d, after add %d, after remove %d", cond, start, grown, shrunk)
	}
	if !lastView(pub).Dirty {
		t.Fatal("editing the lanes left the flow clean")
	}
}

func TestFlowService_SetCaseWhen_Given_a_condition_with_an_extra_case_Then_the_lane_is_labelled_with_the_new_test(t *testing.T) {
	flows, v, pub := openSignup(t)
	cond := flows.AddStep(v.Node, "condition", 0, 0, 0, false)
	flows.Select(v.Node, cond)
	flows.AddLane(v.Node)

	flows.SetCaseWhen(v.Node, 1, "vars.x == 2")

	var labels []string
	for _, l := range lastView(pub).Diagram.Lanes {
		labels = append(labels, l.Label)
	}
	if !strings.Contains(strings.Join(labels, "|"), "vars.x == 2") {
		t.Fatalf("lane labels %q", labels)
	}
}

func TestFlowService_AddCaseTo_Given_a_step_that_is_not_a_condition_Then_nothing_changes(t *testing.T) {
	flows, v, pub := openSignup(t)
	events := len(pub.names)

	flows.AddCaseTo(v.Node, "a") // a set step

	if len(pub.names) != events {
		t.Fatalf("a case was added to a step that has none: events %v", pub.names[events:])
	}
}
