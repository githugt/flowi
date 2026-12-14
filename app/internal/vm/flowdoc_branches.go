// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"

	"github.com/githugt/flowi/lib/model"
)

// AddBranch adds an empty branch with a free id to parallel node id.
func (d *FlowDoc) AddBranch(id string) {
	d.EditNode(id, func(n *model.Node) {
		taken := map[string]bool{}
		allIDs(d.draft.Nodes, taken)
		n.Branches = append(n.Branches, model.Branch{ID: freeID("branch", taken)})
	})
}

// AddCase adds an empty case (to be given a condition) to node id: an "else
// if" after the cases it has. A condition that is still a plain if/else
// becomes a chain first, its check and its "then" steps being the first case,
// so what it does does not change.
func (d *FlowDoc) AddCase(id string) {
	d.EditNode(id, func(n *model.Node) {
		if len(n.Cases) == 0 {
			n.Cases = []model.Case{{When: ParamText(*n, "check"), Nodes: n.Then}}
			n.Then = nil
			n.Params = DropParam(n.Params, "check")
		}
		n.Cases = append(n.Cases, model.Case{})
	})
}

// MoveCase moves case i of condition id by delta places (-1 earlier, +1 later), with the steps in its lane. The
// first case that is true wins, so the order is part of what the condition does. Out of range is no change.
//
// Before: cases could be added and removed but not reordered, so putting a narrower test first meant rebuilding both.
func (d *FlowDoc) MoveCase(id string, i, delta int) {
	d.EditNode(id, func(n *model.Node) {
		j := i + delta
		if i < 0 || i >= len(n.Cases) || j < 0 || j >= len(n.Cases) {
			return
		}
		n.Cases[i], n.Cases[j] = n.Cases[j], n.Cases[i]
	})
}

// RemoveCase removes case i of condition id, if its lane is empty: removing a
// case with steps in it would delete the steps, so those are moved out first.
func (d *FlowDoc) RemoveCase(id string, i int) {
	d.EditNode(id, func(n *model.Node) {
		if i >= 0 && i < len(n.Cases) && len(n.Cases[i].Nodes) == 0 {
			n.Cases = slices.Delete(n.Cases, i, i+1)
		}
	})
}

// RemoveBranch removes branch i of parallel id, if its lane is empty.
func (d *FlowDoc) RemoveBranch(id string, i int) {
	d.EditNode(id, func(n *model.Node) {
		if i >= 0 && i < len(n.Branches) && len(n.Branches[i].Nodes) == 0 {
			n.Branches = slices.Delete(n.Branches, i, i+1)
		}
	})
}
