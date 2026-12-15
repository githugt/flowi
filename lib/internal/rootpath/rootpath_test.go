// SPDX-License-Identifier: Apache-2.0

package rootpath

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolve_should_keep_paths_inside_the_root_even_through_symlinks(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "col")
	outside := filepath.Join(base, "secret.txt")
	mustWrite(t, filepath.Join(root, "data", "ok.csv"), "a")
	mustWrite(t, outside, "s")
	if err := os.Symlink(outside, filepath.Join(root, "data", "link.csv")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	cases := map[string]struct {
		path    string
		outside bool
	}{
		"relative inside":  {"data/ok.csv", false},
		"absolute inside":  {filepath.Join(root, "data", "ok.csv"), false},
		"missing inside":   {"data/new.csv", false},
		"climbs out":       {"../secret.txt", true},
		"absolute outside": {outside, true},
		// Before: a lexical check passed this link, which reads a file outside the collection.
		"symlink out": {"data/link.csv", true},
	}
	for name, c := range cases {
		_, err := Resolve(root, c.path)

		if got := errors.Is(err, ErrOutside); got != c.outside {
			t.Errorf("%s: outside=%v, want %v (err %v)", name, got, c.outside, err)
		}
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
