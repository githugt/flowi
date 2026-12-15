// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
)

// CookieJarBackend is the cookie jar. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type CookieJarBackend interface {
	ClearCookies(collection string) error
	Cookies(collection string) ([]flowi.CookieInfo, error)
	DeleteCookie(collection, key string) error
}
