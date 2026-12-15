// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"maps"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

// RunScope says which part of a flow a partial run covers, around one step.
type RunScope int

const (
	// ScopeOnly runs the step alone, reading the others' outputs from the last run.
	ScopeOnly RunScope = iota
	// ScopeUntil runs the step and everything it depends on.
	ScopeUntil
	// ScopeFrom runs the step and everything that depends on it, reading the
	// others' outputs from the last run.
	ScopeFrom
)

// PartialNodes are the top-level nodes a partial run around id covers, in flow
// order. A step inside a condition, a batch or a strip stands for the top-level
// node that holds it. ok is false when id is not in the flow.
func PartialNodes(list []model.Node, id string, kind RunScope) (ids []string, ok bool) {
	at := topLevelIndex(list, id)
	if at < 0 {
		return nil, false
	}
	deps := dependencyIndexes(list)
	chosen := map[int]bool{at: true}
	switch kind {
	case ScopeUntil:
		addAncestors(chosen, deps, at)
	case ScopeFrom:
		addDescendants(chosen, deps)
	case ScopeOnly:
	}
	for i, n := range list {
		if chosen[i] {
			ids = append(ids, n.ID)
		}
	}
	return ids, true
}

// topLevelIndex is the index of the top-level node that is, or holds, id.
func topLevelIndex(list []model.Node, id string) int {
	for i := range list {
		if _, _, found := locate(list[i:i+1], "$", id); found {
			return i
		}
	}
	return -1
}

// dependencyIndexes mirrors the engine: a node waits for its needs, or for the
// node before it when it has none.
func dependencyIndexes(list []model.Node) [][]int {
	index := make(map[string]int, len(list))
	for i, n := range list {
		index[n.ID] = i
	}
	out := make([][]int, len(list))
	for i, n := range list {
		previous := ""
		if i > 0 {
			previous = list[i-1].ID
		}
		for _, a := range n.Arrows(previous) {
			if j, ok := index[a.From]; ok {
				out[i] = append(out[i], j)
			}
		}
	}
	return out
}

func addAncestors(chosen map[int]bool, deps [][]int, i int) {
	for _, j := range deps[i] {
		if !chosen[j] {
			chosen[j] = true
			addAncestors(chosen, deps, j)
		}
	}
}

func addDescendants(chosen map[int]bool, deps [][]int) {
	for i := range deps {
		if chosen[i] {
			continue
		}
		for _, j := range deps[i] {
			if chosen[j] {
				chosen[i] = true
				addDescendants(chosen, deps)
				break
			}
		}
	}
}

// nodeIDsWithin is id and the ids of the steps inside the top-level node id.
func nodeIDsWithin(list []model.Node, id string) []string {
	ids := map[string]bool{}
	for _, n := range list {
		if n.ID == id {
			allIDs([]model.Node{n}, ids)
		}
	}
	out := make([]string, 0, len(ids))
	for inner := range ids {
		out = append(out, inner)
	}
	return out
}

// PartProblems lists, one plain sentence each, what a partial run around node would read that nothing has made yet: a
// step left out of the run that has no result from an earlier run, and a step in the run that needs it. A read with a
// default is no problem. The sentences are a warning; the run may still go ahead.
// Before: a step run on its own in a flow that had never run failed with a template error about a missing value.
func (r *FlowRun) PartProblems(node string, scope RunScope) []string {
	draft := r.doc.Draft()
	only, ok := PartialNodes(draft.Nodes, node, scope)
	if !ok {
		return []string{}
	}
	var missing []string
	var saved *savedSeed
	for _, n := range draft.Nodes {
		if d, ran := r.details[n.ID]; slices.Contains(only, n.ID) || n.Skipped || (ran && d.Outputs != nil) {
			continue
		}
		// A saved run of the flow can stand in for a result this window has not made.
		if saved == nil {
			saved = r.savedSeed()
		}
		if out, ok := saved.detail.Outputs[n.ID]; !ok || out == nil {
			missing = append(missing, n.ID)
		}
	}
	out := []string{}
	for _, s := range analysis.SkipReaders(draft, missing) {
		if !s.Required || !slices.Contains(only, topLevelOf(draft, s.Reader)) {
			continue
		}
		out = append(out, fmt.Sprintf("%s reads %s, and %s has no result yet: run the flow from the start once, or run anyway to see it fail.", s.Reader, s.Reads, s.Skipped))
	}
	return out
}

// topLevelOf is the id of the top-level node that is, or holds, id.
func topLevelOf(f model.Flow, id string) string {
	if i := topLevelIndex(f.Nodes, id); i >= 0 {
		return f.Nodes[i].ID
	}
	return ""
}

// savedSeed is the latest saved run of the flow itself (not a part of it or a check): what a part run reads for the
// steps this window has no result for, as a run of the flow in the command line would have left them.
type savedSeed struct {
	detail flowi.RunDetail
	run    flowi.RunSummary
	found  bool
}

// readSavedSeed reads it from the library, which parses up to 50 run reports: call it off the UI goroutine. found is
// false when the flow has no saved run, and detail is then empty (never nil maps).
func readSavedSeed(b SavedRunsBackend, target flowi.FlowTarget) *savedSeed {
	none := &savedSeed{detail: flowi.RunDetail{Outputs: map[string]map[string]any{}}}
	for _, run := range b.FlowRuns(target, 0) {
		if !run.Counted() {
			continue
		}
		d, err := b.FlowRunDetail(target, run.ID)
		if err != nil {
			return none
		}
		if d.Outputs == nil {
			d.Outputs = map[string]map[string]any{}
		}
		return &savedSeed{detail: d, run: run, found: true}
	}
	return none
}

// LoadSavedSeed reads the flow's latest saved run on the worker, keeps it until the next run of this window ends, and
// then calls done on the UI goroutine. PartProblems, PartSeedNote and PartInputs read the kept one: call this first.
// Before: they read up to 50 run reports from disk on the UI goroutine at every call.
func (r *FlowRun) LoadSavedSeed(done func()) {
	if r.saved != nil {
		done()
		return
	}
	gen, target := r.savedGen, r.doc.Target()
	Run(r.w, func() *savedSeed { return readSavedSeed(r.b, target) }, func(s *savedSeed) {
		if gen == r.savedGen && r.saved == nil {
			r.saved = s
		}
		done()
	})
}

// forgetSavedSeed drops the kept saved run: a run that just ended may have saved a newer one, and a load that is still
// under way must not store the older.
func (r *FlowRun) forgetSavedSeed() { r.saved, r.savedGen = nil, r.savedGen+1 }

// savedSeed is the kept saved run (see LoadSavedSeed); until one is loaded it is as if the flow had none. A headless
// test, whose inline worker runs at once on the caller, loads it here.
func (r *FlowRun) savedSeed() *savedSeed {
	if r.saved == nil && r.w.inline {
		r.LoadSavedSeed(func() {})
	}
	if r.saved == nil {
		return &savedSeed{detail: flowi.RunDetail{Outputs: map[string]map[string]any{}}}
	}
	return r.saved
}

// priorVars are the variables a part run starts with: the ones the last run in this window ended with, else the saved
// run's, without any value a secret was masked out of: a run keeps no secret, so "••••••" is not the value, and sending
// it would be a request with a made-up credential. A step that reads such a variable fails on an undefined value (or
// gets the value the person types in Edit and re-run) instead.
func (r *FlowRun) priorVars() map[string]any { return withoutMaskedMap(r.rawPriorVars()) }

// rawPriorVars is priorVars with the masked values still in it, so they can be listed.
func (r *FlowRun) rawPriorVars() map[string]any {
	if r.seed != nil {
		return r.seed.Vars
	}
	if len(r.vars) > 0 {
		return r.vars
	}
	if s := r.savedSeed(); s.found {
		return s.detail.Vars
	}
	return r.vars
}

// PartSeedNote says, when a part run around node would read results from the saved run of the flow because this window
// has none, which run that is ("Steps before this one use the results of the saved run at 14:03."); "" when it would not.
func (r *FlowRun) PartSeedNote(node string, scope RunScope) string {
	draft := r.doc.Draft()
	only, ok := PartialNodes(draft.Nodes, node, scope)
	if !ok {
		return ""
	}
	var s *savedSeed
	for _, n := range draft.Nodes {
		if d, ran := r.details[n.ID]; slices.Contains(only, n.ID) || (ran && d.Outputs != nil) {
			continue
		}
		if s == nil {
			s = r.savedSeed()
		}
		if out, ok := s.detail.Outputs[n.ID]; ok && out != nil {
			return "The steps left out use the results of the saved run at " + s.run.Started.Local().Format("15:04:05") + "."
		}
	}
	return ""
}

// PartInput is a variable a part run reads that was set before it, by a step left out of the run: what the person can
// change to see how the part behaves with another value.
type PartInput struct {
	Name  string
	Value string // what the last run ended with, on one line; "" for a masked one
	// Masked says the last run's value held a secret that was masked out of it: it is not kept, so the re-run has no
	// value for it unless the person gives one.
	Masked bool
	// Readers are the steps of the part run that read it, by id.
	Readers []string
}

// PartInputs lists the variables a part run around node would read from the last run: read by a step that runs, and set
// by none of the steps that run (one that runs would overwrite a change at once). A variable the last run did not end
// with is left out: there is no value to change.
func (r *FlowRun) PartInputs(node string, scope RunScope) []PartInput {
	draft := r.doc.Draft()
	only, ok := PartialNodes(draft.Nodes, node, scope)
	if !ok {
		return []PartInput{}
	}
	vars := r.rawPriorVars()
	uses := ScanFlow(draft)
	out := []PartInput{}
	for _, name := range slices.Sorted(maps.Keys(uses.Readers)) {
		value, has := vars[name]
		if !has || slices.ContainsFunc(uses.Writers[name], func(w string) bool { return slices.Contains(only, topLevelOf(draft, w)) }) {
			continue
		}
		readers := slices.DeleteFunc(slices.Clone(uses.Readers[name]), func(s string) bool { return !slices.Contains(only, topLevelOf(draft, s)) })
		if len(readers) > 0 {
			in := PartInput{Name: name, Value: oneLineValue(value), Readers: readers}
			if holdsMask(value) {
				in.Value, in.Masked = "", true
			}
			out = append(out, in)
		}
	}
	return out
}

// withEdits is vars with each edit laid over it, the text read as JSON when it is (7, true, {"a":1}) and kept as text
// when not, as the debugger reads a variable it is given. vars itself is not changed: it is what the last run ended with.
func withEdits(vars map[string]any, edits map[string]string) map[string]any {
	if len(edits) == 0 {
		return vars
	}
	out := maps.Clone(vars)
	if out == nil {
		out = map[string]any{}
	}
	for name, text := range edits {
		out[name] = readValue(text)
	}
	return out
}
