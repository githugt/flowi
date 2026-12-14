// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"slices"

	flowi "github.com/githugt/flowi/lib"
)

// The calls of vm.CookieJarBackend, over the state in Backend.

func (f *Backend) ClearCookies(collection string) error {
	f.record("ClearCookies " + collection)
	return nil
}

func (f *Backend) Cookies(collection string) ([]flowi.CookieInfo, error) {
	f.record("Cookies " + collection)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.CookieJar), f.CookiesErr
}

func (f *Backend) DeleteCookie(_, key string) error {
	f.record("DeleteCookie " + key)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.CookieJar = slices.DeleteFunc(f.CookieJar, func(c flowi.CookieInfo) bool { return c.Key == key })
	return nil
}
