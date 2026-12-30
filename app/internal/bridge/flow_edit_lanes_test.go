// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
)

// laneLabels are the labels of the lanes of one container, in the order they are drawn.
func laneLabels(v bridge.FlowView, container string) []string {
	var out []string
	for _, l := range v.Diagram.Lanes {
		if l.Container == container {
			out = append(out, l.Label)
		}
	}
	return out
}

func TestFlowService_AddLane_Given_a_condition_Then_it_gets_an_else_if_lane_and_each_when_is_the_label(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	id := flows.AddStep(v.Node, "condition", 0, 0, 0, false)
	before := laneLabels(lastView(pub), id)

	// Act
	flows.AddLane(v.Node)
	flows.SetCaseWhen(v.Node, 0, "vars.x == 1")
	flows.SetCaseWhen(v.Node, 1, "vars.x == 2")
	got := laneLabels(lastView(pub), id)

	// Assert
	if len(got) <= len(before) || !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "vars.x == 1") }) || !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "vars.x == 2") }) {
		t.Fatalf("lanes before %v, after %v", before, got)
	}
}

func TestFlowService_MoveCase_Given_two_cases_Then_the_first_true_one_changes_and_an_edge_move_changes_nothing(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	id := flows.AddStep(v.Node, "condition", 0, 0, 0, false)
	flows.AddCaseTo(v.Node, id)
	flows.SetCaseWhen(v.Node, 0, "vars.x == 1")
	flows.SetCaseWhen(v.Node, 1, "vars.x == 2")
	before := laneLabels(lastView(pub), id)

	// Act
	flows.MoveCase(v.Node, 1, -1)
	moved := laneLabels(lastView(pub), id)
	flows.MoveCase(v.Node, 0, -1)
	stayed := laneLabels(lastView(pub), id)

	// Assert
	iOne := slices.IndexFunc(before, func(l string) bool { return strings.Contains(l, "== 1") })
	iTwo := slices.IndexFunc(before, func(l string) bool { return strings.Contains(l, "== 2") })
	mOne := slices.IndexFunc(moved, func(l string) bool { return strings.Contains(l, "== 1") })
	mTwo := slices.IndexFunc(moved, func(l string) bool { return strings.Contains(l, "== 2") })
	if iOne < 0 || iTwo < 0 || iOne > iTwo || mTwo > mOne {
		t.Fatalf("before %v, moved %v", before, moved)
	}
	if !slices.Equal(moved, stayed) {
		t.Errorf("moving the first case earlier changed the order: %v then %v", moved, stayed)
	}
}

func TestFlowService_RemoveLane_Given_an_empty_lane_Then_it_goes_and_given_a_lane_with_steps_Then_the_steps_stay(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	id := flows.AddStep(v.Node, "parallel", 0, 0, 0, false)
	flows.AddLane(v.Node)
	withBranches := laneLabels(lastView(pub), id)

	// Act
	flows.RemoveLane(v.Node, len(withBranches)-1)
	afterRemove := laneLabels(lastView(pub), id)
	flows.Drop(v.Node, "b", "b", true, lastView(pub).Diagram.Lanes[0].X+20, lastView(pub).Diagram.Lanes[0].Y+20, 24, 0, 0)
	flows.Select(v.Node, id)
	flows.RemoveLane(v.Node, 0)
	afterRefused := lastView(pub)

	// Assert
	if len(afterRemove) != len(withBranches)-1 {
		t.Fatalf("lanes %v, then %v", withBranches, afterRemove)
	}
	if len(laneLabels(afterRefused, id)) != len(afterRemove) || !strings.Contains(order(afterRefused), "b") {
		t.Errorf("a lane with a step in it was removed: %v, order %q", laneLabels(afterRefused, id), order(afterRefused))
	}
}

func TestFlowService_Rename_Given_a_name_in_use_or_an_empty_one_Then_it_is_refused_and_a_free_name_follows_the_step(t *testing.T) {
	// Before: the view that went out after a rename still named the old id as selected, so the step was deselected.
	// Arrange
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "b")

	// Act
	_, clash := flows.Rename(v.Node, "a")
	_, empty := flows.Rename(v.Node, "")
	got, err := flows.Rename(v.Node, "greet")
	view := lastView(pub)

	// Assert
	if clash == nil || !strings.Contains(clash.Error(), "already exists") || empty == nil {
		t.Fatalf("clash %v, empty %v", clash, empty)
	}
	if err != nil || got != "greet" || order(view) != "a,greet" || view.Selected != "greet" {
		t.Fatalf("renamed to %q (%v): order %q, selected %q", got, err, order(view), view.Selected)
	}
}

func TestFlowService_Collapse_Given_a_group_Then_its_steps_fold_into_one_block_and_open_again(t *testing.T) {
	// Arrange
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "a")
	flows.ToggleSelect(v.Node, "b")
	id, err := flows.Group(v.Node, "Setup")
	open := lastView(pub)

	// Act
	flows.Collapse(v.Node, id, true)
	folded := lastView(pub)
	flows.Collapse(v.Node, id, false)
	reopened := lastView(pub)

	// Assert
	if err != nil || id == "" {
		t.Fatalf("group %q: %v", id, err)
	}
	kind := func(v bridge.FlowView) string { return v.Diagram.Units[0].Kind }
	if kind(open) == "folded" || kind(folded) != "folded" || kind(reopened) == "folded" || len(open.Diagram.Units) != len(reopened.Diagram.Units) {
		t.Fatalf("open %+v folded %+v reopened %+v", open.Diagram.Units, folded.Diagram.Units, reopened.Diagram.Units)
	}
}
