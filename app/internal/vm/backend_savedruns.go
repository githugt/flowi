// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
)

// SavedRunsBackend is the saved runs of a flow. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type SavedRunsBackend interface {
	// FlowRuns lists the saved runs of a flow, newest first.
	FlowRuns(t flowi.FlowTarget, limit int) []flowi.RunSummary
	// FlowRunSteps reads a saved run step by step, for its list and timeline.
	FlowRunSteps(t flowi.FlowTarget, id string) (flowi.RunSteps, error)
	// DeleteFlowRun deletes one saved run of a flow; ClearFlowRuns deletes all of them and says how many files went.
	DeleteFlowRun(t flowi.FlowTarget, id string) error
	ClearFlowRuns(t flowi.FlowTarget) (int, error)
	// FlowRunDetail reads what one saved run did at each node and the variables it ended with.
	FlowRunDetail(t flowi.FlowTarget, id string) (flowi.RunDetail, error)
}
