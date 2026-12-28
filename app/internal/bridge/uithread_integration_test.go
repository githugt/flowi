// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uithread"
)

// Before: opening a request read the settings and the overlays, and colouring its URL read the kept names, on the UI
// goroutine; the app logged "library call … on the UI goroutine". With a real actor and a guard that panics on such a
// call, opening and colouring must not panic.
func TestRequestService_integration_Given_a_strict_UI_guard_When_a_request_is_opened_and_its_URL_coloured_Then_no_library_call_runs_on_the_UI_goroutine(t *testing.T) {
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
	guard := uithread.NewGuard(true) // panics on a library call on the UI goroutine
	actor := bridge.NewActor(t.Context())
	actor.MarkGuard(guard)
	panics := make(chan any, 8)
	actor.OnPanic = func(r any) { panics <- r }
	app := bridge.NewApp(backend.New(ws, guard), actor, (&published{}).emit)
	app.Start(t.Context())
	if _, err := app.Workspace().NewScratchFrom("url", "https://api.test/orders/{{order_id}}"); err != nil {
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
	_, openErr := app.Requests().Open(node)
	url := app.Requests().URLSpans(node, "https://api.test/orders/{{order_id}}")
	tmpl := app.Requests().TemplateSpans(node, "Bearer {{token}}")
	app.Requests().Close(node)
	app.Welcome().Home() // the tab's own reads, posted by the worker, have run once this returns

	// Assert
	select {
	case r := <-panics:
		t.Fatalf("a call on the UI goroutine: %v", r)
	default:
	}
	if openErr != nil || len(url) == 0 || len(tmpl) == 0 {
		t.Fatal(fmt.Sprint("open ", openErr, " url ", url, " template ", tmpl))
	}
}

// Before: the recorder's view asked the library for the APIs the saved requests call and for the serve defaults while it
// was built on the UI goroutine; the app logged "library call ServeDefaults on the UI goroutine" at every recorder update.
func TestRecorderService_integration_Given_a_strict_UI_guard_When_the_recorder_is_read_Then_no_library_call_runs_on_the_UI_goroutine(t *testing.T) {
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

	// Act
	v := app.Recorder().State()
	app.Recorder().SetForm(v.Form) // an update after which the view is built again from what was read

	// Assert
	select {
	case r := <-panics:
		t.Fatalf("a call on the UI goroutine: %v", r)
	default:
	}
	if v.State != "idle" || v.Upstreams == nil {
		t.Errorf("view = %+v", v)
	}
}
