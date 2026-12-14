// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.RunnerBackend = (*Workspace)(nil)

func (b *Workspace) TryFlow(ctx context.Context, collection model.ID, draft model.Flow, o flowi.RunOptions) (vm.Running, error) {
	b.guard.Check("TryFlow")
	r, err := b.w().Flows().Try(ctx, collection, draft, o)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (b *Workspace) RunFlow(ctx context.Context, t flowi.FlowTarget, o flowi.RunOptions) (vm.Running, error) {
	b.guard.Check("RunFlow")
	r, err := b.w().Flows().Run(ctx, t, o)
	if err != nil {
		return nil, err
	}
	return r, nil
}
