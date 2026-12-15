// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uithread"
)

// Before: the tree's menu, the delete question and the move question asked the library what runs the rows (it reads every flow)
// inside the UI goroutine's function, and the app logged "library call Callers on the UI goroutine". With a real actor and a
// guard that panics on such a call, asking must not panic.
func TestWorkspaceService_integration_Given_a_strict_UI_guard_When_a_menu_and_the_delete_and_move_questions_are_asked_Then_no_library_call_runs_on_the_UI_goroutine(t *testing.T) {
	// Arrange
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
	guard := uithread.NewGuard(true)
	actor := bridge.NewActor(t.Context())
	actor.MarkGuard(guard)
	panics := make(chan any, 8)
	actor.OnPanic = func(r any) { panics <- r }
	app := bridge.NewApp(backend.New(ws, guard), actor, (&published{}).emit)
	app.Start(t.Context())
	if _, err := app.Workspace().NewScratchFrom("url", "https://api.test/orders"); err != nil {
		t.Fatal(err)
	}
	node := ""
	for deadline := time.Now().Add(5 * time.Second); node == "" && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if drafts := app.Welcome().Home().Drafts; len(drafts) > 0 {
			node = drafts[0].Node
		}
	}
	if node == "" {
		t.Fatal("the draft did not show up")
	}

	// Act
	menu := app.Workspace().Menu([]string{node})
	question := app.Workspace().DeleteQuestion([]string{node})
	move := app.Workspace().MoveQuestion([]string{node}, node)
	app.Welcome().Home() // what the actor was posted has run once this returns

	// Assert
	select {
	case r := <-panics:
		t.Fatalf("a call on the UI goroutine: %v", r)
	default:
	}
	hasDelete := false
	for _, e := range menu {
		hasDelete = hasDelete || e.Action == "delete"
	}
	if !hasDelete {
		t.Fatalf("the menu has no Delete, so the test asked nothing: %+v", menu)
	}
	_, _ = question, move
}
