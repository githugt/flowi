// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// RunnerBackend is running flows. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type RunnerBackend interface {
	RunFlow(ctx context.Context, t flowi.FlowTarget, o flowi.RunOptions) (Running, error)
	// TryFlow runs a flow that has no file, for real, and leaves nothing of it behind: no flow, no saved run, no activity.
	TryFlow(ctx context.Context, collection model.ID, draft model.Flow, o flowi.RunOptions) (Running, error)
	// LoadFlow runs the saved flow under load (virtual users, turn after turn) and answers when the test is over.
	LoadFlow(ctx context.Context, t flowi.FlowTarget, o flowi.LoadOptions) (flowi.LoadResult, error)
}
