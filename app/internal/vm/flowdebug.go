// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// A debug session runs a flow in parts. It stops before each step that has a breakpoint, and the person may read
// what the earlier steps left, change a variable or a step's output, then continue (to the next breakpoint), step
// (one step) or stop. Each part is an ordinary partial run that stands on the results of the parts before it. A step
// inside a loop or a branch is no part of its own, so the run is held there instead (flowdebughold.go). Breakpoints
// belong to the open flow and are not saved in the file, like skips.

// A step that fails does not end the session: it pauses at the failed step, so a variable or an output can be
// corrected and the step run again (Continue or Step run it again). A breakpoint may carry a condition, and then pauses
// only when it is true when the run gets there.
// Before: a step that failed ended the session, and the person started over from the top to try a correction.

// debugSession is what a running session remembers between its parts.
type debugSession struct {
	env      string
	inputs   map[string]string
	pauseAt  string // the step to pause before when the part that is running passes; "" when it is the last
	seed     uint64 // the seed the first part picked; the later parts repeat it, so generated values agree
	stepping bool   // the part that is running is a Step: it pauses before the next step whatever its condition says
	failed   bool   // the pause is at a step that failed, which Continue and Step run again
	note     string // what to tell the person about the pause, e.g. a condition that could not be read

	gate  *stepGate // where the running part is to hold, inside loops and branches
	inner *heldStep // the step the running part is held before; nil when the pause is between parts
	// passThrough says Continue was pressed while the part ran, so it goes on past an end that is no breakpoint (a Step's).
	passThrough bool
}

// ToggleBreak sets or clears a breakpoint before step, which may be anywhere in the flow.
// Before: a step inside a loop, a branch or a condition was refused.
func (r *FlowRun) ToggleBreak(step string) error {
	if !slices.Contains(r.allStepIDs(), step) {
		return fmt.Errorf("there is no step %s", step)
	}
	if i := slices.Index(r.breaks, step); i >= 0 {
		r.breaks = slices.Delete(r.breaks, i, i+1)
		delete(r.conds, step) // a condition goes with its breakpoint
	} else {
		r.breaks = append(r.breaks, step)
	}
	r.tellGate()
	r.changed()
	return nil
}

// tellGate hands the breakpoints to a session's running part.
func (r *FlowRun) tellGate() {
	if r.dbg != nil {
		r.dbg.gate.setBreaks(r.breaks, r.conds)
	}
}

// allStepIDs are the ids of every step of the flow, those inside others after the one that holds them.
func (r *FlowRun) allStepIDs() []string {
	var out []string
	for n := range model.Walk(r.doc.Draft().Nodes) {
		out = append(out, n.ID)
	}
	return out
}

// breaksInside says some breakpoint is on a step inside another.
func (r *FlowRun) breaksInside() bool {
	own := r.stepIDs()
	return slices.ContainsFunc(r.Breaks(), func(id string) bool { return !slices.Contains(own, id) })
}

// Breaks lists the steps with a breakpoint, in flow order. A step deleted since is not listed.
func (r *FlowRun) Breaks() []string {
	out := []string{}
	for _, id := range r.allStepIDs() {
		if slices.Contains(r.breaks, id) {
			out = append(out, id)
		}
	}
	return out
}

// Paused is the step the session is waiting before, or "".
func (r *FlowRun) Paused() string { return r.paused }

// PausedOnFailure says the pause is at a step that failed, so Continue and Step run it again.
func (r *FlowRun) PausedOnFailure() bool { return r.paused != "" && r.dbg != nil && r.dbg.failed }

// PauseNote is what to tell the person about the pause, "" for none: a condition that could not be read.
func (r *FlowRun) PauseNote() string {
	if r.paused == "" || r.dbg == nil {
		return ""
	}
	return r.dbg.note
}

// BreakCondition is the condition of the breakpoint before step, "" for an unconditional one or none.
func (r *FlowRun) BreakCondition(step string) string { return r.conds[step] }

// SetBreakCondition makes the breakpoint before step pause only when expr is true when the run gets there. expr is an
// expression as a step's when is, over vars, nodes and inputs ("vars.count > 3", "nodes.login.status == 401"). A step
// with no breakpoint gets one. An empty expr makes the breakpoint unconditional again. An expression that cannot be read
// is refused and nothing changes.
func (r *FlowRun) SetBreakCondition(step, expr string) error {
	expr = strings.TrimSpace(expr)
	if expr != "" {
		if err := template.CheckSyntax(expr); err != nil {
			return fmt.Errorf("the condition cannot be read: %w", err)
		}
	}
	if !slices.Contains(r.breaks, step) {
		if err := r.ToggleBreak(step); err != nil {
			return err
		}
	}
	conds := maps.Clone(r.conds)
	if conds == nil {
		conds = map[string]string{}
	}
	if expr == "" {
		delete(conds, step)
	} else {
		conds[step] = expr
	}
	r.conds = conds
	r.tellGate()
	r.changed()
	return nil
}

// reached says whether the run pauses before step, whose breakpoint is met: always for one with no condition, else
// when the condition is true over what the run has left so far. A condition that cannot be evaluated pauses, and says why.
func (r *FlowRun) reached(step string) bool {
	expr := r.conds[step]
	if expr == "" || r.dbg == nil || r.dbg.stepping {
		return true
	}
	ok, _, err := template.Check(expr, r.debugScope())
	if err != nil {
		r.dbg.note = fmt.Sprintf("the condition of %s could not be evaluated: %v", step, err)
		return true
	}
	return ok
}

// debugScope is what a condition reads: the variables the run left, the finished steps' outputs, and the flow's inputs.
func (r *FlowRun) debugScope() template.Scope {
	outs := map[string]any{}
	for id, d := range r.details {
		if d != nil && d.Outputs != nil {
			outs[id] = d.Outputs
		}
	}
	in := map[string]any{}
	if r.dbg != nil {
		for k, v := range r.dbg.inputs {
			in[k] = v
		}
	}
	vars := r.vars
	if vars == nil {
		vars = map[string]any{}
	}
	return template.Scope{Values: map[string]any{"vars": vars, "nodes": outs, "inputs": in}}
}

// stepIDs are the ids of the flow's top-level steps, in order.
func (r *FlowRun) stepIDs() []string {
	nodes := r.doc.Draft().Nodes
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.ID
	}
	return out
}

// Debug runs the saved flow and stops before the first step with a breakpoint. With none it is an ordinary run.
func (r *FlowRun) Debug(env string, inputs map[string]string) {
	if r.running {
		return
	}
	if len(r.Breaks()) == 0 {
		r.dbg, r.paused = nil, ""
		r.Run(env, inputs)
		return
	}
	r.ClearResults()
	r.dbg, r.paused = &debugSession{env: env, inputs: inputs, gate: newStepGate()}, ""
	r.tellGate()
	r.runPart(0, false, true)
}

// Continue runs from the paused step to the next breakpoint, or to the end.
func (r *FlowRun) Continue() {
	if r.held() != nil {
		r.release(-1)
		return
	}
	if from, ok := r.pausedIndex(); ok {
		r.paused = ""
		r.runPart(from, false, false)
	}
}

// Step runs the paused step alone and pauses before the one after it. Inside a loop or a branch, what the step holds
// runs with it, and the next step at its level or above is where it stops.
func (r *FlowRun) Step() {
	if h := r.held(); h != nil {
		r.release(h.nest)
		return
	}
	if from, ok := r.pausedIndex(); ok {
		r.paused = ""
		r.runPart(from, true, false)
	}
}

// StopDebugging ends the session; what has run stays on the canvas. A run that is held is stopped with it.
func (r *FlowRun) StopDebugging() {
	if r.held() != nil {
		r.Cancel()
	}
	r.dbg, r.paused = nil, ""
	r.changed()
}

func (r *FlowRun) pausedIndex() (int, bool) {
	if r.dbg == nil || r.paused == "" || r.running {
		return 0, false
	}
	i := slices.Index(r.stepIDs(), r.paused)
	return i, i >= 0
}

// runPart runs the steps from index from up to the next breakpoint (or just the one, when single). A session's
// first part looks for a breakpoint at from itself (withFirst); a part that continues from a pause does not, since
// that is the step being run.
func (r *FlowRun) runPart(from int, single, withFirst bool) {
	ids := r.stepIDs()
	end := len(ids)
	if single {
		end = min(from+1, len(ids))
	} else {
		start := from + 1
		if withFirst {
			start = from
		}
		for i := start; i < len(ids); i++ {
			if slices.Contains(r.breaks, ids[i]) {
				end = i
				break
			}
		}
	}
	r.dbg.pauseAt, r.dbg.stepping, r.dbg.failed, r.dbg.note = "", single, false, ""
	r.dbg.passThrough = false
	r.dbg.gate.setOver(-1) // a part that is one step ends by itself
	if end < len(ids) {
		r.dbg.pauseAt = ids[end]
	}
	if end == from { // a breakpoint on the very first step: pause before anything runs
		if !r.reached(r.dbg.pauseAt) {
			r.runPart(from, false, false) // its condition is false: go on to the next breakpoint
			return
		}
		r.paused = r.dbg.pauseAt
		r.changed()
		return
	}
	r.start(r.dbg.env, r.dbg.inputs, slices.Clone(ids[from:end]), engine.PurposeDebug, nil)
}

// debugAfter is called when a part ends: it pauses before the next breakpoint when the part passed, and ends the
// session when it failed or was the last.
func (r *FlowRun) debugAfter(o runOutcome) {
	if r.dbg == nil {
		return
	}
	if r.dbg.inner != nil { // the run ended while it was held: it was stopped
		r.dbg.inner, r.paused = nil, ""
	}
	if o.err == nil && r.dbg.seed == 0 {
		r.dbg.seed = o.result.Seed
	}
	if o.err == nil && o.result.Status == engine.StatusPassed && r.dbg.pauseAt != "" {
		// Continue pressed inside a Step goes on past the step's end; else a false condition does the same.
		onward := r.dbg.passThrough && !slices.Contains(r.breaks, r.dbg.pauseAt)
		if onward || !r.reached(r.dbg.pauseAt) { // the run goes on to the next breakpoint
			r.paused = r.dbg.pauseAt
			r.Continue()
			return
		}
		r.paused = r.dbg.pauseAt
		return
	}
	if step := r.failedStep(o); step != "" {
		r.paused, r.dbg.failed, r.dbg.note = step, true, ""
		return
	}
	r.dbg, r.paused = nil, ""
}

// failedStep is the first top-level step of the flow that failed in the part that ended, "" when the part did not end
// that way (it was stopped, could not start, or failed where no step is to blame).
func (r *FlowRun) failedStep(o runOutcome) string {
	if o.err != nil || (o.result.Status != engine.StatusFailed && o.result.Status != engine.StatusError) {
		return ""
	}
	for _, id := range r.stepIDs() {
		if d, ok := r.details[id]; ok && (d.Status == "failed" || d.Status == "error") {
			return id
		}
	}
	return ""
}

// SetVar changes a variable the next part will start with. text is read as JSON (7, true, {"a":1}) and stays
// text when it is not. It works only while paused.
func (r *FlowRun) SetVar(name, text string) {
	if r.paused == "" || name == "" {
		return
	}
	if h := r.held(); h != nil {
		h.setVar(name, readValue(text))
	} else {
		r.vars = with(r.vars, name, readValue(text))
	}
	r.changed()
}

// SetOutput changes one value of a finished step's outputs, which the steps after it will read. Like SetVar it
// reads JSON and works only while paused.
func (r *FlowRun) SetOutput(step, key, text string) {
	if r.paused == "" || key == "" {
		return
	}
	if h := r.held(); h != nil {
		h.setOutput(step, key, readValue(text))
	}
	d, ran := r.details[step]
	if !ran {
		r.changed()
		return
	}
	d.Outputs = with(d.Outputs, key, readValue(text))
	r.changed()
}

// readValue reads text as JSON, or keeps it as text.
func readValue(text string) any {
	var v any
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &v); err != nil {
		return text
	}
	return v
}
