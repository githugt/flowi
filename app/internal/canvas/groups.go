// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"github.com/githugt/flowi/lib/model"
)

// Room a group's frame leaves around its steps, and at the top for its name.
const (
	groupPad  = 16
	groupHead = 34
)

// GroupBox is the frame of a group: the steps of one list, next to each other, that carry the same Group name. It
// is drawn behind them. A group is for the people reading the flow; nothing about the run depends on it.
type GroupBox struct {
	ID     string   `json:"id"` // the id of its first step: the group is picked, folded and edited through it
	Name   string   `json:"name"`
	Colour string   `json:"colour,omitempty"`
	Note   string   `json:"note,omitempty"`
	Steps  []string `json:"steps"` // every step of the group, in order
	Units  []string `json:"units"` // the units that hold them, in order
	Parent string   `json:"parent,omitempty"`
	// Folded says the group is drawn as one block (its frame is that block); Foldable says it can be: not a group
	// whose steps are stacked in a loop\'s box, which keeps them open.
	Folded   bool  `json:"folded,omitempty"`
	Foldable bool  `json:"foldable,omitempty"`
	X        int64 `json:"x"`
	Y        int64 `json:"y"`
	W        int64 `json:"w"`
	H        int64 `json:"h"`
}

// groupBoxes finds the groups of a flow and the frame that fits each one's units. A step that sits inside a
// container belongs to the groups of its own list. Groups come outermost first, so a frame is drawn over the
// frames that hold it.
func groupBoxes(nodes []model.Node, d Diagram) []GroupBox {
	var out []GroupBox
	var walk func(list []model.Node)
	walk = func(list []model.Node) {
		for i := 0; i < len(list); {
			if list[i].Group == "" {
				i++
				continue
			}
			j := i
			for j+1 < len(list) && list[j+1].Group == list[i].Group {
				j++
			}
			if g, ok := boxOf(list[i:j+1], d); ok {
				out = append(out, g)
			}
			i = j + 1
		}
		for _, n := range list {
			for _, c := range n.Children() {
				walk(c)
			}
		}
	}
	walk(nodes)
	return out
}

// boxOf frames the units that hold the steps of one run of a list.
func boxOf(run []model.Node, d Diagram) (GroupBox, bool) {
	first := run[0]
	g := GroupBox{ID: first.ID, Name: first.Group, Colour: first.GroupColor, Note: first.GroupNote}
	seen := map[string]bool{}
	var x0, y0, x1, y1 int64
	for _, n := range run {
		g.Steps = append(g.Steps, n.ID)
		u, ok := d.UnitOf(n.ID)
		if !ok || seen[u.ID] {
			continue
		}
		seen[u.ID] = true
		g.Units = append(g.Units, u.ID)
		if g.Parent == "" {
			g.Parent = u.Parent
		}
		if len(g.Units) == 1 {
			x0, y0, x1, y1 = u.X, u.Y, u.X+u.W, u.Y+u.H
			continue
		}
		x0, y0, x1, y1 = min(x0, u.X), min(y0, u.Y), max(x1, u.X+u.W), max(y1, u.Y+u.H)
	}
	if len(g.Units) == 0 {
		return GroupBox{}, false
	}
	if first, ok := d.Unit(g.Units[0]); ok && len(g.Units) == 1 && first.Kind == KindFolded {
		g.Folded, g.Foldable = true, true
		g.X, g.Y, g.W, g.H = first.X, first.Y, first.W, first.H
		return g, true
	}
	parent, _ := d.Unit(g.Parent)
	g.Foldable = !parent.Down
	g.X, g.Y, g.W, g.H = x0-groupPad, y0-groupHead, x1-x0+2*groupPad, y1-y0+groupHead+groupPad
	return g, true
}

// foldGroups replaces the units of every folded group of a list (the group's first step is in collapsed) by one
// block, so the flow closes up around it. Only lists drawn one unit per step are folded.
func (l *layouter) foldGroups(nodes []model.Node, spans []groupSpan) []groupSpan {
	if len(l.collapsed) == 0 {
		return spans
	}
	var out []groupSpan
	for i := 0; i < len(spans); i++ {
		s := spans[i]
		n := nodes[s.start]
		if n.Group == "" || !l.collapsed[n.ID] || (s.start > 0 && nodes[s.start-1].Group == n.Group) {
			out = append(out, s)
			continue
		}
		end := s.end
		for i+1 < len(spans) && nodes[spans[i+1].start].Group == n.Group {
			i++
			end = spans[i].end
		}
		out = append(out, groupSpan{start: s.start, end: end, kind: KindFolded})
	}
	return out
}
