// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/workspace"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
	"github.com/githugt/flowi/lib/model"
)

// listApp is an app whose open workspace is `open`, among the workspaces of a temporary config folder.
func listApp(t *testing.T, environ ...string) (*bridge.App, settings.Paths, *int) {
	t.Helper()
	paths := settings.Paths{ConfigDir: t.TempDir()}
	cat := flowi.NewWorkspaces(paths)
	open, err := cat.Create("Open one")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cat.Use(open.Name); err != nil {
		t.Fatal(err)
	}
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	file := &fakeWorkspaceFile{b: b, folder: workspace.Dir(paths, open.Name)}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithWorkspaceFile(file), bridge.WithWorkspaces(bridge.WorkspaceList{Catalog: cat, Environ: environ}))
	quits := 0
	app.SetQuit(func() { quits++ })
	app.Start(t.Context())
	return app, paths, &quits
}

func TestWorkspaceList_Given_workspaces_Then_the_open_one_is_first_and_marked(t *testing.T) {
	app, _, _ := listApp(t)
	if _, err := app.WorkspaceList().Create("Other"); err != nil {
		t.Fatal(err)
	}

	got, err := app.WorkspaceList().List()

	if err != nil || len(got) != 2 || !got[0].Open || got[0].Display != "Open one" || got[1].Open {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestWorkspaceList_Switch_Given_another_workspace_Then_it_is_chosen_and_the_app_quits_to_start_again(t *testing.T) {
	// Before: the window had one workspace and no way to open another.
	app, _, quits := listApp(t)
	other, _ := app.WorkspaceList().Create("Other")

	err := app.WorkspaceList().Switch(other.Name)

	if err != nil || *quits != 1 || !app.Relaunching() {
		t.Fatalf("err %v, quits %d, relaunching %v", err, *quits, app.Relaunching())
	}
	list, _ := app.WorkspaceList().List()
	for _, w := range list {
		if w.Next != (w.Name == other.Name) {
			t.Fatalf("next is %+v", list)
		}
	}
}

func TestWorkspaceList_Switch_Given_the_open_workspace_Then_nothing_happens(t *testing.T) {
	app, _, quits := listApp(t)

	if err := app.WorkspaceList().Switch("Open one"); err != nil || *quits != 0 || app.Relaunching() {
		t.Fatalf("err %v, quits %d", err, *quits)
	}
}

func TestWorkspaceList_Switch_Given_FLOWI_WORKSPACE_is_set_Then_it_says_so_and_changes_nothing(t *testing.T) {
	app, _, quits := listApp(t, "FLOWI_WORKSPACE=Open one")
	other, _ := app.WorkspaceList().Create("Other")

	err := app.WorkspaceList().Switch(other.Name)

	if err == nil || *quits != 0 || app.Relaunching() {
		t.Fatalf("err %v, quits %d", err, *quits)
	}
}

func TestWorkspaceList_Remove_Given_the_open_workspace_Then_it_is_refused(t *testing.T) {
	app, paths, _ := listApp(t)

	_, err := app.WorkspaceList().Remove("Open one", true)

	if !errors.Is(err, flowi.ErrWorkspaceInUse) {
		t.Fatalf("got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(workspace.Dir(paths, "open-one"), "workspace.yaml")); statErr != nil {
		t.Fatalf("the open workspace was touched: %v", statErr)
	}
}

func TestWorkspaceList_Remove_Given_no_files_Then_the_workspace_is_put_away_and_can_come_back(t *testing.T) {
	app, paths, _ := listApp(t)
	other, _ := app.WorkspaceList().Create("Other")

	res, err := app.WorkspaceList().Remove(other.Name, false)
	listed, _ := app.WorkspaceList().List()
	restoreErr := app.WorkspaceList().Restore(other.Name)

	if err != nil || res.Files || res.Display != "Other" {
		t.Fatalf("got %+v, %v", res, err)
	}
	if _, statErr := os.Stat(workspace.Dir(paths, other.Name)); statErr != nil {
		t.Fatalf("the folder was removed: %v", statErr)
	}
	hidden := 0
	for _, w := range listed {
		if w.Hidden {
			hidden++
		}
	}
	if hidden != 1 || restoreErr != nil {
		t.Fatalf("hidden %d, restore %v", hidden, restoreErr)
	}
}

func TestWorkspaceList_Rename_Given_the_open_workspace_Then_it_goes_through_the_workspace_file_and_keeps_names_apart(t *testing.T) {
	app, _, _ := listApp(t)
	other, _ := app.WorkspaceList().Create("Other")

	clash := app.WorkspaceList().Rename("Open one", "other")
	ok := app.WorkspaceList().Rename("Open one", "Renamed")
	elsewhere := app.WorkspaceList().Rename(other.Name, "Elsewhere")

	if !errors.Is(clash, flowi.ErrWorkspaceNameTaken) || ok != nil || elsewhere != nil {
		t.Fatalf("clash %v, ok %v, elsewhere %v", clash, ok, elsewhere)
	}
}

func TestWorkspaceList_SetAvatar_Given_the_open_and_another_workspace_Then_each_is_changed_the_right_way_and_listed(t *testing.T) {
	// Before: the character came only from the folder's name, and a person could not choose one.
	app, _, _ := listApp(t)
	other, _ := app.WorkspaceList().Create("Other")

	open := app.WorkspaceList().SetAvatar("Open one", "wizard")
	elsewhere := app.WorkspaceList().SetAvatar(other.Name, "frog")
	bad := app.WorkspaceList().SetAvatar(other.Name, "No Good")
	got, err := app.WorkspaceList().List()

	if open != nil || elsewhere != nil || !errors.Is(bad, workspace.ErrBadAvatar) || err != nil {
		t.Fatalf("open %v, elsewhere %v, bad %v, list %v", open, elsewhere, bad, err)
	}
	if got[1].Avatar != "frog" {
		t.Fatalf("the other workspace's character is %q, want frog (list %+v)", got[1].Avatar, got)
	}
}
