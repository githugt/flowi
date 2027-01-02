// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
)

func loadWorkspace(t *testing.T, srv *httptest.Server) (*Workspace, FlowTarget) {
	t.Helper()
	w := newEnv(t).open(t)
	m, err := w.Collections().Init(t.TempDir(), "load", true)
	if err != nil {
		t.Fatal(err)
	}
	reqTarget, err := w.Requests().New(m.ID, "ping")
	if err != nil {
		t.Fatal(err)
	}
	r := requestOf(t, w, reqTarget)
	r.Versions = []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base_url}}/ping?who={{who}}"}}
	if err := w.Requests().Save(reqTarget, r, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	envFile, err := w.Environments().New("local")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range w.Environments().List() {
		if e.File == envFile {
			e.Vars = []model.EnvVar{{Name: "base_url", Value: srv.URL}}
			if err := w.Environments().Save(e, SaveOptions{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	target, err := w.Flows().New(m.ID, "load")
	if err != nil {
		t.Fatal(err)
	}
	_, flow, _ := w.flowFor(target)
	flow.Inputs = []model.Input{{Name: "who", Default: "nobody"}}
	flow.Nodes = []model.Node{{ID: "ping", Name: "Ping", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: r.ID, Path: "ping"}, With: []model.KeyValue{{Key: "who", Value: "{{inputs.who}}"}}}}}
	if err := w.Flows().Save(target, flow, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	return w, target
}

func TestLoad_Given_a_healthy_server_Then_users_run_turns_and_every_step_has_times(t *testing.T) {
	// Before: a flow could be run once, or exported to k6; there was no way to see how it behaves with many users.
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		time.Sleep(5 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	w, target := loadWorkspace(t, srv)
	th, err := ParseLoadThreshold("ping:p95<2s")
	if err != nil {
		t.Fatal(err)
	}
	var seen atomic.Int64

	res, err := w.Flows().Load(t.Context(), target, LoadOptions{Env: "local", VUs: 3, Ramp: 0, Hold: time.Second, Think: 10 * time.Millisecond, Tick: 200 * time.Millisecond,
		Thresholds: []LoadThreshold{th}, Observe: func(LoadPoint) { seen.Add(1) }})

	if err != nil {
		t.Fatal(err)
	}
	if res.Turns.Count < 6 || res.Turns.Errors != 0 || !res.Passed || res.Problem != "" {
		t.Fatalf("%+v", res)
	}
	if len(res.Steps) != 1 || res.Steps[0].ID != "ping" || res.Steps[0].Name != "Ping" || res.Steps[0].Stats.Count != res.Turns.Count {
		t.Fatalf("steps %+v", res.Steps)
	}
	if res.Turns.P95 < res.Turns.P50 || res.Turns.Max < res.Turns.P95 || res.Turns.Min <= 0 {
		t.Fatalf("stats %+v", res.Turns)
	}
	if len(res.Series) == 0 || seen.Load() == 0 || res.Series[0].VUs < 1 {
		t.Fatalf("series %+v, observed %d", res.Series, seen.Load())
	}
	if len(res.Thresholds) != 1 || !res.Thresholds[0].Passed || int(hits.Load()) != res.Turns.Count {
		t.Fatalf("thresholds %+v, hits %d turns %d", res.Thresholds, hits.Load(), res.Turns.Count)
	}
}

func TestLoad_Given_a_server_that_fails_or_is_slow_Then_the_threshold_fails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(30 * time.Millisecond)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	w, target := loadWorkspace(t, srv)
	slow, _ := ParseLoadThreshold("p50<5ms")
	errs, _ := ParseLoadThreshold("errors<1%")

	res, err := w.Flows().Load(t.Context(), target, LoadOptions{Env: "local", VUs: 2, Hold: time.Second, Tick: time.Second, Thresholds: []LoadThreshold{slow, errs}})

	if err != nil || res.Passed || len(res.Thresholds) != 2 || res.Thresholds[0].Passed || res.Thresholds[1].Passed {
		t.Fatalf("%+v %v", res, err)
	}
	// Before: every turn failed and nothing said why.
	if len(res.Failures) != 1 || res.Failures[0].Step != "Ping" || res.Failures[0].Reason != "answered 500 Internal Server Error" || res.Failures[0].Count != res.Turns.Errors {
		t.Fatalf("failures %+v of %d", res.Failures, res.Turns.Errors)
	}
}

func TestLoad_Given_data_rows_Then_each_turn_takes_the_next_and_they_go_round(t *testing.T) {
	var mu atomic.Pointer[map[string]int]
	counts := map[string]int{}
	mu.Store(&counts)
	var lock = make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock <- struct{}{}
		counts[r.URL.Query().Get("who")]++
		<-lock
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	w, target := loadWorkspace(t, srv)

	res, err := w.Flows().Load(t.Context(), target, LoadOptions{Env: "local", VUs: 1, Hold: time.Second, Think: 50 * time.Millisecond,
		Data: []map[string]string{{"who": "ada"}, {"who": "grace"}}})

	if err != nil || res.Turns.Count < 4 {
		t.Fatalf("%+v %v", res.Turns, err)
	}
	lock <- struct{}{}
	defer func() { <-lock }()
	if counts["ada"] == 0 || counts["grace"] == 0 || counts["nobody"] != 0 || counts["ada"]-counts["grace"] > 1 || counts["grace"]-counts["ada"] > 1 {
		t.Fatalf("rows %v", counts)
	}
}

func TestLoad_Given_a_missing_environment_Then_no_turn_runs_and_the_reason_is_the_problem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	w, target := loadWorkspace(t, srv)

	res, err := w.Flows().Load(t.Context(), target, LoadOptions{Env: "nope", VUs: 1, Hold: time.Second})

	if err != nil || res.Turns.Count != 0 || res.Problem == "" || res.Passed {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestLoad_Given_options_out_of_range_Then_it_refuses_before_anything_runs(t *testing.T) {
	var fa Flows
	for _, o := range []LoadOptions{{VUs: 0, Hold: time.Second}, {VUs: 500, Hold: time.Second}, {VUs: 1, Hold: time.Millisecond}, {VUs: 1, Hold: 2 * time.Hour}, {VUs: 1, Hold: time.Second, Think: -1}} {
		if _, err := fa.Load(t.Context(), FlowTarget{}, o); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}
}

func TestParseLoadThreshold(t *testing.T) {
	for text, want := range map[string]LoadThreshold{
		"p95<500ms":      {Metric: "p95", Max: 500},
		"avg < 1.5s":     {Metric: "avg", Max: 1500},
		"errors<1%":      {Metric: "errors", Max: 0.01},
		"create:p99<2s":  {Step: "create", Metric: "p99", Max: 2000},
		"error_rate<0.5": {Metric: "errors", Max: 0.5},
	} {
		got, err := ParseLoadThreshold(text)
		if err != nil || got.Metric != want.Metric || got.Max != want.Max || got.Step != want.Step {
			t.Errorf("%q: %+v %v", text, got, err)
		}
	}
	for _, bad := range []string{"", "p95", "p95>1s", "p97<1s", "p95<fast", "errors<x%", "p95<0s"} {
		if _, err := ParseLoadThreshold(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestStatsOf_Given_times_Then_percentiles_are_nearest_rank(t *testing.T) {
	ms := make([]float64, 100)
	for i := range ms {
		ms[i] = float64(100 - i) // unsorted on purpose: 100, 99 … 1
	}

	s := StatsOf(ms, 5)

	if s.Count != 100 || s.Min != 1 || s.Max != 100 || s.P50 != 50 || s.P90 != 90 || s.P95 != 95 || s.P99 != 99 || s.Mean != 50.5 || s.ErrorRate() != 0.05 {
		t.Fatalf("%+v", s)
	}
	if e := StatsOf(nil, 2); e.Count != 0 || e.Errors != 2 {
		t.Fatalf("%+v", e)
	}
}

func TestLoad_Given_a_draft_that_is_not_saved_Then_it_runs_as_it_stands_and_leaves_no_flow_behind(t *testing.T) {
	// Before: a load test ran only a saved flow, so a list built in the Runner had to be kept as a flow before it could be tried.
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	w, saved := loadWorkspace(t, srv)
	_, flow, _ := w.flowFor(saved)
	draft := flow
	draft.Name, draft.Nodes[0].ID = "Unsaved list", "again"
	flowsBefore := len(flowsOf(t, w, saved))

	res, err := w.Flows().Load(t.Context(), FlowTarget{Collection: saved.Collection}, LoadOptions{Env: "local", Draft: &draft, VUs: 2, Hold: time.Second, Tick: 500 * time.Millisecond})

	if err != nil || res.Problem != "" || res.Turns.Count < 2 || res.Turns.Errors != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if len(res.Steps) != 1 || res.Steps[0].ID != "again" || int(hits.Load()) != res.Turns.Count {
		t.Fatalf("steps %+v hits %d", res.Steps, hits.Load())
	}
	if got := len(flowsOf(t, w, saved)); got != flowsBefore {
		t.Fatalf("flows %d, was %d", got, flowsBefore)
	}
}

func flowsOf(t *testing.T, w *Workspace, target FlowTarget) []model.Flow {
	t.Helper()
	w.mu.RLock()
	defer w.mu.RUnlock()
	c, ok := w.collection(target.Collection)
	if !ok {
		t.Fatal("no collection")
	}
	return c.Flows
}
