// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"

	"github.com/githugt/flowi/lib/model"
)

// ConnectionUses names the request versions of the collections that use connection conn: they carry its name and their
// address still starts with its ("path" or "path (version)"). A collection's own connection hides a workspace one of the
// same name from that collection, so the workspace's list leaves that collection out. own is the collection the
// connection belongs to ("" for a workspace connection).
func ConnectionUses(collections []model.Collection, own model.ID, conn model.Connection) []string {
	var out []string
	for _, c := range collections {
		if own != "" && c.Manifest.ID != own {
			continue
		}
		if own == "" && slices.ContainsFunc(c.Manifest.Connections, func(x model.Connection) bool { return x.Name == conn.Name }) {
			continue
		}
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				if !v.LinkedTo(conn) {
					continue
				}
				use := r.Path
				if len(r.Versions) > 1 {
					use += " (" + v.Label + ")"
				}
				if own == "" {
					use = c.Manifest.Name + ": " + use
				}
				out = append(out, use)
			}
		}
	}
	return out
}

// ConnectionChoices are the connections a request of collection c can start its address with: the collection's own, then
// the workspace's that it does not shadow.
func ConnectionChoices(c model.Collection, workspace []model.Connection) []model.Connection {
	out := slices.Clone(c.Manifest.Connections)
	for _, w := range workspace {
		if !slices.ContainsFunc(out, func(x model.Connection) bool { return x.Name == w.Name }) {
			out = append(out, w)
		}
	}
	return out
}

// FindConnection is the connection called name that a request of collection c uses: the collection's own, else the
// workspace's.
func FindConnection(c model.Collection, workspace []model.Connection, name string) (model.Connection, bool) {
	for _, x := range ConnectionChoices(c, workspace) {
		if x.Name == name {
			return x, true
		}
	}
	return model.Connection{}, false
}
