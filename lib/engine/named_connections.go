// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"

	"github.com/githugt/flowi/lib/model"
)

// connections are the named services a request of collection c can use: the collection's own, then the workspace's.
func (r *runner) connections(c model.Collection) []model.Connection {
	out := slices.Clone(c.Manifest.Connections)
	if r.deps.Connections != nil {
		out = append(out, r.deps.Connections()...)
	}
	return out
}

// connectionAuth is the authentication the connection v uses signs in with: "" when v uses none (it names none, or its
// address no longer starts with the connection's), or the connection names no authentication. The address itself is
// never changed here: a request means what its file says.
func connectionAuth(conns []model.Connection, v model.RequestVersion) string {
	for _, c := range conns {
		if v.LinkedTo(c) {
			return c.Auth
		}
	}
	return ""
}
