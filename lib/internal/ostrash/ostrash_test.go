// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package ostrash

import (
	"os"
	"path/filepath"
	"testing"
)

// Before: n/a (new). The copy a move falls back to across disks had no test, and it wrote through paths built while walking.
func TestCopyTree_Given_a_folder_with_a_subfolder_a_file_and_a_link_Then_the_copy_has_all_of_them(t *testing.T) {
	src, dst := filepath.Join(t.TempDir(), "src"), filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(filepath.Join(src, "sub", "deeper"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "a.txt"), []byte("hello"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(src, "sub", "link")); err != nil {
		t.Fatal(err)
	}

	if err := copyTree(src, dst); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(dst, "sub", "a.txt"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("file %q, %v", got, err)
	}
	if to, err := os.Readlink(filepath.Join(dst, "sub", "link")); err != nil || to != "a.txt" {
		t.Fatalf("link %q, %v", to, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "sub", "deeper")); err != nil || !st.IsDir() {
		t.Fatalf("subfolder %v, %v", st, err)
	}
}

func TestCopyTree_Given_one_file_Then_it_is_copied_to_the_named_path(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "one.txt"), filepath.Join(dir, "copy.txt")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := copyTree(src, dst); err != nil {
		t.Fatal(err)
	}

	if got, err := os.ReadFile(dst); err != nil || string(got) != "x" {
		t.Fatalf("copy %q, %v", got, err)
	}
}

func TestCopyTree_Given_a_destination_that_exists_Then_it_does_not_replace_a_file_in_it(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "a"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := copyTree(src, dst); err == nil {
		t.Fatal("expected an error: the file is there already")
	}

	if got, _ := os.ReadFile(filepath.Join(dst, "a")); string(got) != "old" {
		t.Fatalf("the old file was replaced: %q", got)
	}
}
