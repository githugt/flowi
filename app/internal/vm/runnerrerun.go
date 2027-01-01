// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"maps"
	"slices"

	"github.com/githugt/flowi/lib/engine"
)

// Rerun is a run of only the steps of a list that did not pass, standing on what the others left.
type Rerun struct {
	Only  []string                  // the steps to run, by their ids in the flow, in list order
	Prior map[string]map[string]any // the outputs of the steps left out
	Vars  map[string]any            // the flow's variables as the last run ended
	Kept  map[string]any            // the values the steps left out read from their responses
	// Again are the steps that passed and are run once more, because a value another step reads from them was not kept.
	Again []string
}

// PlanRerun says which of the ticked steps to run again after last: those that failed and those the run did not reach.
// A step that passed is not sent a second time: the values it read from its response are handed to the run. Only when
// such a value cannot be handed over (it holds a secret, so the run kept it masked) is the step that reads it from the
// server run again too.
func PlanRerun(steps []RunnerStep, last RunnerResult) Rerun {
	var out Rerun
	run := map[string]bool{}
	for _, s := range steps {
		if r := last.Steps[s.Node]; s.On && (r == nil || r.State != ResultPassed) {
			run[s.Node] = true
		}
	}
	kept := map[string]any{}
	for _, s := range steps {
		if r := last.Steps[s.Node]; r != nil && r.State == ResultPassed {
			maps.Copy(kept, withoutMaskedMap(r.Extracted))
		}
	}
	// A step run again may itself read a value from one that is left out, so this goes round until nothing is added.
	for added := true; added; {
		added = false
		for i, s := range steps {
			if !run[s.Node] {
				continue
			}
			for _, name := range s.Reads {
				if _, ok := kept[name]; ok {
					continue
				}
				for j := i - 1; j >= 0; j-- {
					if from := steps[j]; from.On && slices.Contains(from.Sets, name) {
						if !run[from.Node] {
							run[from.Node], added = true, true
							out.Again = append(out.Again, from.Node)
						}
						break
					}
				}
			}
		}
	}
	out.Prior, out.Vars, out.Kept = map[string]map[string]any{}, withoutMaskedMap(last.Vars), kept
	for _, s := range steps {
		switch r := last.Steps[s.Node]; {
		case run[s.Node]:
			out.Only = append(out.Only, s.Node)
		case r != nil && r.Outputs != nil:
			out.Prior[s.Node] = withoutMaskedMap(r.Outputs)
		}
	}
	return out
}

// MergeRerun is base with the steps of part, which ran only nodes, in place of their earlier results: what the whole
// list stands at now. Neither is changed.
func MergeRerun(base, part RunnerResult, nodes []string) RunnerResult {
	out := part
	out.Steps = maps.Clone(base.Steps)
	if out.Steps == nil {
		out.Steps = map[string]*RunnerStepResult{}
	}
	maps.Copy(out.Steps, part.Steps)
	out.Order = nil
	for _, at := range base.Order {
		if !slices.Contains(nodes, at.Node) {
			out.Order = append(out.Order, at)
		}
	}
	out.Order = append(out.Order, part.Order...)
	vars := maps.Clone(base.Vars)
	if vars == nil {
		vars = map[string]any{}
	}
	maps.Copy(vars, part.Vars)
	out.Vars = vars
	// The run of a part passes when its part did; the list has passed only when nothing in it is left failed.
	if out.Status == string(engine.StatusPassed) {
		for _, r := range out.Steps {
			if r.State == ResultFailed {
				out.Status = string(engine.StatusFailed)
			}
		}
	}
	return out
}
