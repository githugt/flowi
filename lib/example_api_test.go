// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/workspace"
)

func TestOpenExample_should_open_a_collection_that_logs_in_against_its_own_demo_server(t *testing.T) {
	// Before: the example collection and the demo API were embedded but only tests used them, so a new user saw an empty app.
	w, e := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)

	ex, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}
	target, err := w.Requests().Find("auth/login", string(ex.Collection))
	if err != nil {
		t.Fatal(err)
	}
	s, err := w.Sending().Send(t.Context(), target, SendOptions{Env: ex.Env, With: map[string]string{"email": "ada@example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	res := s.Wait()

	if res.Status != engine.StatusPassed || res.Record == nil || res.Record.Status != http.StatusOK {
		t.Fatalf("status %s diags %v record %+v", res.Status, res.Diags, res.Record)
	}
	if !strings.HasPrefix(ex.ServerURL, "http://127.0.0.1:") {
		t.Fatalf("the demo server must listen on the loopback address: %s", ex.ServerURL)
	}
	if _, err := os.Stat(filepath.Join(e.home, "config", "workspaces", workspace.DefaultName, "vault.enc")); err == nil {
		t.Fatal("opening the example made a vault: the demo password must not need one")
	}
}

func TestOpenExample_Given_it_is_open_Then_a_second_call_returns_the_same_and_close_removes_it(t *testing.T) {
	w, _ := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)
	first, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}

	again, err := w.Examples().Open()
	count := len(w.Collections().List())
	dir := w.example.dir
	w.Examples().Close()

	if err != nil || again != first || count != 1 {
		t.Fatalf("again %+v (%v), first %+v, collections %d", again, err, first, count)
	}
	if len(w.Collections().List()) != 0 {
		t.Fatalf("collections left: %d", len(w.Collections().List()))
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the example's folder is still there")
	}
	if resp, err := http.Get(first.ServerURL + "/v1/config"); err == nil { //nolint:noctx // proving the server is gone
		resp.Body.Close()
		t.Fatal("the demo server still answers")
	}
}

func TestOpenExample_should_point_the_demo_environment_at_the_new_port_each_time_and_not_mount_anything(t *testing.T) {
	w, e := tokenWorkspace(t)
	first, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}
	w.Examples().Close()
	second, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Examples().Close)

	var base string
	for _, env := range w.Environments().List() {
		if env.Name == ExampleEnvironment {
			for _, v := range env.Vars {
				if v.Name == "base_url" {
					base = v.Value
				}
			}
		}
	}
	reopened := e.open(t)

	if base != second.ServerURL || first.ServerURL == "" {
		t.Fatalf("env base_url %q, second server %q", base, second.ServerURL)
	}
	if len(reopened.Collections().List()) != 0 {
		t.Fatalf("the example was mounted into the workspace file: %d collections", len(reopened.Collections().List()))
	}
}

// Before: nothing called Examples.Close, so the demo server and the temporary folder outlived the workspace.
func TestWorkspaceClose_Given_the_example_is_open_Then_server_and_folder_are_gone(t *testing.T) {
	w, _ := tokenWorkspace(t)
	ex, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}
	dir := w.example.dir

	closeErr := w.Close()
	again := w.Close()

	if closeErr != nil || again != nil {
		t.Fatalf("close %v, again %v", closeErr, again)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the example's folder is still there")
	}
	if resp, err := http.Get(ex.ServerURL + "/v1/config"); err == nil { //nolint:noctx // proving the server is gone
		resp.Body.Close()
		t.Fatal("the demo server still answers")
	}
}

// Before: Examples.Open overwrote w.example when the collection had been unmounted, so the old demo server kept
// listening and its folder stayed.
func TestOpenExample_Given_the_old_example_was_unmounted_Then_its_server_and_folder_are_released(t *testing.T) {
	w, _ := tokenWorkspace(t)
	t.Cleanup(func() { _ = w.Close() })
	first, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}
	oldDir := w.example.dir
	w.mu.Lock()
	w.collections = nil // unmounted behind the example's back
	w.mu.Unlock()

	second, err := w.Examples().Open()

	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldDir); err == nil {
		t.Fatal("the first example's folder is still there")
	}
	if resp, err := http.Get(first.ServerURL + "/v1/config"); err == nil { //nolint:noctx // proving the server is gone
		resp.Body.Close()
		t.Fatal("the first demo server still answers")
	}
	if first.ServerURL == second.ServerURL {
		t.Fatalf("same server %s", first.ServerURL)
	}
}

func TestOpenExample_Given_the_example_is_open_Then_it_has_a_notebook_that_runs_against_the_demo_server(t *testing.T) {
	// Before: the example had requests and flows but no notebook, so a new user had no page to see a notebook working.
	// Its blocks are a request, one that uses what it left, a flow and a GraphQL request.
	w, _ := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)
	ex, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}

	list, err := w.Notebooks().List(ex.Collection)
	if err != nil || len(list) != 1 || list[0].Name != "first-login" || list[0].Blocks != 4 || list[0].Problems != 0 {
		t.Fatalf("notebooks %+v, err %v", list, err)
	}
	run, err := w.Notebooks().Run(t.Context(), ex.Collection, "first-login", NotebookRunOptions{Env: ex.Env})

	if err != nil || run.Passed != 4 || run.Failed != 0 {
		t.Fatalf("passed %d failed %d err %v results %+v", run.Passed, run.Failed, err, run.Results)
	}
}
