// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"slices"

	"github.com/githugt/flowi/lib/model"
)

// Before: a check edited to "status == 999" kept its green "passed" until the next run.

// Changed reports whether the step was edited since the run whose result it shows, in a way that could change that
// result. Its name, colour, note and group are not such an edit. A step with no run here is not changed.
func (r *FlowRun) Changed(id string) bool {
	was, ran := r.ran[id]
	if !ran {
		return false
	}
	n, ok := r.doc.Node(id)
	return ok && runPrint(n) != was
}

// keepPrints remembers the steps as they are about to run: all of them, or those named in only.
func (r *FlowRun) keepPrints(only []string) {
	if only == nil || r.ran == nil {
		r.ran = map[string]string{}
	}
	draft := r.doc.Draft()
	var ids []string
	for _, id := range only {
		ids = append(ids, nodeIDsWithin(draft.Nodes, id)...)
	}
	for n := range model.Walk(draft.Nodes) {
		if only == nil || slices.Contains(ids, n.ID) {
			r.ran[n.ID] = runPrint(n)
		}
	}
}

// runPrint is what of a step decides how it runs, as text.
func runPrint(n model.Node) string {
	data, err := json.Marshal(withoutLooks(n))
	if err != nil {
		return ""
	}
	return string(data)
}

// withoutLooks is n, and the steps inside it, without what only changes how it is drawn.
func withoutLooks(n model.Node) model.Node {
	n.Name, n.Description, n.Color, n.ArrowStyle, n.Note, n.Group, n.GroupColor, n.GroupNote = "", "", "", "", "", "", "", ""
	each := func(list []model.Node) []model.Node {
		out := slices.Clone(list)
		for i := range out {
			out[i] = withoutLooks(out[i])
		}
		return out
	}
	n.Body, n.Then, n.Else = each(n.Body), each(n.Then), each(n.Else)
	n.Branches = slices.Clone(n.Branches)
	for i := range n.Branches {
		n.Branches[i].Nodes = each(n.Branches[i].Nodes)
	}
	n.Cases = slices.Clone(n.Cases)
	for i := range n.Cases {
		n.Cases[i].Nodes = each(n.Cases[i].Nodes)
	}
	return n
}
