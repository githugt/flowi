// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.SavedRunsBackend = (*Workspace)(nil)

func (b *Workspace) FlowRunDetail(t flowi.FlowTarget, id string) (flowi.RunDetail, error) {
	b.guard.Check("FlowRunDetail")
	return b.w().FlowRunDetail(t, id)
}

func (b *Workspace) FlowRunSteps(t flowi.FlowTarget, id string) (flowi.RunSteps, error) {
	b.guard.Check("FlowRunSteps")
	return b.w().FlowRunSteps(t, id)
}

func (b *Workspace) DeleteFlowRun(t flowi.FlowTarget, id string) error {
	b.guard.Check("DeleteFlowRun")
	return b.w().DeleteFlowRun(t, id)
}

func (b *Workspace) ClearFlowRuns(t flowi.FlowTarget) (int, error) {
	b.guard.Check("ClearFlowRuns")
	return b.w().ClearFlowRuns(t)
}

func (b *Workspace) FlowRuns(t flowi.FlowTarget, limit int) []flowi.RunSummary {
	b.guard.Check("FlowRuns")
	return b.w().FlowRuns(t, limit)
}
