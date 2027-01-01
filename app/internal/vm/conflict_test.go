// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

const conflicted = "name: a\n<<<<<<< HEAD\nurl: mine\n=======\nurl: theirs\n>>>>>>> feature\nend: 1\n"

// Before: a file with git's conflict markers was a dead end: the app said "Fix the file in a text editor".
func TestResolveConflict_Given_one_hunk_When_keeping_mine_Then_only_my_lines_stay(t *testing.T) {
	got, err := vm.ResolveConflict(conflicted, vm.KeepMine)

	if err != nil || got != "name: a\nurl: mine\nend: 1\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveConflict_Given_one_hunk_When_keeping_theirs_Then_only_their_lines_stay(t *testing.T) {
	got, err := vm.ResolveConflict(conflicted, vm.KeepTheirs)

	if err != nil || got != "name: a\nurl: theirs\nend: 1\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestResolveConflict_Given_a_diff3_hunk_When_resolved_Then_the_ancestor_goes_too(t *testing.T) {
	text := "<<<<<<< HEAD\nm\n||||||| base\nb\n=======\nt\n>>>>>>> x\n"

	mine, _ := vm.ResolveConflict(text, vm.KeepMine)
	theirs, _ := vm.ResolveConflict(text, vm.KeepTheirs)

	if mine != "m\n" || theirs != "t\n" {
		t.Fatalf("mine %q theirs %q", mine, theirs)
	}
}

func TestResolveConflict_Given_two_hunks_and_crlf_When_resolved_Then_both_are_taken_and_endings_kept(t *testing.T) {
	text := "a\r\n<<<<<<< HEAD\r\nm1\r\n=======\r\nt1\r\n>>>>>>> x\r\nb\r\n<<<<<<< HEAD\r\nm2\r\n=======\r\nt2\r\n>>>>>>> x\r\n"

	got, err := vm.ResolveConflict(text, vm.KeepTheirs)

	if err != nil || got != "a\r\nt1\r\nb\r\nt2\r\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	if n, _ := vm.CountConflicts(text); n != 2 {
		t.Fatalf("hunks = %d", n)
	}
}

func TestResolveConflict_Given_markers_that_do_not_balance_When_resolved_Then_it_refuses(t *testing.T) {
	for name, text := range map[string]string{
		"no end":      "<<<<<<< HEAD\nm\n=======\nt\n",
		"no start":    "m\n=======\nt\n>>>>>>> x\n",
		"nested":      "<<<<<<< a\n<<<<<<< b\n=======\n>>>>>>> b\n=======\n>>>>>>> a\n",
		"no conflict": "just: text\n",
	} {
		if _, err := vm.ResolveConflict(text, vm.KeepMine); err == nil {
			t.Errorf("%s: resolved", name)
		}
	}
	if _, err := vm.ResolveConflict("a\n=======\nb\n", vm.KeepMine); err == nil || errors.Is(err, vm.ErrConflictNotSimple) {
		t.Errorf("a lone ======= is text, not a marker: %v", err)
	}
}

func TestAddGitignore_Given_a_repository_When_added_twice_Then_the_line_is_there_once(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "api")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("bin"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, first, err1 := vm.AddGitignore(sub, vm.GitignoreExamples)
	_, second, err2 := vm.AddGitignore(sub, vm.GitignoreExamples)

	data, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err1 != nil || err2 != nil || !first || second || string(data) != "bin\n*.examples/\n" {
		t.Fatalf("first %v second %v data %q errs %v %v", first, second, data, err1, err2)
	}
}

func TestAddGitignore_Given_no_repository_When_added_Then_it_says_so(t *testing.T) {
	if _, _, err := vm.AddGitignore(t.TempDir(), vm.GitignoreExamples); err == nil {
		t.Fatal("wrote a .gitignore outside a repository")
	}
}

func TestInstallMergeDriver_Given_a_runner_When_installed_Then_it_writes_the_attributes_and_the_two_config_keys(t *testing.T) {
	root := t.TempDir()
	var calls []string
	run := func(_ context.Context, dir string, args ...string) ([]byte, error) {
		calls = append(calls, dir+"|"+strings.Join(args, " "))
		return nil, nil
	}

	added, err := vm.InstallMergeDriver(t.Context(), run, root)

	data, _ := os.ReadFile(filepath.Join(root, ".gitattributes"))
	if err != nil || !added || string(data) != "*.arazzo.yaml merge=flowi\n" {
		t.Fatalf("added %v err %v data %q", added, err, data)
	}
	want := []string{root + "|config --local merge.flowi.name Flowi flow files", root + "|config --local merge.flowi.driver flowi merge-driver run %O %A %B %P"}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls %q", calls)
	}
}

func TestMergeDriverInstalled_Given_the_attributes_and_the_config_Then_it_is_installed(t *testing.T) {
	root := t.TempDir()
	run := func(context.Context, string, ...string) ([]byte, error) {
		return []byte("flowi merge-driver run\n"), nil
	}
	none := func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("exit 1") }
	if vm.MergeDriverInstalled(t.Context(), run, root) {
		t.Fatal("installed with no attributes line")
	}
	if err := os.WriteFile(filepath.Join(root, ".gitattributes"), []byte(vm.MergeAttributesLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !vm.MergeDriverInstalled(t.Context(), run, root) || vm.MergeDriverInstalled(t.Context(), none, root) {
		t.Fatal("the config decides once the line is there")
	}
}

// Before: the line was added to whatever .gitattributes led to, and a link there copied that file into the repository.
func TestInstallMergeDriver_Given_gitattributes_linked_out_of_the_collection_Then_it_is_refused(t *testing.T) {
	root := t.TempDir()
	mine := filepath.Join(t.TempDir(), "mine.txt")
	if err := os.WriteFile(mine, []byte("private\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "flowi.yaml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mine, filepath.Join(root, ".gitattributes")); err != nil {
		t.Skip("symlinks are not available here:", err)
	}
	ran := 0
	run := func(context.Context, string, ...string) ([]byte, error) { ran++; return nil, nil }

	_, err := vm.InstallMergeDriver(context.Background(), run, root)

	got, _ := os.ReadFile(mine)
	if err == nil || string(got) != "private\n" || ran != 0 {
		t.Fatalf("err %v, outside %q, git ran %d times", err, got, ran)
	}
}
