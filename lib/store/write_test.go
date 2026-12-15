// SPDX-License-Identifier: Apache-2.0

package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func readFile(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestApply_Given_old_content_changed_When_applied_Then_nothing_is_written(t *testing.T) {
	// Before: Old was never compared, so a concurrent edit was overwritten.
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.yaml"), filepath.Join(dir, "b.yaml")
	for _, f := range []string{a, b} {
		if err := os.WriteFile(f, []byte("disk\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	err := Apply([]FileChange{
		{File: a, Old: []byte("disk\n"), New: []byte("new a\n")},
		{File: b, Old: []byte("stale\n"), New: []byte("new b\n")},
	})

	if !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("err = %v, want ErrChangedOnDisk", err)
	}
	if got := readFile(t, a); got != "disk\n" {
		t.Errorf("a.yaml = %q, want it untouched", got)
	}
	if got := readFile(t, b); got != "disk\n" {
		t.Errorf("b.yaml = %q, want it untouched", got)
	}
	assertNoTempFiles(t, dir)
}

func TestApply_Given_matching_old_When_applied_Then_files_are_replaced_and_keep_mode(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.yaml")
	if err := os.WriteFile(a, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(dir, "sub", "fresh.yaml")

	err := Apply([]FileChange{
		{File: a, Old: []byte("one\n"), New: []byte("two\n")},
		{File: fresh, New: []byte("fresh\n")},
	})

	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, a); got != "two\n" {
		t.Errorf("a.yaml = %q", got)
	}
	if got := readFile(t, fresh); got != "fresh\n" {
		t.Errorf("fresh.yaml = %q", got)
	}
	if info, _ := os.Stat(a); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 { // Windows has no such modes
		t.Errorf("mode = %v, want 0600 kept", info.Mode().Perm())
	}
}

func TestApply_Given_old_set_for_missing_file_When_applied_Then_it_conflicts(t *testing.T) {
	file := filepath.Join(t.TempDir(), "gone.yaml")

	err := Apply([]FileChange{{File: file, Old: []byte("was here\n"), New: []byte("x\n")}})

	if !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("err = %v, want ErrChangedOnDisk", err)
	}
}

func TestApply_Given_a_later_rename_fails_When_applied_Then_earlier_files_are_restored(t *testing.T) {
	// Before: the first file stayed replaced while the second failed, leaving a half-applied change.
	dir := t.TempDir()
	a := filepath.Join(dir, "a.yaml")
	if err := os.WriteFile(a, []byte("old a\n"), 0o644); err != nil { //nolint:gosec // test file
		t.Fatal(err)
	}
	fresh := filepath.Join(dir, "fresh.yaml")
	blocked := filepath.Join(dir, "blocked")                                    // a non-empty directory cannot be replaced by a file
	if err := os.MkdirAll(filepath.Join(blocked, "inner"), 0o755); err != nil { //nolint:gosec // test dir
		t.Fatal(err)
	}

	err := Apply([]FileChange{
		{File: a, New: []byte("new a\n")},
		{File: fresh, New: []byte("fresh\n")},
		{File: blocked, New: []byte("x\n")},
	})

	if err == nil {
		t.Fatal("want an error")
	}
	if got := readFile(t, a); got != "old a\n" {
		t.Errorf("a.yaml = %q, want it restored", got)
	}
	if _, statErr := os.Stat(fresh); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("fresh.yaml should have been removed again, stat err = %v", statErr)
	}
	assertNoTempFiles(t, dir)
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(dir, ".flowi-*"))
	if len(matches) > 0 {
		t.Errorf("temporary files left behind: %v", matches)
	}
}
