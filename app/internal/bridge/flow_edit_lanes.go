// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Rename gives the selected step a new id and returns the id it has after.
func (s *FlowService) Rename(node, to string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		id = o.selected
		if err := o.doc.Rename(o.selected, to); err != nil {
			return err
		}
		o.selected, id = to, to
		// Before: the view went out while the old id was still the selected one, and it no longer existed, so the
		// step was deselected and the inspector emptied the moment its id was changed.
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// AddCaseTo adds an "else if" to condition step id (the "+ else if" on the canvas).
func (s *FlowService) AddCaseTo(node, id string) {
	_ = s.edit(node, func(o *openFlow) error {
		if n, ok := o.doc.Node(id); ok && n.Type == "condition" {
			o.doc.AddCase(id)
		}
		return nil
	})
}

// AddLane adds a case to the selected condition or a branch to the selected parallel.
func (s *FlowService) AddLane(node string) {
	_ = s.edit(node, func(o *openFlow) error {
		n, _ := o.doc.Node(o.selected)
		if n.Type == "condition" {
			o.doc.AddCase(o.selected)
		} else {
			o.doc.AddBranch(o.selected)
		}
		return nil
	})
}

// RemoveLane removes an empty case or branch of the selected step.
func (s *FlowService) RemoveLane(node string, i int) {
	_ = s.edit(node, func(o *openFlow) error {
		n, _ := o.doc.Node(o.selected)
		if n.Type == "condition" {
			o.doc.RemoveCase(o.selected, i)
		} else {
			o.doc.RemoveBranch(o.selected, i)
		}
		return nil
	})
}

// MoveCase moves case i of the selected condition one place earlier (delta -1) or later (+1).
func (s *FlowService) MoveCase(node string, i, delta int) {
	_ = s.edit(node, func(o *openFlow) error {
		if n, ok := o.doc.Node(o.selected); ok && n.Type == "condition" {
			o.doc.MoveCase(o.selected, i, delta)
		}
		return nil
	})
}

// SetCaseWhen sets the condition of case i of the selected condition.
func (s *FlowService) SetCaseWhen(node string, i int, when string) {
	_ = s.edit(node, func(o *openFlow) error {
		id := o.selected
		o.doc.EditNodeMerged(fmt.Sprintf("%s/case%d", id, i), id, func(n *model.Node) {
			if i < len(n.Cases) {
				n.Cases[i].When = when
			}
		})
		return nil
	})
}

// Collapse folds a strip of actions into one pill, or opens it again.
func (s *FlowService) Collapse(node, unit string, collapsed bool) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.SetCollapsed(unit, collapsed); return nil })
}

// Relayout puts the selected steps (all when none are selected) back where the
// layout would place them, dropping manual positions.
func (s *FlowService) Relayout(node string) {
	_ = s.edit(node, func(o *openFlow) error {
		var units []string
		for _, id := range o.selection() {
			if u, ok := o.doc.Diagram().UnitOf(id); ok {
				units = append(units, u.ID)
			}
		}
		o.doc.Relayout(units) // nil: everything
		return nil
	})
}

// Mermaid is the flow, unsaved edits included, as a Mermaid flowchart.
func (s *FlowService) Mermaid(node string) string {
	text := ""
	_ = s.edit(node, func(o *openFlow) error { text = o.doc.Mermaid(); return nil })
	return text
}

// SaveAsBlueprint saves the saved flow as a blueprint of its collection.
func (s *FlowService) SaveAsBlueprint(node, path, name string) {
	_ = s.edit(node, func(o *openFlow) error {
		s.app.workspace.SaveFlowAsBlueprint(o.doc.Target(), path, name,
			func() { s.app.emit("notice", Notice{Level: "info", Text: "Saved as a blueprint."}) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
		return nil
	})
}
