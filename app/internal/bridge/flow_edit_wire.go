// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/canvas"
	"github.com/githugt/flowi/app/internal/vm"
)

// Connect makes the unit `to` wait for the unit `from`: its first step gets
// the last step of `from` in its needs (dragging from a port to a step). It is refused, with the reason, when the
// layout could not draw the arrow: the steps are in different lists, or `to` comes before `from`.
func (s *FlowService) Connect(node, from, to string) error {
	return s.edit(node, func(o *openFlow) error {
		g := o.doc.Diagram()
		src, ok1 := g.Unit(from)
		dst, ok2 := g.Unit(to)
		if !ok1 || !ok2 || from == to {
			return nil
		}
		first, need := dst.Nodes[0], src.Nodes[len(src.Nodes)-1]
		if ok, why := o.doc.CanWait(need, first); !ok {
			return errors.New(why)
		}
		if _, ok := o.doc.Node(first); ok && !o.doc.AddNeed(first, need) {
			s.app.emit("notice", Notice{Level: "info", Text: redundantNeedText(first, need, o.doc.Previous(first) == need)})
		}
		return nil
	})
}

// redundantNeedText says why dragging a link from need to step did nothing.
func redundantNeedText(step, need string, follows bool) string {
	if follows {
		return step + " follows " + need + " in the list already, so it needs no link."
	}
	return step + " already waits for " + need + "."
}

// AddNeed makes the selected step wait for step id, in addition to the step
// before it. Naming the step before it, or one it waits for already, does nothing.
func (s *FlowService) AddNeed(node, id string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.AddNeed(o.selected, id); return nil })
}

// RemoveNeed stops the selected step waiting for step id.
func (s *FlowService) RemoveNeed(node, id string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.RemoveNeed(o.selected, id); return nil })
}

// RepairNeeds fixes steps that wait for a step after them.
func (s *FlowService) RepairNeeds(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.RepairNeeds(); return nil })
}

// RouteFailure makes step go on at target when it fails (dragging from its Fail port to a step); an
// empty target puts the default back: the failure stops the flow. It names the step because the arrow
// being dragged or deleted is not necessarily the selected one.
func (s *FlowService) RouteFailure(node, step, target string) {
	_ = s.edit(node, func(o *openFlow) error {
		mode := vm.FailStop
		if target != "" {
			mode = vm.FailGoto
		}
		o.doc.EditNodeMerged(step+"/on_error", step, func(n *model.Node) { n.OnError = vm.FailRoute(mode, target) })
		return nil
	})
}

// SetArrow sets which outcomes of step `from` take the arrow into step `to`: "success", "failure", any named
// outcome of its request, or none (removed). Like Connect it names the steps, not the selection.
func (s *FlowService) SetArrow(node, from, to string, outcomes []string) error {
	return s.edit(node, func(o *openFlow) error { return o.doc.SetArrow(from, to, outcomes) })
}

// ConnectOutcome makes step `to` run when step `from` ends with the outcome (dragging from that outcome's
// port: "success", "failure" or a name).
func (s *FlowService) ConnectOutcome(node, from, outcome, to string) error {
	return s.edit(node, func(o *openFlow) error { return o.doc.ConnectOutcome(from, to, outcome) })
}

// AddStepOnOutcome adds a step of type typ that runs when step `from` ends with the outcome ("success",
// "failure" or a name), selects it and returns its id. It goes right after `from`; the step that followed
// `from` by itself keeps waiting for `from`, not for the new step, so the main line is not changed.
func (s *FlowService) AddStepOnOutcome(node, typ, from, outcome string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		d := o.doc
		list, index, ok := d.Locate(from)
		if !ok {
			return fmt.Errorf("no step %s", from)
		}
		// It goes after the steps that already hang from `from`, so each new one is stacked under the last.
		at, stacked := index+1, false
		for after := d.NodesAt(list); at < len(after) && outcome != model.OutcomeSuccess && hangsFrom(after[at], from); at++ {
			stacked = true
		}
		var next string
		if after := d.NodesAt(list); at < len(after) && outcome != model.OutcomeSuccess {
			if n := after[at]; len(n.Needs)+len(n.AfterFailureOf)+len(n.AfterOutcome) == 0 {
				next = n.ID // it follows `from` only by being next: it would follow the new step instead
			}
		}
		id = d.Insert(model.NodeType(typ), list, at, initialStep(model.NodeType(typ), d.NodesAt(list), at))
		o.selected = id
		if outcome != model.OutcomeSuccess {
			if next != "" {
				d.SetNeeds(next, []string{from})
			}
			if err := d.ConnectOutcome(from, id, outcome); err != nil {
				return err
			}
			if u, found := d.Diagram().UnitOf(id); found && !stacked {
				d.MakeRoom(u.X, u.W+canvasGap) // the steps placed by hand further right move over for it
			}
		}
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// canvasGap is the room between two cards, which a step made room for takes as well.
const canvasGap = 60

// hangsFrom says whether n only runs on an outcome of step `from`: arrows after a failure or a named outcome of
// it, and none on success.
func hangsFrom(n model.Node, from string) bool {
	if len(n.Needs) > 0 {
		return false
	}
	if slices.Contains(n.AfterFailureOf, from) {
		return true
	}
	return slices.ContainsFunc(n.AfterOutcome, func(e string) bool { id, _, _ := strings.Cut(e, ":"); return id == from })
}

// SetFailRoute sets what the selected step does when it fails.
func (s *FlowService) SetFailRoute(node, mode, target string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.doc.EditNodeMerged(o.selected+"/on_error", o.selected, func(n *model.Node) {
			n.OnError = vm.FailRoute(vm.FailMode(mode), target)
		})
		return nil
	})
}

// SetAttach draws the selected step with the request or subflow step target
// ("" detaches it). Only the picture changes; the run order is the list order.
func (s *FlowService) SetAttach(node, target string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.doc.EditNodeMerged(o.selected+"/attach", o.selected, func(n *model.Node) { n.Attach = target })
		return nil
	})
}

// SetAttachAt says where around its request the selected attached step is drawn:
// "above" or "below" it in a stack, "" beside it. Only the picture changes.
func (s *FlowService) SetAttachAt(node, side string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.SetAttachAt(o.selected, side); return nil })
}

// AddAttached adds a step of type typ right before or after the selected request
// or subflow step and draws it with that step beside it. It returns the new
// step's id.
func (s *FlowService) AddAttached(node, typ string, after bool) (string, error) {
	return s.addAttached(node, typ, after, "")
}

// AddAttachedAt is AddAttached for a step drawn in the stack "above" the request
// (it runs right before it) or "below" it (right after).
func (s *FlowService) AddAttachedAt(node, typ, side string) (string, error) {
	return s.addAttached(node, typ, side == "below", side)
}

func (s *FlowService) addAttached(node, typ string, after bool, side string) (string, error) {
	var id string
	err := s.edit(node, func(o *openFlow) error {
		req, ok := o.doc.Node(o.selected)
		if !ok || (req.Type != "request" && req.Type != "subflow") {
			return fmt.Errorf("select a request or subflow step first")
		}
		list, at, _ := o.doc.Locate(req.ID)
		if after {
			at++
		}
		id = o.doc.Insert(model.NodeType(typ), list, at, func(n *model.Node) {
			n.Attach = req.ID
			if side == "above" || side == "below" {
				n.AttachAt = side
			}
		})
		o.selected = id
		s.app.emit("flow", s.view(node, o))
		return nil
	})
	return id, err
}

// MoveAttachedBy swaps the action id with its neighbour in the block it is
// drawn in: delta -1 moves it one place up (left), +1 one place down. The
// list is the run order, so this changes when the action runs, too. At the
// edge of the block it does nothing.
func (s *FlowService) MoveAttachedBy(node, id string, delta int) {
	_ = s.edit(node, func(o *openFlow) error {
		block, ok := o.doc.Diagram().UnitOf(id)
		if !ok || block.Kind != canvas.KindRequest || block.Nodes[block.Core] == id { // the request itself is not an action of its block
			return nil
		}
		pos := slices.Index(block.Nodes, id)
		next := pos + delta
		if pos < 0 || next < 0 || next >= len(block.Nodes) {
			return nil
		}
		list, at, _ := o.doc.Locate(block.Nodes[next])
		if delta > 0 {
			at++
		}
		moving, _ := o.doc.Node(id)
		return o.doc.MoveAttached(id, list, at, block.Nodes[block.Core], moving.AttachAt)
	})
}

// WireTargetView says whether a wire may end on a step, and why not.
type WireTargetView struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
}

// WireTargets lists, for every step, whether a wire from step `from` may end there: kind is "wait" for an arrow (a
// port dragged to a step) and "data" for a value wire. The canvas calls it when a drag starts, to dim the steps that
// would be refused and say why on hover; Connect, ConnectOutcome and ConnectData still refuse the same drops.
func (s *FlowService) WireTargets(node, from, kind string) []WireTargetView {
	out := []WireTargetView{}
	s.with(node, func(d *vm.FlowDoc) {
		for _, t := range d.WireTargets(from, kind) {
			out = append(out, WireTargetView{ID: t.ID, OK: t.OK, Reason: t.Reason})
		}
	})
	return out
}
