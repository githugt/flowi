// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"maps"
	"slices"
)

// DebugView is the open flow's breakpoints, and while a session is paused, where, with the variables the next part
// will start with.
type DebugView struct {
	Breaks []string   `json:"breaks"` // steps a session pauses before, in flow order
	Paused string     `json:"paused"` // the step a session waits before, "" when none
	Vars   []VarValue `json:"vars"`   // what the next part starts with; empty unless paused
	// Outputs are the values the finished steps left, which the steps after the pause read; each can be changed. Empty
	// unless paused. Before: SetDebugOutput worked but nothing in the window offered it.
	Outputs []StepOutputs `json:"outputs"`
	// Conditions are the breakpoints that pause only when an expression is true, by step.
	Conditions map[string]string `json:"conditions"`
	// Failed says the pause is at a step that failed: Continue and Step run it again, after a correction.
	Failed bool `json:"failed"`
	// Note says something about the pause, such as a condition that could not be evaluated; "" for nothing.
	Note string `json:"note"`
}

// StepOutputs are the outputs of one finished step.
type StepOutputs struct {
	Step   string     `json:"step"`
	Values []VarValue `json:"values"`
}

// debugOf is the open flow's debug state.
func debugOf(o *openFlow) DebugView {
	v := DebugView{Breaks: o.run.Breaks(), Paused: o.run.Paused(), Vars: []VarValue{}, Outputs: []StepOutputs{}, Conditions: map[string]string{},
		Failed: o.run.PausedOnFailure(), Note: o.run.PauseNote()}
	for _, id := range v.Breaks {
		if c := o.run.BreakCondition(id); c != "" {
			v.Conditions[id] = c
		}
	}
	if v.Paused != "" {
		for _, n := range o.doc.Draft().Nodes {
			d, ok := o.run.Detail(n.ID)
			if !ok || len(d.Outputs) == 0 {
				continue
			}
			so := StepOutputs{Step: n.ID, Values: []VarValue{}}
			for _, key := range slices.Sorted(maps.Keys(d.Outputs)) {
				so.Values = append(so.Values, VarValue{Name: key, Value: oneLine(d.Outputs[key], varValueWidth)})
			}
			v.Outputs = append(v.Outputs, so)
		}
		vars := o.run.Vars()
		for _, name := range slices.Sorted(maps.Keys(vars)) {
			v.Vars = append(v.Vars, VarValue{Name: name, Value: oneLine(vars[name], varValueWidth)})
		}
	}
	return v
}

// ToggleBreak sets or clears a breakpoint before a step. The list is kept with the open flow, not in the file.
// A step that cannot have one (inside a loop, a branch or a condition) is refused with the reason, which the window
// shows.
func (s *FlowService) ToggleBreak(node, step string) error {
	return s.edit(node, func(o *openFlow) error {
		if _, ok := o.doc.Node(step); !ok {
			return fmt.Errorf("no step %s", step)
		}
		if err := o.run.ToggleBreak(step); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// SetBreakCondition makes the breakpoint before a step pause only when expr is true when the run gets there ("" for
// every time). A step with no breakpoint gets one. An expression that cannot be read is refused with the reason.
func (s *FlowService) SetBreakCondition(node, step, expr string) error {
	return s.edit(node, func(o *openFlow) error {
		if _, ok := o.doc.Node(step); !ok {
			return fmt.Errorf("no step %s", step)
		}
		if err := o.run.SetBreakCondition(step, expr); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// Debug runs the flow and pauses before the first breakpoint.
func (s *FlowService) Debug(node string, inputs map[string]string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.run.Debug(s.app.workspace.SelectedEnv(), inputs)
		return nil
	})
}

// Continue runs from the paused step to the next breakpoint, or to the end.
func (s *FlowService) Continue(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.run.Continue(); return nil })
}

// Step runs the paused step and pauses before the next.
func (s *FlowService) Step(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.run.Step(); return nil })
}

// StopDebugging ends the session.
func (s *FlowService) StopDebugging(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.run.StopDebugging(); return nil })
}

// SetDebugVar changes a variable the next part starts with. text is read as JSON, or kept as text.
func (s *FlowService) SetDebugVar(node, name, text string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.run.SetVar(name, text)
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// SetDebugOutput changes one value of a finished step's outputs, which the steps after it read.
func (s *FlowService) SetDebugOutput(node, step, key, text string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.run.SetOutput(step, key, text)
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}
