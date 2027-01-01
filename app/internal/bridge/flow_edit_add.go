// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"strconv"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/canvas"
	"github.com/githugt/flowi/app/internal/vm"
)

// AddStep adds a new step of type typ: at the slot under (x, y) when it has
// one, else at the end of the flow. It selects the new step.
func (s *FlowService) AddStep(node, typ string, x, y int64, snap float64, placed bool) string {
	var id string
	_ = s.edit(node, func(o *openFlow) error {
		d := o.doc
		list, index := "$.nodes", len(d.Draft().Nodes)
		// Added from the palette or the menu, a step goes after the selected one, else at the end.
		if l, i, ok := d.Locate(o.selected); !placed && o.selected != "" && ok {
			list, index = l, i+1
		}
		if placed {
			slot := canvas.CardTarget(d.Diagram(), model.Point{X: x, Y: y}, "", snap, d.Locate)
			if slot.OK {
				list, index = slot.List, slot.Index
			}
		}
		id = d.Insert(model.NodeType(typ), list, index, initialStep(model.NodeType(typ), d.NodesAt(list), index))
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id
}

// AddPresetStep adds a Set step that starts with what the entry it came from is for (see vm.PresetValues): Transform
// opens on an expression row, Generate data on an email and a name. Placed like AddStep without a position: after the
// selected step, else at the end. It selects the new step and returns its id.
func (s *FlowService) AddPresetStep(node, mode string) string {
	var id string
	_ = s.edit(node, func(o *openFlow) error {
		d := o.doc
		list, index := "$.nodes", len(d.Draft().Nodes)
		if l, i, ok := d.Locate(o.selected); o.selected != "" && ok {
			list, index = l, i+1
		}
		id = d.Insert("set", list, index, func(n *model.Node) { n.Values = vm.PresetValues(mode) })
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id
}

// AddRequestStep adds a step that sends the request with the given id (one of the flow's choices), after the
// selected step or at the end, selects it and returns its id. Before, the only way to put a request in a flow was an
// empty request step and a flat select.
func (s *FlowService) AddRequestStep(node, request string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		d := o.doc
		var choice *Choice
		for _, c := range s.requestChoices(d.Collection()) {
			if c.ID == request {
				choice = &c
				break
			}
		}
		if choice == nil {
			return fmt.Errorf("the flow cannot call request %q: it is not in the flow's collection or its dependencies", request)
		}
		list, index := "$.nodes", len(d.Draft().Nodes)
		if l, i, ok := d.Locate(o.selected); o.selected != "" && ok {
			list, index = l, i+1
		}
		ref := model.Ref{Collection: choice.Dep, ID: model.ID(choice.ID), Path: choice.Path}
		_, req, found := s.requestOf(d.Collection(), ref)
		taken := d.OpenConnections()
		id = d.Insert("request", list, index, func(n *model.Node) {
			n.Request = &model.RequestCall{Request: ref}
			if found {
				listenByDefault(req, n.Request, taken)
			}
			vm.FillStepText(d.Collection(), n)
		})
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// AddStepNear adds a step of type typ right before or right after step, in
// the same list, selects it and returns its id. The canvas has a + on each
// side of a card: AddStep put every new step after the selected one, so a
// step could not be added in front of another. An unknown step adds at the
// end, as AddStep does.
func (s *FlowService) AddStepNear(node, typ, step string, before bool) string {
	var id string
	_ = s.edit(node, func(o *openFlow) error {
		d := o.doc
		list, index := "$.nodes", len(d.Draft().Nodes)
		if l, i, ok := d.Locate(step); ok {
			list, index = l, i
			if !before {
				index++
			}
		}
		id = d.Insert(model.NodeType(typ), list, index, initialStep(model.NodeType(typ), d.NodesAt(list), index))
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id
}

// AddStepInto adds a step of type typ at the end of a lane of the container step (lane 0 is a loop's body, a case
// or branch by its number, and after the last case the else), selects it and returns its id.
func (s *FlowService) AddStepInto(node, typ, container string, lane int) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		d := o.doc
		list, ok := d.LanePath(container, lane)
		if !ok {
			return fmt.Errorf("%s has no lane %d", container, lane)
		}
		id = d.Insert(model.NodeType(typ), list, len(d.NodesAt(list)), nil)
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// initialStep fills what a new step of type typ should not start without: a
// condition starts with a test about the request before it, which is what
// people test, so the field is not an empty box.
func initialStep(typ model.NodeType, siblings []model.Node, index int) func(n *model.Node) {
	if typ != "condition" || index < 1 || index > len(siblings) || siblings[index-1].Type != "request" {
		return nil
	}
	check := "nodes." + siblings[index-1].ID + ".status == 200"
	return func(n *model.Node) { n.Params = vm.SetParam(n.Params, "check", check) }
}

// paramFrom converts the text of a parameter of the given spec by its kind.
func paramFrom(spec flowi.NodeParam, known bool) func(string) (any, bool) {
	return func(text string) (any, bool) {
		if !known {
			return text, true
		}
		switch spec.Kind {
		case "bool":
			return text == "true", true
		case "int":
			n, err := strconv.ParseInt(text, 10, 64)
			return n, err == nil
		}
		return text, true
	}
}

// withVariables keeps the parameters the spec names and replaces the rest
// with the variable rows.
func withVariables(params []model.Field, spec flowi.NodeSpec, rows []model.KeyValue) []model.Field {
	var kept []model.Field
	for _, f := range params {
		if _, isSpec := spec.Param(f.Key); isSpec {
			kept = append(kept, f)
		}
	}
	for _, x := range rows {
		kept = append(kept, model.Field{Key: x.Key, Value: x.Value})
	}
	return kept
}
