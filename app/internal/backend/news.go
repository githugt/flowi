// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	"github.com/githugt/flowi/lib/announce"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.NewsBackend = (*Workspace)(nil)

func (b *Workspace) Announcements(ctx context.Context, refresh bool) (announce.Result, error) {
	b.guard.Check("Announcements")
	return b.w().Maintenance().Announcements(ctx, refresh)
}
