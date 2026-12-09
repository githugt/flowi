// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/examples/demoserver"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uithread"
)

// A try-out request made from a curl command, sent, and then read back from disk as a later session would: against a
// real workspace, which the fake backend cannot stand in for (it does not add the draft to its tree, or save).
func TestJournal_integration_Given_a_draft_made_from_curl_When_sent_Then_this_and_a_later_session_list_it(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(demoserver.Handler(demoserver.Options{Password: "demo"}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	environ := []string{"FLOWI_CONFIG_DIR=" + filepath.Join(dir, "config"), "FLOWI_VAULT_KEY=test-only"}
	paths, err := settings.DiscoverPaths(environ)
	if err != nil {
		t.Fatal(err)
	}
	open := func() (*bridge.App, *published) {
		ws, _, err := flowi.OpenWorkspace(context.Background(), flowi.WorkspaceOptions{Paths: paths, Environ: environ})
		if err != nil {
			t.Fatal(err)
		}
		events := &published{}
		app := bridge.NewApp(backend.New(ws, uithread.NewGuard(true)), bridge.NewInlineActor(), events.emit)
		app.Start(t.Context())
		return app, events
	}
	app, events := open()

	// Act
	if _, err := app.Workspace().NewScratchFrom("curl", "curl -H 'Accept: application/json' "+srv.URL+"/nothing-here"); err != nil {
		t.Fatal(err)
	}
	node, _ := events.last["open"].(string)
	if node == "" {
		t.Fatalf("nothing opened: %v", events.last["notice"])
	}
	app.Requests().Send(node, "")
	now := app.Welcome().Journal()
	later, _ := open()
	after := later.Welcome().Journal()

	// Assert
	for name, v := range map[string]bridge.JournalView{"this session": now, "a later one": after} {
		if len(v.Entries) != 1 {
			t.Fatalf("%s: %+v", name, v.Entries)
		}
		e := v.Entries[0]
		if e.Node != node || e.Verb != "GET" || e.Status != "404" || e.Level != "fail" || e.Where != "Drafts" || e.Day != "Today" {
			t.Errorf("%s: %+v", name, e)
		}
	}
}
