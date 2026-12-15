// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"

	"github.com/githugt/flowi/app/internal/vm"
)

// Select chooses the step shown in the inspector ("" for the flow itself).
func (s *FlowService) Select(node, step string) {
	s.app.actor.Do(func() {
		if o, ok := s.docs[node]; ok {
			o.selected, o.also = step, nil
			s.app.emit("flow", s.view(node, o))
		}
	})
}

// TargetOf is the tree node id of the request or flow a step calls, or "" when it calls neither: what "Open request"
// opens.
func (s *FlowService) TargetOf(node, step string) string {
	var id string
	s.app.actor.Do(func() {
		if o, ok := s.docs[node]; ok {
			id = o.doc.TargetOf(step)
		}
	})
	return id
}

// ToggleSelect adds a step to the selection, or takes it out (shift-click).
func (s *FlowService) ToggleSelect(node, step string) {
	s.app.actor.Do(func() {
		o, ok := s.docs[node]
		if !ok {
			return
		}
		sel := o.selection()
		if i := slices.Index(sel, step); i >= 0 {
			sel = slices.Delete(sel, i, i+1)
		} else {
			sel = append(sel, step)
		}
		o.selected, o.also = "", nil
		if n := len(sel); n > 0 {
			o.selected, o.also = sel[n-1], sel[:n-1]
		}
		s.app.emit("flow", s.view(node, o))
	})
}

// DeleteSelected removes every selected step.
func (s *FlowService) DeleteSelected(node string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.doc.Delete(o.selection()...)
		return nil
	})
}

// DeleteImpactView is what deleting some steps would take with it.
type DeleteImpactView struct {
	Steps  int      `json:"steps"`  // steps that go, the ones inside a container included
	ReadBy []string `json:"readBy"` // other steps whose templates or tests read their results
}

// DeleteImpact says what deleting the steps would take with it, for the question before the Delete key acts.
func (s *FlowService) DeleteImpact(node string, ids []string) DeleteImpactView {
	v := DeleteImpactView{ReadBy: []string{}}
	s.with(node, func(d *vm.FlowDoc) {
		gone, readBy := d.DeleteImpact(ids...)
		v.Steps = gone
		v.ReadBy = append(v.ReadBy, readBy...)
	})
	return v
}
