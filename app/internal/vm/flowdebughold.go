// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// A step inside a loop, a branch or a group cannot be run as a part of the flow, so the run that reaches one with a
// breakpoint is held there instead: the engine asks before every step (engine.Deps.Before) and the step starts when
// the answer comes. Only one step is held at a time, and no other step starts while it is.

// stepGate is what a session tells the run about where to stop. The run asks it from its own goroutines; the window
// writes it.
type stepGate struct {
	serial sync.Mutex // one step is held at a time; the others wait to start

	mu     sync.Mutex        // guards what follows
	breaks map[string]string // step id -> its condition, "" for none
	over   int               // stepping: hold the next step nested no deeper than this; -1 when not stepping
	held   *heldStep         // the step that is waiting
}

// heldStep is a step a run is waiting before.
type heldStep struct {
	node, path string
	nest       int
	vars       map[string]any
	outputs    map[string]map[string]any
	note       string
	change     engine.StepChange // what the person changed; the step starts with it
	resume     chan engine.StepChange
}

func newStepGate() *stepGate { return &stepGate{over: -1} }

// setBreaks tells the gate which steps have a breakpoint now.
func (g *stepGate) setBreaks(steps []string, conds map[string]string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.breaks = make(map[string]string, len(steps))
	for _, id := range steps {
		g.breaks[id] = conds[id]
	}
}

func (g *stepGate) setOver(nest int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.over = nest
}

// waiting is the held step, nil when none is.
func (g *stepGate) waiting() *heldStep {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.held
}

func (g *stepGate) hold(h *heldStep) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held = h
}

// before is the engine's Deps.Before. A flow's own steps are held only when stepping: their breakpoints are where the
// session's parts end.
func (g *stepGate) before(ctx context.Context, at engine.StepPoint) engine.StepChange {
	g.serial.Lock()
	defer g.serial.Unlock()
	if ctx.Err() != nil {
		return engine.StepChange{}
	}
	g.mu.Lock()
	cond, stops := g.breaks[at.Node]
	stops = stops && at.Nest > 0
	stepping := g.over >= 0 && at.Nest <= g.over
	g.mu.Unlock()
	if !stepping && !stops {
		return engine.StepChange{}
	}
	note := ""
	if !stepping && cond != "" {
		ok, err := at.Check(cond)
		switch {
		case err != nil:
			note = fmt.Sprintf("the condition of %s could not be evaluated: %v", at.Node, err)
		case !ok:
			return engine.StepChange{}
		}
	}
	h := &heldStep{node: at.Node, path: at.Path, nest: at.Nest, note: note, resume: make(chan engine.StepChange, 1)}
	h.vars, h.outputs = at.Values()
	g.hold(h)
	defer g.hold(nil)
	at.Hold()
	select {
	case change := <-h.resume:
		return change
	case <-ctx.Done():
		return engine.StepChange{}
	}
}

// held is the step the run is waiting before, nil when it is not.
func (r *FlowRun) held() *heldStep {
	if r.dbg == nil {
		return nil
	}
	return r.dbg.inner
}

// applyHeld shows that the run is waiting: every event of what ran before has been folded in by now.
func (r *FlowRun) applyHeld(ev engine.StepHeld) {
	if r.dbg == nil {
		return
	}
	h := r.dbg.gate.waiting()
	if h == nil || h.path != ev.Path {
		return // stopped meanwhile
	}
	r.dbg.inner, r.paused, r.dbg.failed, r.dbg.note = h, h.node, false, h.note
	if r.timeLimited(h.node) {
		r.dbg.note = joinNotes(r.dbg.note, "the time limits of the loops and branches around this step are off while debugging")
	}
	r.changed()
}

func joinNotes(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// timeLimited says a step sits inside one that has a time limit.
func (r *FlowRun) timeLimited(step string) bool {
	nodes := r.doc.Draft().Nodes
	for n := range model.Walk(nodes) {
		if n.Timeout > 0 && n.ID != step && slices.Contains(nodeIDsWithin([]model.Node{n}, n.ID), step) {
			return true
		}
	}
	return false
}

// release lets the held step start, with what the person changed. over is how Step says where to stop next; -1 runs on
// to the next breakpoint.
func (r *FlowRun) release(over int) {
	h := r.dbg.inner
	r.dbg.gate.setOver(over)
	r.dbg.stepping, r.dbg.passThrough = over >= 0, over < 0
	r.dbg.inner, r.paused, r.dbg.note = nil, "", ""
	r.changed()
	h.resume <- h.change
}

// PausedAt is the held step's instance, such as each[2]/call; "" when the pause is between the flow's own steps.
func (r *FlowRun) PausedAt() string {
	if h := r.held(); h != nil {
		return h.path
	}
	return ""
}

// DebugValue is one step's outputs as a paused session shows them.
type DebugValue struct {
	Step    string
	Outputs map[string]any
}

// DebugVars are the variables the paused step, or the next part, starts with.
func (r *FlowRun) DebugVars() map[string]any {
	if h := r.held(); h != nil {
		return h.vars
	}
	return r.vars
}

// DebugOutputs are the outputs of the finished steps the pause can read, in flow order.
func (r *FlowRun) DebugOutputs() []DebugValue {
	var out []DebugValue
	h := r.held()
	if h == nil {
		for _, n := range r.doc.Draft().Nodes {
			if d, ok := r.Detail(n.ID); ok && len(d.Outputs) > 0 {
				out = append(out, DebugValue{Step: n.ID, Outputs: d.Outputs})
			}
		}
		return out
	}
	for n := range model.Walk(r.doc.Draft().Nodes) {
		values := h.outputs[n.ID]
		if n.Type == "request" || n.Type == "fetch" || n.Type == "webhook" {
			values = maps.Clone(values) // the body and headers are in the response, as after any step
			delete(values, "body")
			delete(values, "headers")
		}
		if len(values) > 0 {
			out = append(out, DebugValue{Step: n.ID, Outputs: values})
		}
	}
	return out
}

// setVar and setOutput record what the held step is to start with.
func (h *heldStep) setVar(name string, v any) {
	h.vars = with(h.vars, name, v)
	h.change.Vars = with(h.change.Vars, name, v)
}

func (h *heldStep) setOutput(step, key string, v any) {
	if h.outputs[step] == nil {
		return
	}
	h.outputs[step] = with(h.outputs[step], key, v)
	if h.change.Outputs == nil {
		h.change.Outputs = map[string]map[string]any{}
	}
	h.change.Outputs[step] = with(h.change.Outputs[step], key, v)
}

// with is m with name set, leaving m as it was.
func with(m map[string]any, name string, v any) map[string]any {
	out := maps.Clone(m)
	if out == nil {
		out = map[string]any{}
	}
	out[name] = v
	return out
}
