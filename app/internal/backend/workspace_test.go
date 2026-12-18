// SPDX-License-Identifier: AGPL-3.0-or-later

package backend_test

import (
	"errors"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/workspace"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/uithread"
)

func TestWorkspace_Given_call_on_ui_goroutine_in_debug_Then_panics_before_the_library(t *testing.T) {
	guard := uithread.NewGuard(true)
	guard.Mark()
	b := backend.New(nil, guard) // a nil workspace would panic differently if reached

	defer func() {
		p := recover()
		msg, _ := p.(string)
		if msg == "" || msg[:9] != "uithread:" {
			t.Fatalf("recovered %v, want the uithread guard", p)
		}
	}()
	b.Validate()
}

func openTempWorkspace(t *testing.T) (*flowi.Workspace, settings.Paths) {
	t.Helper()
	paths := settings.Paths{ConfigDir: t.TempDir()}
	ws, _, err := flowi.OpenWorkspace(t.Context(), flowi.WorkspaceOptions{Paths: paths, Home: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	return ws, paths
}

// Before: the app read the whole workspace before it made its window; its calls now wait for it instead.
func TestWorkspace_Given_a_workspace_still_opening_When_a_call_is_made_Then_it_waits_and_answers_from_the_workspace(t *testing.T) {
	ws, _ := openTempWorkspace(t)
	opening := backend.NewOpening("")
	b := backend.NewOver(opening, uithread.NewGuard(false))
	answered := make(chan []model.Collection)

	go func() { answered <- b.Collections() }()
	select {
	case <-answered:
		t.Fatal("answered before the workspace was open")
	case <-time.After(20 * time.Millisecond):
	}
	opening.Run(func() (*flowi.Workspace, diag.List, error) { return ws, nil, nil })

	if got := <-answered; len(got) != len(ws.Collections().List()) {
		t.Fatalf("answered %d collections, the workspace has %d", len(got), len(ws.Collections().List()))
	}
}

func TestWorkspace_Given_a_workspace_still_opening_Then_its_name_and_session_folder_are_known_without_waiting(t *testing.T) {
	ws, paths := openTempWorkspace(t)
	opening := backend.NewOpening(backend.SessionDirOf(paths, workspace.DefaultName))
	b := backend.NewOver(opening, uithread.NewGuard(false))

	dir, name := b.SessionDir(), b.WorkspaceName()
	opening.Run(func() (*flowi.Workspace, diag.List, error) { return ws, nil, nil })

	if dir != ws.Drafts().SessionDir() || name != "" || b.WorkspaceName() != ws.Model().Name {
		t.Fatalf("session dir %q (workspace says %q), name before %q, after %q", dir, ws.Drafts().SessionDir(), name, b.WorkspaceName())
	}
}

func TestOpening_Given_a_failed_open_Then_the_optional_parts_answer_with_an_error(t *testing.T) {
	opening := backend.NewOpening("")
	opening.Run(func() (*flowi.Workspace, diag.List, error) { return nil, nil, errors.New("no disk") })

	renameErr := opening.Rename("x")
	_, _, err := opening.Result()

	if renameErr == nil || err == nil || opening.Folder() != "" {
		t.Fatalf("rename %v, result %v, folder %q", renameErr, err, opening.Folder())
	}
}
