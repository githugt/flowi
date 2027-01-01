// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/canvas"
	"github.com/githugt/flowi/app/internal/vm"
)

// Preview is the slot a drag would drop into at canvas point (x, y), for the
// marker drawn while dragging. step is the dragged step ("" for a new one
// from the palette), unit the dragged unit ("" for none), lift says the
// step is lifted out of its strip; snap is how close (canvas units) a drop
// must be to a connector.
func (s *FlowService) Preview(node, unit, step string, lift bool, x, y int64, snap float64) canvas.Slot {
	var slot canvas.Slot
	_ = s.edit(node, func(o *openFlow) error {
		slot = dropSlot(o.doc, unit, step, lift, model.Point{X: x, Y: y}, snap)
		return nil
	})
	return slot
}

func dropSlot(d *vm.FlowDoc, unit, step string, lift bool, p model.Point, snap float64) canvas.Slot {
	g := d.Diagram()
	if unit != "" && !lift {
		if hangsFromAnOutcome(d, g, unit) {
			return canvas.Slot{} // its place is below its source, not in the list: a drop leaves it where it is put
		}
		return canvas.UnitTarget(g, p, unit, firstNodeOf(g, unit, step), snap, d.Locate)
	}
	return canvas.CardTarget(g, p, step, snap, d.Locate)
}

// hangsFromAnOutcome says whether the unit's first step only runs on an outcome of another step (arrows after a
// failure or a named outcome, none on success). The layout draws it below its source, so where it is dropped says
// nothing about where it goes in the list.
func hangsFromAnOutcome(d *vm.FlowDoc, g canvas.Diagram, unit string) bool {
	u, ok := g.Unit(unit)
	if !ok || len(u.Nodes) == 0 {
		return false
	}
	n, found := d.Node(u.Nodes[0])
	return found && len(n.Needs) == 0 && len(n.AfterFailureOf)+len(n.AfterOutcome) > 0
}

// firstNodeOf is the node a whole dragged unit is placed by: its first one (a
// request block moves from its first action, not from the cell that was pressed).
func firstNodeOf(g canvas.Diagram, unit, step string) string {
	if u, ok := g.Unit(unit); ok && len(u.Nodes) > 0 {
		return u.Nodes[0]
	}
	return step
}

// Drop ends a drag of a unit or a lifted step at (x, y): it moves the step
// (or, for a request block, all its steps) into the slot, or, for a whole unit
// dropped in empty space, leaves the unit where it was put (at, its top-left
// corner).
func (s *FlowService) Drop(node, unit, step string, lift bool, x, y int64, snap float64, atX, atY int64) {
	_ = s.edit(node, func(o *openFlow) error {
		d := o.doc
		slot := dropSlot(d, unit, step, lift, model.Point{X: x, Y: y}, snap)
		if slot.OK && moveTo(d, unit, step, lift, slot) == nil {
			if u, found := d.Diagram().UnitOf(step); found {
				d.Relayout([]string{u.ID})
			}
			return nil
		}
		if unit != "" && !lift {
			d.SetPosition(unit, model.Point{X: atX, Y: atY})
		}
		return nil
	})
}

func moveTo(d *vm.FlowDoc, unit, step string, lift bool, slot canvas.Slot) error {
	if u, ok := d.Diagram().Unit(unit); ok && !lift && len(u.Nodes) > 1 {
		return d.MoveRun(u.Nodes[0], len(u.Nodes), slot.List, slot.Index)
	}
	return d.Move(step, slot.List, slot.Index)
}
