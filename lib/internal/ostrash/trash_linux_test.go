// SPDX-License-Identifier: Apache-2.0

package ostrash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMove_Given_a_folder_Then_it_is_in_the_trash_with_a_trashinfo_that_says_where_it_was(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(t.TempDir(), "my workspace")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "a.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Move(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(data, "Trash", "files", "my workspace", "sub", "a.txt"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("contents: %q, %v", got, err)
	}
	info, err := os.ReadFile(filepath.Join(data, "Trash", "info", "my workspace.trashinfo"))
	if err != nil || !strings.Contains(string(info), "[Trash Info]\nPath="+strings.ReplaceAll(dir, " ", "%20")+"\n") || !strings.Contains(string(info), "DeletionDate=") {
		t.Fatalf("trashinfo: %q, %v", info, err)
	}
}

func TestMove_Given_a_name_already_in_the_trash_Then_the_new_one_gets_another_name(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	for range 2 {
		dir := filepath.Join(t.TempDir(), "ws")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := Move(dir); err != nil {
			t.Fatal(err)
		}
	}

	entries, _ := os.ReadDir(filepath.Join(data, "Trash", "files"))
	if len(entries) != 2 {
		t.Fatalf("got %d entries", len(entries))
	}
}

func TestMove_Given_a_path_that_does_not_exist_Then_it_is_an_error(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	if err := Move(filepath.Join(t.TempDir(), "nothing")); err == nil {
		t.Fatal("expected an error")
	}
}
