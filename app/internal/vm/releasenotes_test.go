// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/changelog"
)

// Before: what an upgrade brought was one block of Markdown.
func TestNotesOf_Given_a_release_with_sections_When_read_Then_each_entry_is_a_note_of_its_kind(t *testing.T) {
	releases := changelog.Parse("## [1.1.0] - 2026-12-22\n### Features\n- **flows:** a canvas\n### Bug Fixes\n- a crash\n### Performance\n- faster\n### Documentation\n- a page\n")

	got := NotesOf(releases)

	want := []ReleaseNote{{"1.1.0", "new", "flows", "a canvas"}, {"1.1.0", "fixed", "", "a crash"}, {"1.1.0", "improved", "", "faster"}}
	if !slices.Equal(got, want) {
		t.Errorf("NotesOf = %+v", got)
	}
}
