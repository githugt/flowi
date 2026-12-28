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
	if slot, ok := attachSlot(d, unit, step, lift, p); ok {
		return slot
	}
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

// attachable says whether a step of this type can be drawn with a request.
func attachable(t model.NodeType) bool {
	switch t {
	case "request", "subflow", "parallel", "try", "condition", "batch", "run_till":
		return false
	}
	return true
}

// attachSlot is the slot of a single action dropped inside a request block: on
// the left half of the request itself it goes right before it and is drawn
// with it, on the right half right after. Between blocks, a drop is only a
// place in the list.
func attachSlot(d *vm.FlowDoc, unit, step string, lift bool, p model.Point) (canvas.Slot, bool) {
	n, ok := d.Node(step)
	if !ok || !attachable(n.Type) {
		return canvas.Slot{}, false
	}
	g := d.Diagram()
	if dragged, found := g.Unit(unit); found && !lift && len(dragged.Nodes) != 1 {
		return canvas.Slot{}, false // a whole block or strip is moved as it is, not attached
	}
	exclude := unit
	if lift {
		exclude = "" // a card lifted out of its own block can be put in another place of it
	}
	block, found := canvas.RequestAt(g, p, exclude)
	if !found {
		return canvas.Slot{}, false
	}
	rel := model.Point{X: p.X - block.X, Y: p.Y - block.Y}
	cell := canvas.CellAt(block, rel)
	list, at, located := d.Locate(block.Nodes[cell])
	if !located {
		return canvas.Slot{}, false
	}
	slot := attachmentAt(block, cell, rel, d)
	slot.List, slot.Index, slot.OK, slot.Attach = list, at+slot.Index, true, block.Nodes[block.Core]
	return slot, true
}

// attachmentAt says where in the cell of a request block a drop at rel (relative
// to the block) goes: the side of the request it is drawn on, whether it takes
// the place before the cell's node (Index 0) or after it (1), and the marker.
// The request's own cell has its top third for "above" it, its bottom third for
// "below" it, and its left and right halves for before and after it; the cell
// of an action takes its side from where that action is drawn.
func attachmentAt(block canvas.Unit, cell int, rel model.Point, d *vm.FlowDoc) canvas.Slot {
	c := canvas.CellsOf(block)[cell]
	at := func(x, y int64) (int64, int64) { return block.X + x, block.Y + y }
	vertical := func(after bool, side string) canvas.Slot {
		x := c.X
		if after {
			x += c.W
		}
		mx, my := at(x, c.Y)
		return canvas.Slot{X: mx, Y: my, H: c.H, Side: side, Index: boolIndex(after)}
	}
	horizontal := func(after bool, side string) canvas.Slot {
		y := c.Y
		if after {
			y += c.H
		}
		mx, my := at(c.X, y)
		return canvas.Slot{X: mx, Y: my, W: c.W, Horizontal: true, Side: side, Index: boolIndex(after)}
	}
	if cell == block.Core {
		switch third := c.H / 3; {
		case rel.Y < c.Y+third:
			return horizontal(false, "above")
		case rel.Y >= c.Y+c.H-third:
			return horizontal(true, "below")
		}
		return vertical(rel.X >= c.X+c.W/2, "")
	}
	n, _ := d.Node(block.Nodes[cell])
	if n.AttachAt == "above" || n.AttachAt == "below" {
		return horizontal(rel.Y >= c.Y+c.H/2, n.AttachAt)
	}
	return vertical(rel.X >= c.X+c.W/2, "")
}

func boolIndex(after bool) int {
	if after {
		return 1
	}
	return 0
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
	if slot.Attach != "" {
		return d.MoveAttached(step, slot.List, slot.Index, slot.Attach, slot.Side)
	}
	if u, ok := d.Diagram().Unit(unit); ok && !lift && len(u.Nodes) > 1 {
		return d.MoveRun(u.Nodes[0], len(u.Nodes), slot.List, slot.Index)
	}
	return d.Move(step, slot.List, slot.Index)
}
