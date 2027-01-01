// SPDX-License-Identifier: Apache-2.0

package rootpath

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/diag"
)

func TestWritable_Given_links_in_a_collection_Then_only_what_stays_inside_it_passes(t *testing.T) {
	// Before: n/a, the check is new. A save or a delete followed any link a cloned collection held.
	base := t.TempDir()
	col, other := filepath.Join(base, "col"), filepath.Join(base, "other")
	mustWrite(t, filepath.Join(col, "flowi.yaml"), "")
	mustWrite(t, filepath.Join(col, "shared", "a.yaml"), "")
	mustWrite(t, filepath.Join(other, "flowi.yaml"), "")
	mustWrite(t, filepath.Join(other, "requests", "theirs.yaml"), "")
	for link, to := range map[string]string{
		"inward":   filepath.Join(col, "shared"),
		"neighbor": other,
		"one.yaml": filepath.Join(other, "requests", "theirs.yaml"),
	} {
		if err := os.Symlink(to, filepath.Join(col, link)); err != nil {
			t.Skip("symlinks are not available here:", err)
		}
	}
	cases := map[string]struct {
		path              string
		writable, removal bool
	}{
		"a file of the collection":          {"col/shared/a.yaml", true, true},
		"a new file":                        {"col/new/b.yaml", true, true},
		"through a link that stays inside":  {"col/inward/a.yaml", true, true},
		"into another collection by a link": {"col/neighbor/requests/theirs.yaml", false, false},
		"a new file through such a link":    {"col/neighbor/new.yaml", false, false},
		// The link may be removed, but nothing may be written through it.
		"a file that is a link outward": {"col/one.yaml", false, true},
		"a file in no collection":       {"loose.yaml", true, true},
	}
	for name, c := range cases {
		path := filepath.Join(base, filepath.FromSlash(c.path))

		wrote, removed := Writable(path), Removable(path)

		if (wrote == nil) != c.writable || (removed == nil) != c.removal {
			t.Errorf("%s: write %v, remove %v", name, wrote, removed)
		}
		var refusal *diag.ListError
		if wrote != nil && (!errors.As(wrote, &refusal) || refusal.List[0].Code != diag.CodeWriteLinkedOutside) {
			t.Errorf("%s: not refused as a link: %v", name, wrote)
		}
	}
}
