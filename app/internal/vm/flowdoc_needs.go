// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// ForwardNeeds lists the needs of the flow that name a node later in the same
// list, as "c needs b". Such a flow has a dependency cycle: the validator
// reports it and a run fails.
func ForwardNeeds(list []model.Node) []string {
	var out []string
	later := map[string]bool{}
	for _, n := range list {
		later[n.ID] = true
	}
	for i := range list {
		delete(later, list[i].ID)
		for _, id := range list[i].Needs {
			if later[id] {
				out = append(out, list[i].ID+" needs "+id)
			}
		}
		for _, id := range list[i].AfterFailureOf {
			if later[id] {
				out = append(out, list[i].ID+" runs after the failure of "+id)
			}
		}
		for _, entry := range list[i].AfterOutcome {
			if step, _, _ := strings.Cut(entry, ":"); later[step] {
				out = append(out, list[i].ID+" runs after "+entry)
			}
		}
		for _, child := range list[i].Children() {
			out = append(out, ForwardNeeds(child)...)
		}
	}
	return out
}

// ForwardNeeds are the draft's needs that name a later node.
func (d *FlowDoc) ForwardNeeds() []string { return ForwardNeeds(d.draft.Nodes) }

// RepairNeeds drops the needs that name a later node, so each such node follows
// the one before it again (one undoable edit).
func (d *FlowDoc) RepairNeeds() {
	_ = d.command(func(f *model.Flow) error { // the change cannot fail
		dropForwardNeeds(f.Nodes)
		return nil
	})
}

// dropForwardNeeds removes the needs that name a node later in the same list.
// A move can leave one (c needing b, then b moved behind c): nothing could be
// waited for there, and the canvas drew the chain broken at that node.
func dropForwardNeeds(list []model.Node) {
	later := map[string]bool{}
	for _, n := range list {
		later[n.ID] = true
	}
	for i := range list {
		delete(later, list[i].ID) // what is left in later is what comes after node i
		var kept []string
		for _, id := range list[i].Needs {
			if !later[id] {
				kept = append(kept, id)
			}
		}
		list[i].Needs = kept
		list[i].AfterFailureOf = slices.DeleteFunc(list[i].AfterFailureOf, func(id string) bool { return later[id] })
		if len(list[i].AfterFailureOf) == 0 {
			list[i].AfterFailureOf = nil
		}
		list[i].AfterOutcome = slices.DeleteFunc(list[i].AfterOutcome, func(entry string) bool { step, _, _ := strings.Cut(entry, ":"); return later[step] })
		if len(list[i].AfterOutcome) == 0 {
			list[i].AfterOutcome = nil
		}
		for _, child := range list[i].Children() {
			dropForwardNeeds(child)
		}
	}
}

// SetNeeds replaces node id's needs. A needs that only names the node right
// before id is dropped: a node follows its predecessor without being told to.
func (d *FlowDoc) SetNeeds(id string, needs []string) {
	needs = slices.Clone(needs)
	if n, ok := d.Node(id); ok && len(needs) == 1 && needs[0] == d.Previous(id) && len(n.AfterFailureOf)+len(n.AfterOutcome) == 0 {
		needs = nil // with no other arrow, success from the step before is what a step does without being told
	}
	d.EditNode(id, func(n *model.Node) { n.Needs = needs })
}

// AddNeed makes node id wait for node need as well. Naming the node right
// before id, or a node id already waits for, changes nothing and reports false.
func (d *FlowDoc) AddNeed(id, need string) bool {
	n, ok := d.Node(id)
	if ok && n.Unlinked && need != id && slices.Contains(d.EarlierIDs(id), need) {
		// No arrow into it: the step before it is not a redundant wait, it is the arrow that was taken away.
		return d.ConnectOutcome(need, id, model.OutcomeSuccess) == nil
	}
	if !ok || need == id || slices.Contains(n.Needs, need) || (len(n.Needs)+len(n.AfterFailureOf)+len(n.AfterOutcome) == 0 && need == d.Previous(id)) {
		return false
	}
	base := slices.Clone(n.Needs)
	if len(n.Needs)+len(n.AfterFailureOf)+len(n.AfterOutcome) == 0 && !n.Unlinked && d.Previous(id) != "" {
		base = []string{d.Previous(id)} // the arrow from the step before it was implied: written down, so it is kept
	}
	d.SetNeeds(id, append(base, need))
	return true
}

// RemoveNeed stops node id waiting for node need.
func (d *FlowDoc) RemoveNeed(id, need string) {
	n, ok := d.Node(id)
	if !ok {
		return
	}
	d.SetNeeds(id, slices.DeleteFunc(slices.Clone(n.Needs), func(x string) bool { return x == need }))
}
