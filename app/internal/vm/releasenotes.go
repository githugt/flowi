// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"

	"github.com/githugt/flowi/lib/changelog"
)

// ReleaseNote is one thing an upgrade brought. Kind is "new", "improved" or "fixed".
type ReleaseNote struct {
	Version, Kind, Scope, Text string
}

// NotesOf are the changelog entries of the releases as separate notes, newest release first. Documentation entries are
// left out: they change nothing in the app.
func NotesOf(releases []changelog.Release) []ReleaseNote {
	var out []ReleaseNote
	for _, r := range releases {
		for _, s := range r.Sections {
			if s.Title == "Documentation" {
				continue
			}
			for _, e := range s.Entries {
				n := ReleaseNote{Version: r.Version, Kind: noteKind(s.Title), Text: e}
				if scope, text, ok := strings.Cut(e, ":** "); ok && strings.HasPrefix(scope, "**") {
					n.Scope, n.Text = strings.TrimPrefix(scope, "**"), text
				}
				out = append(out, n)
			}
		}
	}
	return out
}

func noteKind(section string) string {
	switch section {
	case "Features":
		return "new"
	case "Bug Fixes":
		return "fixed"
	}
	return "improved"
}
