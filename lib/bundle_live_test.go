// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/vault"
)

// countingBundle is a passed run of one request to a server that stays up and counts its calls, opened and kept as the
// app keeps it, in a workspace of its own. The target is that request.
func countingBundle(t *testing.T) (w *Workspace, target RequestTarget, hits *atomic.Int32) {
	t.Helper()
	w, target, _, hits = countingFlowBundle(t)
	return w, target, hits
}

// countingFlowBundle is countingBundle with the flow that was run, and more steps (given the server's address) after
// the request.
func countingFlowBundle(t *testing.T, more ...func(server string) model.Node) (w *Workspace, target RequestTarget, ran FlowTarget, hits *atomic.Int32) {
	t.Helper()
	hits = &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		rw.Header().Set("Content-Type", "application/json")
		_, _ = rw.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	dir := copyDir(t, filepath.Join("examples", "user-creation"))
	const id = "01JA0000000000000000000098"
	path := filepath.Join(dir, "requests", "count.req.yaml")
	req := "id: " + id + "\nname: Count\nversions:\n  \"1\":\n    method: GET\n    url: " + srv.URL + "/count\n"
	if err := os.WriteFile(path, []byte(req), 0o600); err != nil {
		t.Fatal(err)
	}
	from := newEnv(t).open(t)
	mustMount(t, from, dir)
	flow, err := from.Flows().New(from.Collections().List()[0].Manifest.ID, "count-flow")
	if err != nil {
		t.Fatal(err)
	}
	_, f, err := from.flowFor(flow)
	if err != nil {
		t.Fatal(err)
	}
	f.Nodes = []model.Node{{ID: "count", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: id, Path: "count"}}}}
	for _, step := range more {
		f.Nodes = append(f.Nodes, step(srv.URL))
	}
	if err := from.Flows().Save(flow, f, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	opts := RunOptions{Env: "local"}
	res := runToEnd(t, from, flow, opts)
	var buf bytes.Buffer
	if err := from.Runs().WriteBundle(&buf, flow, opts, res); err != nil || res.Status != engine.StatusPassed {
		t.Fatalf("recording: %s %v %v", res.Status, res.Diags, err)
	}

	w = newEnv(t).open(t)
	br, err := w.Runs().KeepBundle(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := w.flowFor(br.Target)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range c.Requests {
		if r.Path == "count" {
			return w, RequestTarget{Collection: c.Manifest.ID, Request: r.ID}, br.Target, hits
		}
	}
	t.Fatal("the bundle has no count request")
	return nil, RequestTarget{}, FlowTarget{}, nil
}

func sendToEnd(t *testing.T, w *Workspace, target RequestTarget, o SendOptions) engine.SendResult {
	t.Helper()
	send, err := w.Sending().Send(context.Background(), target, o)
	if err != nil {
		t.Fatal(err)
	}
	for range send.Events() { //nolint:revive // draining the events lets the send end
	}
	return send.Wait()
}

// Before: Send on a request of an opened bundle went to the real server.
func TestKeepBundle_Given_a_request_is_sent_on_its_own_Then_it_is_answered_from_the_recording(t *testing.T) {
	w, target, hits := countingBundle(t)
	before := hits.Load()

	res := sendToEnd(t, w, target, SendOptions{})

	if res.Status != engine.StatusPassed || hits.Load() != before {
		t.Fatalf("status %s, the server was called %d time(s)\n%v", res.Status, hits.Load()-before, res.Diags)
	}
}

// Before: these connected to whatever the bundle named, a server, a broker, a database or a data file.
func TestKeepBundle_Given_something_that_only_works_for_real_Then_it_is_refused_in_a_bundles_collection(t *testing.T) {
	w, target, hits := countingBundle(t)
	before := hits.Load()
	v := model.RequestVersion{Label: "1", Method: "GET", URL: "http://127.0.0.1:1/"}
	ctx := context.Background()
	calls := map[string]func() error{
		"test connection":       func() error { _, err := w.Sending().TestConnection(ctx, target, v, SendOptions{}); return err },
		"test saved connection": func() error { _, err := w.Sending().TestSavedConnection(ctx, target, SendOptions{}); return err },
		"gRPC methods":          func() error { _, err := w.Sending().GRPCMethods(ctx, target, v, SendOptions{}); return err },
		"GraphQL schema":        func() error { _, err := w.Sending().GraphQLSchema(ctx, target, v, SendOptions{}); return err },
		"open connection":       func() error { _, err := w.Sending().OpenConnection(ctx, target, v, SendOptions{}); return err },
		"try auth":              func() error { _, err := w.Flows().TryAuth(ctx, target.Collection, "any", ""); return err },
		"data file tables": func() error {
			_, err := w.Sending().DataFileTables(ctx, target.Collection, "csv", "data/people.csv")
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()

			if err == nil || !strings.Contains(err.Error(), "opened from a run bundle") {
				t.Fatalf("not refused: %v", err)
			}
		})
	}
	if hits.Load() != before {
		t.Errorf("the server was called")
	}
}

// Before: a replay with no recorded secret used the user's vault, and always their secret providers, for whatever secret
// the bundle's environment named.
func TestConfine_Given_a_replay_Then_the_users_vault_and_secret_providers_are_not_used(t *testing.T) {
	w := newEnv(t).open(t)
	deps := w.engineDeps()
	deps.SecretProviders = []string{"mine"}

	replay := w.confine(deps, RunOptions{Offline: true}, nil)
	live := w.confine(deps, RunOptions{}, nil)

	if replay.Vault == w.secrets() || replay.SecretProviders != nil {
		t.Errorf("a replay reads the user's secrets")
	}
	if live.Vault != w.secrets() || len(live.SecretProviders) != 1 {
		t.Errorf("an ordinary run must keep them")
	}
}

// Before: n/a, a step that calls an address of its own is answered from the recording like a request is.
func TestKeepBundle_Given_a_flow_with_a_fetch_step_Then_the_replay_does_not_call_the_server(t *testing.T) {
	w, _, flow, hits := countingFlowBundle(t, func(server string) model.Node {
		return model.Node{ID: "get", Type: "fetch", Params: []model.Field{{Key: "url", Value: server + "/elsewhere"}}}
	})
	before := hits.Load()

	res := runToEnd(t, w, flow, RunOptions{})

	if hits.Load() != before {
		t.Fatalf("the server was called %d time(s): %s %v", hits.Load()-before, res.Status, res.Diags)
	}
	// The step was reached, and there is no recording of the address it asks for.
	if !slices.ContainsFunc(res.Report.Nodes, func(n report.Node) bool { return n.ID == "get" && n.Status == "error" }) {
		t.Errorf("the fetch step: %+v %v", res.Report.Nodes, res.Diags)
	}
}

// Before: a preview with real values in a bundle's collection read the person's own vault and ran their secret
// providers, for whatever name the bundle's environment declared.
func TestKeepBundle_Given_a_preview_asks_for_real_values_Then_the_users_own_secrets_are_not_read(t *testing.T) {
	w, target, _ := countingBundle(t)
	const own = "fake-users-own-value"
	w.opts.Environ = []string{"FLOWI_VAULT_KEY=test-passphrase"}
	c, _ := w.loadedCollection(target.Collection)
	at := slices.IndexFunc(c.Environments, func(e model.Environment) bool { return e.Name == "local" })
	if at < 0 {
		t.Fatal("the bundle has no local environment")
	}
	if err := w.secrets().Set(vault.Entry{Collection: c.Manifest.ID, Environment: c.Environments[at].ID, Name: "password"}, own); err != nil {
		t.Fatal(err)
	}
	v := model.RequestVersion{Label: "1", Method: "GET", URL: "http://127.0.0.1:1/", Headers: []model.KeyValue{{Key: "X-Password", Value: "{{secret.password}}"}}}

	p, err := w.Sending().Preview(target, v, SendOptions{Env: "local"}, true)

	if err != nil || p.Real == nil {
		t.Fatalf("%v %v", err, p.Diags)
	}
	if got := fmt.Sprint(p.Real.Headers); strings.Contains(got, own) {
		t.Fatalf("the replay read the user's secret: %s", got)
	}
}

// Before: a replay used the person's token cache, flow sign-ins and kept values, so what a recording answered (masked)
// could take the place of a real token or a global value.
func TestKeepBundle_Given_a_replay_Then_it_keeps_tokens_and_values_apart_from_the_users(t *testing.T) {
	w, target, _ := countingBundle(t)

	first := w.confine(w.engineDeps(), w.asReplay(target.Collection, RunOptions{}), nil)
	second := w.confine(w.engineDeps(), w.asReplay(target.Collection, RunOptions{}), nil)

	if first.AuthTokens == w.authTokens || first.FlowAuth == w.flowAuth || first.Saved == w.saved {
		t.Errorf("a replay shares the person's tokens or kept values")
	}
	if first.AuthTokens == nil || first.AuthTokens != second.AuthTokens || first.FlowAuth != second.FlowAuth || first.Saved != second.Saved {
		t.Errorf("one replay keeps its own from one send to the next")
	}
	if w.savedFor(target.Collection) != first.Saved || w.savedFor("another") != w.saved {
		t.Errorf("the kept values shown are not the ones used")
	}
}
