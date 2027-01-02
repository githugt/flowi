// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/examples"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/workspace"
)

func TestOpenExample_should_open_a_collection_that_logs_in_against_its_own_demo_server(t *testing.T) {
	// Before: the example collection and the demo API were embedded but only tests used them, so a new user saw an empty app.
	// Before: the first send failed on the undefined name {{email}}: it is sent here with nothing filled in.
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
	s, err := w.Sending().Send(t.Context(), target, SendOptions{Env: ex.Env})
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
	if err != nil || len(list) != 4 || list[0].Name != "first-login" || list[0].Blocks != 4 || list[0].Problems != 0 {
		t.Fatalf("notebooks %+v, err %v", list, err)
	}
	run, err := w.Notebooks().Run(t.Context(), ex.Collection, "first-login", NotebookRunOptions{Env: ex.Env})

	if err != nil || run.Passed != 4 || run.Failed != 0 {
		t.Fatalf("passed %d failed %d err %v results %+v", run.Passed, run.Failed, err, run.Results)
	}
}

func TestOpenExample_Given_the_example_is_open_Then_a_notebook_of_requests_that_are_not_plain_http_runs_against_the_demo_server(t *testing.T) {
	// Before: the example had no request that is not plain HTTP except one GraphQL query, so the notebook pickers and blocks were
	// only ever tried with HTTP pills, and a GraphQL, gRPC or message request showed a grey REQ there without a test noticing.
	w, _ := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)
	ex, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}

	targets, err := w.Notebooks().Targets(ex.Collection)
	run, runErr := w.Notebooks().Run(t.Context(), ex.Collection, "other-protocols", NotebookRunOptions{Env: ex.Env})

	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{}
	for _, tg := range targets {
		if tg.Kind == "request" {
			kinds[tg.Path] = exampleKind(tg.Version)
		}
	}
	want := map[string]string{"graphql/echo": "graphql", "graphql/ticks": "subscription", "live/events": "sse", "live/socket": "ws",
		"data/people": "csv", "data/orders": "sqlite", "auth/login": "http"}
	for path, kind := range want {
		if kinds[path] != kind {
			t.Errorf("%s is %q, want %q", path, kinds[path], kind)
		}
	}
	if runErr != nil || run.Passed != 6 || run.Failed != 0 {
		t.Fatalf("passed %d failed %d err %v results %+v", run.Passed, run.Failed, runErr, run.Results)
	}
}

// Before: no page showed what a notebook can do beyond running blocks: numbering that restarts or carries on,
// callouts and the ways of writing text. This one does, and it has to keep running.
func TestOpenExample_Given_the_example_is_open_Then_the_tour_notebook_runs_and_its_numbering_restarts_and_carries_on(t *testing.T) {
	w, _ := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)
	ex, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}

	page, errRead := w.Notebooks().Read(ex.Collection, "tour")
	run, errRun := w.Notebooks().Run(t.Context(), ex.Collection, "tour", NotebookRunOptions{Env: ex.Env})

	if errRead != nil || errRun != nil {
		t.Fatal(errRead, errRun)
	}
	var numbers []int
	for _, b := range page.Blocks {
		numbers = append(numbers, b.Number)
	}
	if !slices.Equal(numbers, []int{1, 2, 1, 2, 10, 11}) {
		t.Errorf("numbers %v", numbers)
	}
	if run.Passed != 6 || run.Failed != 0 {
		t.Errorf("passed %d failed %d results %+v", run.Passed, run.Failed, run.Results)
	}
}

// exampleKind names what a request version is, for a test to read.
func exampleKind(v model.RequestVersion) string {
	switch {
	case v.Body.GraphQL != nil && v.IsSubscription():
		return "subscription"
	case v.Body.GraphQL != nil:
		return "graphql"
	case v.Async != nil:
		return v.Async.Protocol
	case v.File != nil:
		return v.File.Format
	case v.Dataset != nil:
		return v.Dataset.Driver
	case v.GRPC != nil:
		return "grpc"
	}
	return "http"
}

// Before: the "demo" environment held only the demo server's address, so the services notebook had nothing to connect to.
func TestOpenExample_Given_a_changed_server_address_When_the_example_is_opened_again_Then_it_is_kept(t *testing.T) {
	// Arrange
	w, _ := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)
	if _, err := w.Examples().Open(); err != nil {
		t.Fatal(err)
	}
	demo := func() model.Environment {
		envs := w.Environments().List()
		i := slices.IndexFunc(envs, func(e model.Environment) bool { return e.Name == ExampleEnvironment })
		return envs[i]
	}
	value := func(e model.Environment, name string) string {
		if i := slices.IndexFunc(e.Vars, func(v model.EnvVar) bool { return v.Name == name }); i >= 0 {
			return e.Vars[i].Value
		}
		return ""
	}
	first := demo()
	data, err := fs.ReadFile(examples.UserCreation(), "environments/local.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"postgres_url", "nats_url", "localstack_url"} {
		if got := value(first, name); got == "" || !strings.Contains(string(data), name+": "+got+"\n") {
			t.Errorf("%s is %q, which is not what the collection's local environment says", name, got)
		}
	}
	for i := range first.Vars {
		if first.Vars[i].Name == "nats_url" {
			first.Vars[i].Value = "nats://my-broker:4222"
		}
	}
	if err := w.Environments().Save(first, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	w.Examples().Close()

	// Act
	_, err = w.Examples().Open()

	// Assert
	if err != nil || value(demo(), "nats_url") != "nats://my-broker:4222" {
		t.Fatalf("%v nats_url %q", err, value(demo(), "nats_url"))
	}
}

// Before: the GraphQL echo of the example failed on the undefined name {{name}}.
func TestOpenExample_Given_nothing_filled_in_When_the_graphql_echo_is_sent_Then_it_passes(t *testing.T) {
	w, _ := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)
	ex, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}
	target, err := w.Requests().Find("graphql/echo", string(ex.Collection))
	if err != nil {
		t.Fatal(err)
	}

	s, err := w.Sending().Send(t.Context(), target, SendOptions{Env: ex.Env})
	if err != nil {
		t.Fatal(err)
	}
	res := s.Wait()

	if res.Status != engine.StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}
