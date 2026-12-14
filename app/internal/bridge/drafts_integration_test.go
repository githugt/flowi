// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"path/filepath"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uithread"
)

// emptyWorkspace is a real workspace in a temporary folder, with an app on it.
func emptyWorkspace(t *testing.T) (*bridge.App, *published, *flowi.Workspace) {
	t.Helper()
	dir := t.TempDir()
	environ := []string{"FLOWI_CONFIG_DIR=" + filepath.Join(dir, "config"), "FLOWI_VAULT_KEY=test-only"}
	paths, err := settings.DiscoverPaths(environ)
	if err != nil {
		t.Fatal(err)
	}
	ws, _, err := flowi.OpenWorkspace(context.Background(), flowi.WorkspaceOptions{Paths: paths, Environ: environ})
	if err != nil {
		t.Fatal(err)
	}
	events := &published{}
	app := bridge.NewApp(backend.New(ws, uithread.NewGuard(true)), bridge.NewInlineActor(), events.emit)
	app.Start(t.Context())
	return app, events, ws
}

func TestWorkspaceService_SaveDrafts_integration_Given_two_unsaved_drafts_Then_they_are_kept_with_their_addresses(t *testing.T) {
	// Arrange
	app, events, ws := emptyWorkspace(t)
	for _, url := range []string{"https://api.test/orders", "https://api.test/orders"} {
		if _, err := app.Workspace().NewScratchFrom("url", url); err != nil {
			t.Fatal(err)
		}
	}
	listed := app.Welcome().Home().Drafts
	if len(listed) != 2 || listed[0].Title != "api.test/orders" || listed[0].Verb != "GET" || app.Welcome().Home().Collections != 0 {
		t.Fatalf("drafts %+v", listed)
	}
	row := app.Workspace().NewPlaceCollection("Shop")
	if row == "" {
		t.Fatalf("no collection: %v", events.last["notice"])
	}

	// Act: the window stores what is typed, closes the tabs, then saves
	if !app.Requests().Keep([]string{listed[0].Node, listed[1].Node}) {
		t.Fatal("the edits were not stored")
	}
	app.Requests().Close(listed[0].Node)
	app.Requests().Close(listed[1].Node)
	app.Workspace().SaveDrafts([]string{listed[0].Node, listed[1].Node}, row)

	// Assert
	home := app.Welcome().Home()
	if len(home.Drafts) != 0 || home.Collections != 1 || home.Requests != 2 {
		t.Fatalf("home %+v, notice %v", home, events.last["notice"])
	}
	var paths []string
	for _, c := range ws.Collections().List() {
		if c.Manifest.Name != "Shop" {
			continue
		}
		for _, r := range c.Requests {
			paths = append(paths, r.Path)
			if r.Edit != nil || r.Versions[0].URL != "https://api.test/orders" {
				t.Errorf("%s: edit %v, saved address %q", r.Path, r.Edit, r.Versions[0].URL)
			}
			if r.Name == "untitled" || r.Name == "untitled-2" {
				t.Errorf("%s is still called %q", r.Path, r.Name)
			}
		}
	}
	if len(paths) != 2 || paths[0] == paths[1] {
		t.Fatalf("paths %v", paths)
	}
}

func TestWorkspaceService_SaveDrafts_integration_Given_the_drafts_themselves_as_the_place_Then_nothing_moves(t *testing.T) {
	app, events, _ := emptyWorkspace(t)
	if _, err := app.Workspace().NewScratchFrom("url", "https://api.test/orders"); err != nil {
		t.Fatal(err)
	}
	draft := app.Welcome().Home().Drafts[0]
	drafts := app.Workspace().Tree().Roots[0].ID

	app.Workspace().SaveDrafts([]string{draft.Node}, drafts)

	if got := app.Welcome().Home().Drafts; len(got) != 1 {
		t.Fatalf("drafts %+v", got)
	}
	if notice, _ := events.last["notice"].(bridge.Notice); notice.Level != "error" {
		t.Errorf("notice %+v", notice)
	}
}
