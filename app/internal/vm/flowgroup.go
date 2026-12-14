// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// SetNote sets the line of text the canvas shows above step id ("" takes it away). A note is not a step: it has no
// arrows and a run never reads it. One undo step.
func (d *FlowDoc) SetNote(id, text string) error {
	if _, ok := d.Node(id); !ok {
		return fmt.Errorf("no step %s", id)
	}
	text = strings.TrimSpace(text)
	d.EditNode(id, func(n *model.Node) { n.Note = text })
	return nil
}

// Group gathers the steps ids, which must sit next to each other in one list, in a group called name (a free name
// "Group 2" and so on when it is empty). A group is a box on the canvas that can be folded; it changes nothing about
// how the flow runs. A step that was in another group leaves it. One undo step.
func (d *FlowDoc) Group(ids []string, name string) error {
	return d.command(func(f *model.Flow) error {
		list, lo, hi, err := wrapRun(f, ids)
		if err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		if name == "" {
			name = freeGroupName(f.Nodes)
		}
		for i := lo; i <= hi; i++ {
			n := &(*list)[i]
			n.Group, n.GroupColor, n.GroupNote = name, "", ""
		}
		return nil
	})
}

// Ungroup takes the group step id is in apart: its steps stay where they are, with no group. One undo step.
func (d *FlowDoc) Ungroup(id string) error {
	return d.EditGroup(id, func(name, colour, note *string) { *name, *colour, *note = "", "", "" })
}

// EditGroup changes the name, colour and note of the group step id is in. A name left empty takes the group apart.
// It is an error when the step is in no group.
func (d *FlowDoc) EditGroup(id string, change func(name, colour, note *string)) error {
	return d.command(func(f *model.Flow) error {
		path, i, ok := locate(f.Nodes, "$.nodes", id)
		if !ok {
			return fmt.Errorf("no step %s", id)
		}
		list, _ := listAt(f, path)
		if (*list)[i].Group == "" {
			return fmt.Errorf("step %s is not in a group", id)
		}
		lo, hi := groupRun(*list, i)
		name, colour, note := (*list)[i].Group, (*list)[i].GroupColor, (*list)[i].GroupNote
		change(&name, &colour, &note)
		if name == "" {
			colour, note = "", ""
		}
		for k := lo; k <= hi; k++ {
			n := &(*list)[k]
			n.Group, n.GroupColor, n.GroupNote = name, colour, note
		}
		return nil
	})
}

// SetGroupColour gives the frame of the group step id is in a colour from model.NodeColors, "" for the default.
func (d *FlowDoc) SetGroupColour(id, colour string) error {
	if colour != "" && !slices.Contains(model.NodeColors(), colour) {
		return fmt.Errorf("%q is not a colour a group can have (%v)", colour, model.NodeColors())
	}
	return d.EditGroup(id, func(_, c, _ *string) { *c = colour })
}

// SetGroupNote sets the line of text shown above the group step id is in ("" takes it away).
func (d *FlowDoc) SetGroupNote(id, text string) error {
	text = strings.TrimSpace(text)
	return d.EditGroup(id, func(_, _, note *string) { *note = text })
}

// RenameGroup renames the group step id is in; an empty name takes the group apart.
func (d *FlowDoc) RenameGroup(id, name string) error {
	name = strings.TrimSpace(name)
	return d.EditGroup(id, func(n, _, _ *string) { *n = name })
}

// groupRun is the first and last index of the steps next to list[i] that are in the same group.
func groupRun(list []model.Node, i int) (lo, hi int) {
	g := list[i].Group
	lo, hi = i, i
	for lo > 0 && list[lo-1].Group == g {
		lo--
	}
	for hi < len(list)-1 && list[hi+1].Group == g {
		hi++
	}
	return lo, hi
}

// freeGroupName is "Group 1", "Group 2" and so on: the first not used by a step anywhere in the flow.
func freeGroupName(nodes []model.Node) string {
	taken := map[string]bool{}
	var walk func([]model.Node)
	walk = func(list []model.Node) {
		for _, n := range list {
			if n.Group != "" {
				taken[n.Group] = true
			}
			for _, c := range n.Children() {
				walk(c)
			}
		}
	}
	walk(nodes)
	for i := 1; ; i++ {
		if name := "Group " + strconv.Itoa(i); !taken[name] {
			return name
		}
	}
}
