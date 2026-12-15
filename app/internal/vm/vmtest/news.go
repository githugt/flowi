// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"

	"github.com/githugt/flowi/lib/announce"
)

// The calls of vm.NewsBackend, over the state in Backend.

func (f *Backend) Announcements(context.Context, bool) (announce.Result, error) {
	f.record("Announcements")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.News, f.NewsErr
}
