// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"errors"
	"slices"

	flowi "github.com/githugt/flowi/lib"
)

// The calls of vm.SavedRunsBackend, over the state in Backend.

// FlowRunDetail returns the entry of RunDetails for the run id.
func (f *Backend) FlowRunDetail(_ flowi.FlowTarget, id string) (flowi.RunDetail, error) {
	f.record("FlowRunDetail " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	d, ok := f.RunDetails[id]
	if !ok {
		return flowi.RunDetail{}, errors.New("no run " + id)
	}
	return d, nil
}

// FlowRunSteps returns the entry of RunStepList for the run id.
func (f *Backend) FlowRunSteps(_ flowi.FlowTarget, id string) (flowi.RunSteps, error) {
	f.record("FlowRunSteps " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	s, ok := f.RunStepList[id]
	if !ok {
		return flowi.RunSteps{}, errors.New("no run " + id)
	}
	return s, nil
}

// DeleteFlowRun takes the run id out of RunList.
func (f *Backend) DeleteFlowRun(_ flowi.FlowTarget, id string) error {
	f.record("DeleteFlowRun " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.RunList = slices.DeleteFunc(f.RunList, func(r flowi.RunSummary) bool { return r.ID == id })
	return f.NewErr
}

// ClearFlowRuns empties RunList and says how many it held.
func (f *Backend) ClearFlowRuns(flowi.FlowTarget) (int, error) {
	f.record("ClearFlowRuns")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := len(f.RunList)
	f.RunList = nil
	return n, f.NewErr
}

// FlowRuns returns RunList.
func (f *Backend) FlowRuns(flowi.FlowTarget, int) []flowi.RunSummary {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.RunList)
}
