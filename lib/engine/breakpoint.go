// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// StepPoint is a step of the flow being run that is about to start (see Deps.Before).
type StepPoint struct {
	Node string // the step's id
	Path string // the instance path, such as each[2]/call
	// Nest is how many loops, branches and groups the step sits in; 0 for a step of the flow itself.
	Nest int
	// Check says whether an expression, as a step's when is, is true with what the step will read.
	Check func(expr string) (bool, error)
	// Values are the variables and the earlier steps' outputs the step will read, secrets masked.
	Values func() (vars map[string]any, outputs map[string]map[string]any)
	// Hold reports that the step is being held (a StepHeld event), after every event of what ran before it.
	Hold func()
}

// StepChange is what a held step starts with that the run had not set: variables, and values of finished steps'
// outputs. The zero value changes nothing.
type StepChange struct {
	Vars    map[string]any
	Outputs map[string]map[string]any // step id, then output name
}

// StepHeld says Deps.Before is holding a step: the run waits for it.
type StepHeld struct {
	RunID, Path, Node string
}

// EventName implements Event.
func (StepHeld) EventName() string { return "StepHeld" }

// stopBefore asks Deps.Before about a step that is about to start, and applies what it changed. Only the steps of the
// flow that was run are asked about: not those of a subflow or of a hook's flow, which are other files.
//
// It says whether the run was stopped while the step was held: such a step is not run.
//
// Before: a debugger could only run a flow in parts made of its own steps, so nothing inside a loop or a branch could
// be stopped at.
func (r *runner) stopBefore(ctx context.Context, f *frame, n model.Node, path string) (stopped bool) {
	if r.deps.Before == nil || r.skip[n.ID] || r.skip[path] || n.Skipped || ctx.Err() != nil {
		return false
	}
	r.mu.Lock()
	root := r.rootFrame
	r.mu.Unlock()
	if root == nil || f.fs != root.fs {
		return false
	}
	change := r.deps.Before(ctx, StepPoint{
		Node: n.ID, Path: path, Nest: f.nest,
		Check: func(expr string) (bool, error) {
			ok, _, err := template.Check(expr, f.scope(r))
			return ok, err
		},
		Values: func() (map[string]any, map[string]map[string]any) {
			m := r.secrets.current()
			vars, _ := maskValue(f.vars.Snapshot(), m).(map[string]any)
			outs := map[string]map[string]any{}
			for id, v := range f.outputs.snapshot() {
				if one, ok := v.(map[string]any); ok {
					outs[id], _ = maskValue(one, m).(map[string]any)
				}
			}
			return vars, outs
		},
		Hold: func() { r.emit(StepHeld{RunID: r.runID, Path: path, Node: n.ID}) },
	})
	for name, v := range change.Vars {
		f.vars.Assign(name, v)
	}
	for id, values := range change.Outputs {
		f.outputs.change(id, values)
	}
	return ctx.Err() != nil
}
