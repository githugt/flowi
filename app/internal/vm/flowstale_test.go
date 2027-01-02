// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Before: a step kept its green "passed" after it was edited, until the next run.
func TestFlowRun_Given_a_step_that_ran_When_it_is_edited_Then_only_an_edit_that_could_change_its_result_counts(t *testing.T) {
	r, _, w, _ := runFixture(t, []engine.Event{
		engine.NodeStarted{Path: "a", Node: "a"},
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed},
	})
	r.Run("staging", nil)
	w.Wait()

	r.Doc().EditNode("a", func(n *model.Node) { n.Name, n.Color, n.Note = "Renamed", "#000000", "a note" })
	afterLooks := r.Changed("a")
	r.Doc().EditNode("a", func(n *model.Node) { n.When = "vars.x == 1" })
	afterWhen := r.Changed("a")
	r.Run("staging", nil)
	w.Wait()

	if afterLooks || !afterWhen || r.Changed("a") {
		t.Errorf("changed after a rename %v, after a condition %v, after running again %v", afterLooks, afterWhen, r.Changed("a"))
	}
}
