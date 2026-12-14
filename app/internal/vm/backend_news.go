// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	"github.com/githugt/flowi/lib/announce"
)

// NewsBackend is the announcements feed. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type NewsBackend interface {
	Announcements(ctx context.Context, refresh bool) (announce.Result, error)
}
