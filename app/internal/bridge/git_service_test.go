// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

const conflictText = "name: signup\n<<<<<<< HEAD\nurl: mine\n=======\nurl: theirs\n>>>>>>> feature\n"

// brokenFixture mounts a collection in a temp folder (inside a made-up git repository) with one flow file that holds
// conflict markers.
func brokenFixture(t *testing.T) (app *bridge.App, node, file, root string) {
	t.Helper()
	root = t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(root, "flows", "signup.arazzo.yaml")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(conflictText), 0o644); err != nil {
		t.Fatal(err)
	}
	c := vmtest.SampleCollection()
	c.Root = root
	c.Broken = []model.BrokenFile{{File: file, Path: "signup", Kind: "flow", Code: "FLW-FILE-003", Message: "unresolved git merge conflict (line 2)"}}
	app = bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	n, ok := findNode(app.Workspace().Tree().Roots, "broken")
	if !ok {
		t.Fatalf("no broken row in %+v", app.Workspace().Tree().Roots)
	}
	return app, n.ID, file, root
}

// Before: a conflicted file could only be fixed in a text editor, by hand, with nothing in the window to help.
func TestGitService_Conflict_Given_a_conflicted_flow_When_asked_Then_it_offers_keeping_a_side_and_the_driver(t *testing.T) {
	app, node, _, _ := brokenFixture(t)

	v, err := app.Git().Conflict(node)

	if err != nil {
		t.Fatal(err)
	}
	if !v.Conflicted || !v.CanKeep || v.Hunks != 1 || !v.Flow || !v.Driver.InRepo || v.Driver.Installed {
		t.Fatalf("view = %+v", v)
	}
}

func TestGitService_Keep_Given_a_conflicted_file_When_mine_is_kept_Then_the_file_holds_my_side_only(t *testing.T) {
	app, node, file, _ := brokenFixture(t)

	err := app.Git().Keep(node, "mine")

	data, _ := os.ReadFile(file)
	if err != nil || string(data) != "name: signup\nurl: mine\n" {
		t.Fatalf("err %v data %q", err, data)
	}
	if _, statErr := os.Stat(file + ".flowi-tmp"); statErr == nil {
		t.Fatal("left the temporary file behind")
	}
}

func TestGitService_Keep_Given_markers_that_are_not_plain_When_kept_Then_the_file_is_untouched(t *testing.T) {
	app, node, file, _ := brokenFixture(t)
	odd := "<<<<<<< a\nx\n"
	if err := os.WriteFile(file, []byte(odd), 0o644); err != nil {
		t.Fatal(err)
	}

	err := app.Git().Keep(node, "theirs")

	data, _ := os.ReadFile(file)
	if err == nil || string(data) != odd {
		t.Fatalf("err %v data %q", err, data)
	}
}

func TestGitService_OpenInEditor_Given_an_opener_When_asked_Then_it_opens_the_file(t *testing.T) {
	app, node, file, _ := brokenFixture(t)
	var opened string
	app.SetPickers(bridge.Pickers{OpenFile: func(p string) error { opened = p; return nil }})

	err := app.Git().OpenInEditor(node)

	if err != nil || opened != file {
		t.Fatalf("err %v opened %q", err, opened)
	}
}

func TestGitService_OpenInEditor_Given_no_opener_When_asked_Then_it_says_so_in_words(t *testing.T) {
	app, node, _, _ := brokenFixture(t)

	err := app.Git().OpenInEditor(node)

	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("err = %v", err)
	}
}

func TestGitService_AddToGitignore_Given_a_collection_in_a_repository_When_added_Then_the_line_is_in_gitignore(t *testing.T) {
	app, _, _, root := brokenFixture(t)

	msg, err := app.Git().AddToGitignore("C1")

	data, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil || !strings.Contains(msg, "*.examples/") || string(data) != "*.examples/\n" {
		t.Fatalf("msg %q err %v data %q", msg, err, data)
	}
}

func TestGitService_Conflict_Given_a_row_that_is_not_broken_When_asked_Then_it_is_refused(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")

	if _, err := app.Git().Conflict(flow.ID); err == nil {
		t.Fatal("a flow row is not an unreadable file")
	}
}

// The driver is the flowi tool: without it on the path git would fail every merge of a flow, so nothing is installed.
func TestGitService_InstallMergeDriver_Given_the_cli_is_not_on_the_path_Then_it_says_how_to_get_it_and_changes_nothing(t *testing.T) {
	app, node, _, root := brokenFixture(t)
	t.Setenv("PATH", t.TempDir())

	msg, err := app.Git().InstallMergeDriver(node)

	if err == nil || !strings.Contains(err.Error(), "not on this machine's path") || !strings.Contains(err.Error(), "go install") {
		t.Fatalf("msg %q err %v", msg, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".gitattributes")); statErr == nil {
		t.Fatal(".gitattributes was written although the driver cannot run")
	}
}

func TestGitService_InstallMergeDriver_Given_a_collection_outside_any_repository_Then_it_is_refused(t *testing.T) {
	app, node, _, root := brokenFixture(t)
	if err := os.Remove(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}

	_, err := app.Git().InstallMergeDriver(node)

	if err == nil || !strings.Contains(err.Error(), "not in a git repository") {
		t.Fatalf("err %v", err)
	}
}

func TestGitService_InstallMergeDriver_Given_a_row_that_is_not_broken_Then_it_is_refused(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")

	if _, err := app.Git().InstallMergeDriver(flow.ID); err == nil {
		t.Fatal("a flow row has no repository to install a driver in")
	}
}

func TestGitService_InstallMergeDriver_Given_a_repository_and_the_cli_Then_it_is_configured_and_the_attributes_line_added_once(t *testing.T) {
	// Arrange
	tool, err := exec.LookPath("git")
	if err != nil {
		t.Skip("the git program is not installed")
	}
	app, node, _, root := brokenFixture(t)
	if err := os.Remove(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), tool, "init", "-q", root).CombinedOutput(); err != nil { //nolint:gosec // a throw-away repository in the test's folder
		t.Fatalf("init: %v: %s", err, out)
	}
	bin := t.TempDir()
	// Before: always a shell script named "flowi", which Windows does not find: there a program is known by its ending.
	name, body := "flowi", "#!/bin/sh\n"
	if runtime.GOOS == "windows" {
		name, body = "flowi.bat", "@echo off\r\n"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil { //nolint:gosec // a stand-in for the tool on the path
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+filepath.Dir(tool))

	// Act
	msg, err := app.Git().InstallMergeDriver(node)
	again, err2 := app.Git().InstallMergeDriver(node)

	// Assert
	attrs, _ := os.ReadFile(filepath.Join(root, ".gitattributes"))
	driver, _ := exec.CommandContext(t.Context(), tool, "-C", root, "config", "--local", "merge.flowi.driver").Output() //nolint:gosec // reads the throw-away repository
	if err != nil || err2 != nil {
		t.Fatalf("err %v / %v", err, err2)
	}
	if !strings.Contains(msg, "Commit") || !strings.Contains(string(attrs), "merge=flowi") || len(driver) == 0 {
		t.Fatalf("msg %q attrs %q driver %q", msg, attrs, driver)
	}
	if strings.Contains(again, "Commit") || strings.Count(string(attrs), "merge=flowi") != 1 {
		t.Fatalf("the second install %q duplicated the attributes line:\n%s", again, attrs)
	}
}

// Before: the new text went through a file with a fixed name, so a cloned collection that held a link of that name had
// the text written wherever the link led.
func TestGitService_Keep_Given_a_link_where_the_temporary_file_was_When_kept_Then_nothing_is_written_through_it(t *testing.T) {
	app, node, file, _ := brokenFixture(t)
	mine := filepath.Join(t.TempDir(), "mine.txt")
	if err := os.WriteFile(mine, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mine, file+".flowi-tmp"); err != nil {
		t.Skip("symlinks are not available here:", err)
	}

	err := app.Git().Keep(node, "mine")

	got, _ := os.ReadFile(mine)
	kept, _ := os.ReadFile(file)
	if err != nil || string(got) != "untouched" || string(kept) != "name: signup\nurl: mine\n" {
		t.Fatalf("err %v, outside %q, file %q", err, got, kept)
	}
}
