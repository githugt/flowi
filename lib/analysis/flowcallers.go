// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"cmp"
	"slices"

	"github.com/githugt/flowi/lib/model"
)

// FlowTarget names one flow of one loaded collection.
type FlowTarget struct {
	Collection model.ID
	Flow       model.ID
}

// FlowCallers lists, for each of the flows ts, what runs it: the subflow steps of every flow and inline hook step
// across cs, and the hook steps that name it as their flow. A flow nothing runs has no entry. Like Callers it reads no
// examples. A hook step has no Node; its Hook says which it is.
//
// Before: only requests could be asked about, so deleting a flow that another flow calls, or that a hook runs, gave no
// warning and each of them then failed with FLW-REF-002.
func FlowCallers(cs []model.Collection, ts []FlowTarget) map[FlowTarget][]Caller {
	ix := newIndex(cs)
	out := map[FlowTarget][]Caller{}
	for _, t := range ts {
		i, ok := ix.byID[t.Collection]
		if !ok || !slices.ContainsFunc(cs[i].Flows, func(f model.Flow) bool { return f.ID == t.Flow }) {
			continue
		}
		runs := func(from model.Collection, ref model.Ref) bool {
			fc, f, ok := ix.flow(from, ref)
			return ok && fc.Manifest.ID == t.Collection && f.ID == t.Flow
		}
		for _, rt := range ix.roots {
			for _, n := range rt.allNodes() {
				if n.Value.Type != "subflow" || n.Value.Subflow == nil || !runs(rt.c, n.Value.Subflow.Flow) {
					continue
				}
				caller := Caller{Collection: rt.c.Manifest.Name, CollectionID: rt.c.Manifest.ID, File: rt.file, Node: n.Value.ID, StepName: n.Value.Name,
					Hook: rt.hook, HookPhase: rt.hookPhase, HookOf: rt.hookOf}
				if rt.flow != nil {
					caller.Flow, caller.FlowName = rt.flow.Path, rt.flow.Name
				}
				out[t] = append(out[t], caller)
			}
		}
		for _, c := range cs {
			for _, s := range ix.scopes[c.Manifest.ID] {
				for phase, steps := range map[string][]model.HookStep{phasePre: s.hooks.Pre, phasePost: s.hooks.Post, "message": s.hooks.Message} {
					for k, step := range steps {
						if step.Flow == nil || !runs(c, *step.Flow) {
							continue
						}
						out[t] = append(out[t], Caller{Collection: c.Manifest.Name, CollectionID: c.Manifest.ID, File: s.file,
							Hook: s.stepLabel(phase, k, step), HookPhase: phase, HookOf: s.label})
					}
				}
			}
		}
		slices.SortStableFunc(out[t], func(a, b Caller) int {
			return cmp.Or(cmp.Compare(a.Collection, b.Collection), cmp.Compare(a.File, b.File), cmp.Compare(a.Node, b.Node), cmp.Compare(a.Hook, b.Hook))
		})
	}
	return out
}
