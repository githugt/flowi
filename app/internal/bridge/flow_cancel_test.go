// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

func TestFlowService_Cancel_Given_a_run_in_progress_Then_the_runs_context_ends_and_its_results_are_kept_until_cleared(t *testing.T) {
	// Arrange
	app, b, node, hold, _ := startHeldRun(t)
	defer close(hold)
	ctx := runContext(t, b)

	// Act
	app.Flows().ClearResults(node) // refused while the run goes on
	stillRunning := len(app.Flows().Running())
	app.Flows().Cancel(node)

	// Assert
	if stillRunning != 1 {
		t.Fatalf("clearing the results of a running flow stopped it (%d running)", stillRunning)
	}
	if !contextEnded(ctx) {
		t.Fatal("Cancel did not cancel the run")
	}
}

func TestFlowService_ClearResults_Given_a_finished_run_Then_the_statuses_and_the_data_of_the_steps_go(t *testing.T) {
	// Arrange
	flows, v, pub := openRunnable(t, []engine.Event{
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Outputs: map[string]any{"x": "1"}},
	})
	flows.Run(v.Node, nil)
	ran := lastViewOr(pub, v).Run.Statuses["a"]

	// Act
	flows.ClearResults(v.Node)
	got := lastView(pub)
	data, err := flows.NodeData(v.Node, "a", "json")

	// Assert
	if ran != "passed" {
		t.Fatalf("the run left status %q", ran)
	}
	if got.Run.Statuses["a"] != "" || err != nil || data.Status != "" || len(data.Output) != 0 {
		t.Errorf("after clearing: statuses %v, data %+v, err %v", got.Run.Statuses, data, err)
	}
}

func TestFlowService_RunPart_Given_no_selection_or_an_unknown_scope_Then_it_is_refused_and_a_selected_step_runs_alone(t *testing.T) {
	// Arrange
	flows, v, pub := openRunnable(t, []engine.Event{
		engine.NodeFinished{Path: "b", Node: "b", Status: engine.StatusPassed},
	})

	// Act
	noStep := flows.RunPart(v.Node, "only", nil)
	flows.Select(v.Node, "b")
	badScope := flows.RunPart(v.Node, "sideways", nil)
	err := flows.RunPart(v.Node, "only", nil)
	ev := lastViewOr(pub, v).Run

	// Assert
	if noStep == nil || !strings.Contains(noStep.Error(), "select a step") {
		t.Errorf("no step selected: %v", noStep)
	}
	if badScope == nil || !strings.Contains(badScope.Error(), "unknown scope") {
		t.Errorf("bad scope: %v", badScope)
	}
	if err != nil || ev.Statuses["b"] != "passed" || ev.Statuses["a"] != "" {
		t.Errorf("running step b alone: err %v, statuses %v", err, ev.Statuses)
	}
}
