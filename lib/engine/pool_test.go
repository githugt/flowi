// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/lib/examples/demoserver"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/vault"
)

// connectionsOfRun runs the onboarding-check flow (a poll of several requests) against a demo server and returns how
// many connections the server accepted, with collectionSettings applied to the collection.
func connectionsOfRun(t *testing.T, collectionSettings model.Settings) int32 {
	t.Helper()
	var conns atomic.Int32
	srv := httptest.NewUnstartedServer(demoserver.Handler(demoserver.Options{Password: "pw"}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	f := newFixture(t)
	c := exampleCollection(t, srv.URL)
	for k, v := range collectionSettings {
		c.Manifest.Settings[k] = v
	}
	f.lookup.collections = []model.Collection{c}
	f.environ = []string{"FLOWI_SECRET_LOCAL_PASSWORD=pw"}
	f.vault = vault.New(vault.Options{File: filepath.Join(t.TempDir(), "v.enc"), WorkspaceID: wsID, Keys: &memKeys{}, Environ: f.environ})

	_, res := runFlow(testCtx(t), t, f.deps(), RunInput{Collection: c, Flow: flowByPath(t, c, "onboarding-check"), Env: "local"})

	if res.Status != StatusPassed {
		t.Fatalf("result %+v", res)
	}
	return conns.Load()
}

func TestRunFlow_Given_default_settings_When_a_flow_sends_several_requests_Then_they_share_a_connection(t *testing.T) {
	// Before: each request step built its own client, so a flow of N requests made N connections.
	got := connectionsOfRun(t, nil)

	if got != 1 {
		t.Fatalf("connections = %d, want 1 for the whole run", got)
	}
}

func TestRunFlow_Given_reuse_turned_off_When_a_flow_sends_several_requests_Then_each_starts_cold(t *testing.T) {
	// The cold-connection view: http.reuse_connections: false times every request from a fresh connection.
	got := connectionsOfRun(t, model.Settings{"http.reuse_connections": false})

	if got < 3 {
		t.Fatalf("connections = %d, want one per request (at least 3)", got)
	}
}

func TestBaseOptions_Given_a_flow_run_and_a_send_When_options_are_built_Then_only_the_run_has_a_pool(t *testing.T) {
	// A send has one request, so it starts cold; a flow run shares its transports unless the setting says otherwise.
	cfg := newConfig(settings.Resolve(settings.Schema()))
	run := &runner{pool: &httpx.Pool{}}
	send := &runner{}
	cold := cfg
	cold.reuse = false

	if run.baseOptions(cfg, nil, "").Pool == nil {
		t.Error("a flow run has no pool")
	}
	if send.baseOptions(cfg, nil, "").Pool != nil {
		t.Error("a send has a pool")
	}
	if run.baseOptions(cold, nil, "").Pool != nil {
		t.Error("reuse off still has a pool")
	}
}

func TestBaseOptions_Given_a_send_pool_When_options_are_built_Then_sends_use_it_unless_fresh_connections_is_on(t *testing.T) {
	// Before: a send never had a pool, so every send paid DNS, TCP and TLS again.
	shared := &httpx.Pool{}
	cfg := newConfig(settings.Resolve(settings.Schema()))
	fresh := cfg
	fresh.fresh = true
	send := &runner{deps: Deps{SendPool: shared}}
	run := &runner{deps: Deps{SendPool: shared}, pool: &httpx.Pool{}}
	coldRun := cfg
	coldRun.reuse = false

	if send.baseOptions(cfg, nil, "").Pool != shared {
		t.Error("a send does not use the shared pool")
	}
	if send.baseOptions(fresh, nil, "").Pool != nil {
		t.Error("http.fresh_connections still pools a send")
	}
	if got := run.baseOptions(cfg, nil, "").Pool; got == nil || got == shared {
		t.Error("a flow run does not keep its own pool")
	}
	if run.baseOptions(coldRun, nil, "").Pool != nil {
		t.Error("a flow run with reuse off falls back to the shared pool")
	}
}

// connectionsOfSends makes n standalone sends to one server through deps (reset runs between the second and third)
// and returns the connections the server accepted.
func connectionsOfSends(t *testing.T, n int, configure func(*fixture, *Deps), between func(*Deps)) int32 {
	t.Helper()
	var conns atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	f := newFixture(t)
	r := f.addRequest("pooled", model.RequestVersion{Method: "GET", URL: srv.URL})
	d := f.deps()
	configure(f, &d)
	for i := range n {
		if i == 2 && between != nil {
			between(&d)
		}
		s := StartSend(testCtx(t), d, f.input(r))
		for range s.Events() {
		}
		if res := s.Wait(); res.Record == nil || res.Err != nil {
			t.Fatalf("send %d: %+v", i, res)
		}
	}
	return conns.Load()
}

func TestStartSend_Given_a_send_pool_When_sends_go_to_one_host_Then_they_share_a_connection_until_it_is_reset(t *testing.T) {
	pool := &httpx.Pool{}
	t.Cleanup(pool.Close)

	got := connectionsOfSends(t, 4, func(_ *fixture, d *Deps) { d.SendPool = pool }, func(*Deps) { pool.Reset() })

	// Two connections: one before the reset (settings changed), one after it.
	if got != 2 {
		t.Fatalf("connections = %d, want 2 (shared, then rebuilt after the reset)", got)
	}
}

func TestStartSend_Given_no_send_pool_When_sends_go_to_one_host_Then_each_starts_cold(t *testing.T) {
	got := connectionsOfSends(t, 3, func(*fixture, *Deps) {}, nil)

	if got != 3 {
		t.Fatalf("connections = %d, want 3", got)
	}
}

func TestStartSend_Given_fresh_connections_When_sends_go_to_one_host_Then_each_starts_cold(t *testing.T) {
	pool := &httpx.Pool{}
	t.Cleanup(pool.Close)

	got := connectionsOfSends(t, 3, func(f *fixture, d *Deps) {
		d.SendPool = pool
		f.lookup.user = model.Settings{"http.fresh_connections": true}
	}, nil)

	if got != 3 {
		t.Fatalf("connections = %d, want 3 (the pool is off)", got)
	}
}

func TestRunFlow_Given_run_keep_one_When_a_flow_runs_twice_Then_one_report_is_left(t *testing.T) {
	// Before: every run's report stayed for ever.
	srv := httptest.NewServer(demoserver.Handler(demoserver.Options{Password: "pw"}))
	t.Cleanup(srv.Close)
	f := newFixture(t)
	c := exampleCollection(t, srv.URL)
	c.Manifest.Settings["run.keep"] = int64(1)
	f.lookup.collections = []model.Collection{c}
	f.environ = []string{"FLOWI_SECRET_LOCAL_PASSWORD=pw"}
	f.vault = vault.New(vault.Options{File: filepath.Join(t.TempDir(), "v.enc"), WorkspaceID: wsID, Keys: &memKeys{}, Environ: f.environ})
	in := RunInput{Collection: c, Flow: flowByPath(t, c, "onboarding-check"), Env: "local"}

	_, first := runFlow(testCtx(t), t, f.deps(), in)
	_, second := runFlow(testCtx(t), t, f.deps(), in)

	files, err := filepath.Glob(filepath.Join(filepath.Dir(second.ReportFile), "*.json"))
	if err != nil || len(files) != 1 || files[0] != second.ReportFile {
		t.Fatalf("reports left %v (first %s, second %s), err %v", files, first.ReportFile, second.ReportFile, err)
	}
}
