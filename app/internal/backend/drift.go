// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.DriftBackend = (*Workspace)(nil)

func (b *Workspace) LastAccess(t flowi.FlowTarget) (flowi.SavedAccess, bool) {
	b.guard.Check("LastAccess")
	return b.w().Flows().LastAccess(t)
}

func (b *Workspace) CheckAccess(ctx context.Context, t flowi.FlowTarget, o flowi.AccessOptions) (flowi.AccessReport, error) {
	b.guard.Check("CheckAccess")
	return b.w().Flows().CheckAccess(ctx, t, o)
}

func (b *Workspace) AcceptDrift(rep flowi.DriftReport, requests []string) ([]flowi.SchemaChange, error) {
	b.guard.Check("AcceptDrift")
	return b.w().Sending().AcceptDrift(rep, requests)
}

func (b *Workspace) CheckDrift(ctx context.Context, t flowi.FlowTarget, o flowi.DriftOptions) (flowi.DriftReport, error) {
	b.guard.Check("CheckDrift")
	return b.w().Sending().CheckDrift(ctx, t, o)
}

func (b *Workspace) CheckRequestDrift(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (flowi.DriftReport, error) {
	b.guard.Check("CheckRequestDrift")
	return b.w().Sending().CheckRequestDrift(ctx, t, o)
}
