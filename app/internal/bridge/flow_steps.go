// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// StepChoice is one thing the step popup offers.
type StepChoice struct {
	Group       string `json:"group"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Mode        string `json:"mode,omitempty"`
}

// stepsOf lists what the popup offers, in order.
func stepsOf() []StepChoice {
	entries := vm.StepCatalog()
	out := make([]StepChoice, 0, len(entries))
	for _, e := range entries {
		out = append(out, StepChoice{Group: e.Group, Name: e.Name, Description: e.Description, Type: e.Type, Mode: e.Mode})
	}
	return out
}

// ConvertStep turns step into the kind typ (with mode, "" for the kind's own)
// and returns the fields that do not carry over, so the panel can say so
// before the person agrees. With apply false nothing changes; with apply
// true the change is one undo step.
func (s *FlowService) ConvertStep(node, step, typ, mode string, apply bool) ([]string, error) {
	lost := []string{}
	err := s.edit(node, func(o *openFlow) error {
		n, ok := o.doc.Node(step)
		if !ok {
			return fmt.Errorf("no step %s", step)
		}
		converted, gone := vm.ConvertStep(n, vm.StepEntry{Type: typ, Mode: mode})
		lost = append(lost, gone...)
		if !apply {
			return nil
		}
		o.doc.EditNode(step, func(target *model.Node) { *target = converted })
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return lost, err
}

// SetColor gives step the colour (one of the library's names, "" for its
// category's own). One undo step.
func (s *FlowService) SetColor(node, step, color string) error {
	return s.edit(node, func(o *openFlow) error {
		if err := o.doc.SetColor(step, color); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// SetArrowStyle says how the arrows that leave step are drawn: "square" (also ""), the default, or "curved". One undo
// step.
func (s *FlowService) SetArrowStyle(node, step, style string) error {
	return s.edit(node, func(o *openFlow) error {
		if err := o.doc.SetArrowStyle(step, style); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// Duplicate puts a copy of step right after it, selects the copy and returns
// its id.
func (s *FlowService) Duplicate(node, step string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		var err error
		if id, err = o.doc.Duplicate(step); err != nil {
			return err
		}
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// AddRouteByStatus puts a Route that takes a path by the response status of
// step right after it (cases for 200, 404 and 5xx, and an else), selects it
// and returns its id.
func (s *FlowService) AddRouteByStatus(node, step string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		var err error
		if id, err = o.doc.AddRouteByStatus(step); err != nil {
			return err
		}
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// Wrap puts the selected steps, which must sit next to each other, inside a new loop, parallel step or route (kind) and selects
// it. Other steps that read the wrapped steps' results are named in a notice, since they may not find them any more.
func (s *FlowService) Wrap(node, kind string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		made, readBy, err := o.doc.Wrap(o.selection(), kind)
		if err != nil {
			return err
		}
		id = made
		o.selected, o.also = made, nil
		s.app.emit("flow", s.view(node, o))
		if len(readBy) > 0 {
			s.app.emit("notice", Notice{Level: "info", Text: wrapReadersText(readBy)})
		}
		return nil
	})
	return id, err
}

// wrapReadersText names the steps that read what the wrapped steps made.
func wrapReadersText(readBy []string) string {
	who := fmt.Sprintf("%d steps outside read", len(readBy))
	if len(readBy) == 1 {
		who = "1 step outside reads"
	}
	return "Wrapped. " + who + " what the wrapped steps made (" + strings.Join(readBy, ", ") + "): check they still find it."
}

// SetNote sets the line of text shown above step ("" takes it away). A note is not a step: no arrow reaches it and a
// run never reads it. One undo step.
func (s *FlowService) SetNote(node, step, text string) error {
	return s.edit(node, func(o *openFlow) error {
		if err := o.doc.SetNote(step, text); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// Group gathers the selected steps, which must sit next to each other, in a group called name ("" picks a free
// "Group n"). A group is a framed, foldable label on the canvas; the run does not change. Returns the group's id (its
// first step's). One undo step.
func (s *FlowService) Group(node, name string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		sel := o.selection()
		if err := o.doc.Group(sel, name); err != nil {
			return err
		}
		id = groupIDOf(o.doc, sel[0])
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// groupIDOf is the id of the group step is in: its first step's. "" when it is in none.
func groupIDOf(d *vm.FlowDoc, step string) string {
	for _, g := range d.Diagram().Groups {
		if slices.Contains(g.Steps, step) {
			return g.ID
		}
	}
	return ""
}

// Ungroup takes apart the group step is in; its steps stay where they are. One undo step.
func (s *FlowService) Ungroup(node, step string) error {
	return s.edit(node, func(o *openFlow) error {
		if err := o.doc.Ungroup(step); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// RenameGroup renames the group step is in; "" takes it apart.
func (s *FlowService) RenameGroup(node, step, name string) error {
	return s.edit(node, func(o *openFlow) error {
		if err := o.doc.RenameGroup(step, name); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// SetGroupColour gives the frame of the group step is in a colour ("" for the default).
func (s *FlowService) SetGroupColour(node, step, colour string) error {
	return s.edit(node, func(o *openFlow) error {
		if err := o.doc.SetGroupColour(step, colour); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}

// SetGroupNote sets the line of text shown above the group step is in ("" takes it away).
func (s *FlowService) SetGroupNote(node, step, text string) error {
	return s.edit(node, func(o *openFlow) error {
		if err := o.doc.SetGroupNote(step, text); err != nil {
			return err
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
}
