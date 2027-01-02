// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/secprobe"
)

func (b *Workspace) SecurityRequests(collection model.ID) []flowi.SecurityRequest {
	b.guard.Check("SecurityRequests")
	return b.w().Sending().SecurityRequests(collection)
}

func (b *Workspace) CheckSecurity(ctx context.Context, o flowi.SecurityOptions, request model.ID) (flowi.SecurityResult, error) {
	b.guard.Check("CheckSecurity")
	return b.w().Sending().CheckSecurity(ctx, o, request)
}

func (b *Workspace) KeepSecurityTest(f secprobe.Finding) (flowi.RequestTarget, error) {
	b.guard.Check("KeepSecurityTest")
	return b.w().Sending().KeepSecurityTest(f)
}
