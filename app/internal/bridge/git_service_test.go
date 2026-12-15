// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"os"
	"path/filepath"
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
