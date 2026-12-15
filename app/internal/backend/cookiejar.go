// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.CookieJarBackend = (*Workspace)(nil)

func (b *Workspace) ClearCookies(collection string) error {
	b.guard.Check("ClearCookies")
	return b.w().Sending().ClearCookies(collection)
}

func (b *Workspace) Cookies(collection string) ([]flowi.CookieInfo, error) {
	b.guard.Check("Cookies")
	return b.w().Sending().Cookies(collection)
}

func (b *Workspace) DeleteCookie(collection, key string) error {
	b.guard.Check("DeleteCookie")
	return b.w().Sending().DeleteCookie(collection, key)
}
