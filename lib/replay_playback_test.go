// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/examples/demoserver"
	"github.com/githugt/flowi/lib/model"
)

// recordThenReplay runs a flow of one request (the version written under versions."1") against the demo server, bundles
// the run, stops the server and plays the bundle back in a workspace that has nothing else. The flow has one step per
// call given (one that only asks for the request, when none is).
func recordThenReplay(t *testing.T, version func(server string) string, calls ...model.RequestCall) (original, replay engine.RunResult) {
	t.Helper()
	srv := httptest.NewServer(demoserver.Handler(demoserver.Options{Password: "demo"}))
	stop := func() { srv.CloseClientConnections(); srv.Close() }
	t.Cleanup(stop)
	dir := copyDir(t, filepath.Join("examples", "user-creation"))
	const id = "01JA0000000000000000000097"
	req := "id: " + id + "\nname: Played\nversions:\n  \"1\":\n" + version(strings.TrimPrefix(srv.URL, "http://"))
	if err := os.WriteFile(filepath.Join(dir, "requests", "played.req.yaml"), []byte(req), 0o600); err != nil {
		t.Fatal(err)
	}
	from := newEnv(t).open(t)
	mustMount(t, from, dir)
	flow, err := from.Flows().New(from.Collections().List()[0].Manifest.ID, "played-flow")
	if err != nil {
		t.Fatal(err)
	}
	_, f, err := from.flowFor(flow)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) == 0 {
		calls = []model.RequestCall{{}}
	}
	f.Nodes = nil
	for i, c := range calls {
		c.Request = model.Ref{ID: id, Path: "played"}
		f.Nodes = append(f.Nodes, model.Node{ID: "call" + strconv.Itoa(i), Type: "request", Request: &c})
	}
	if err := from.Flows().Save(flow, f, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	opts := RunOptions{Env: "local"}
	original = runToEnd(t, from, flow, opts)
	var buf bytes.Buffer
	if err := from.Runs().WriteBundle(&buf, flow, opts, original); err != nil {
		t.Fatal(err)
	}
	stop()

	to := newEnv(t).open(t)
	br, err := to.Runs().OpenBundle(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(br.Close)
	return original, runToEnd(t, to, br.Target, br.Options)
}

func messageTexts(res engine.RunResult) []string {
	var out []string
	for _, rec := range res.Captured {
		for _, m := range rec.Messages {
			body := m.Body.Text
			if m.Body.Base64 != "" {
				body = m.Body.Base64
			}
			out = append(out, m.Direction+" "+body)
		}
	}
	return out
}

// Before: a replay failed every one of these steps without running it.
func TestOpenBundle_Given_a_call_that_is_not_HTTP_Then_the_replay_gives_what_was_recorded_with_no_server(t *testing.T) {
	tests := []struct {
		name    string
		want    engine.Status
		version func(server string) string
	}{
		{"server-sent events", engine.StatusPassed, func(s string) string {
			return "    async:\n      protocol: sse\n      server: http://" + s + "/events\n      channel: tick\n      receive:\n        count: 3\n        timeout: 5s\n    assert: ['len(messages) == 3']\n"
		}},
		{"websocket", engine.StatusPassed, func(s string) string {
			return "    async:\n      protocol: ws\n      server: ws://" + s + "\n      channel: /ws\n      send:\n        body:\n          json: '{\"hello\": \"ada\"}'\n      receive:\n        count: 1\n        timeout: 5s\n    assert: ['body.hello == \"ada\"']\n"
		}},
		{"GraphQL subscription", engine.StatusPassed, func(s string) string {
			return "    method: POST\n    url: http://" + s + "/graphql\n    body:\n      graphql:\n        query: 'subscription S { tick }'\n        operation: S\n        receive:\n          count: 3\n          timeout: 5s\n    assert: ['len(messages) == 3']\n"
		}},
		{"a receive that timed out", engine.StatusFailed, func(s string) string {
			return "    async:\n      protocol: ws\n      server: ws://" + s + "\n      channel: /ws\n      receive:\n        count: 1\n        timeout: 200ms\n"
		}},
		{"a check that failed", engine.StatusFailed, func(s string) string {
			return "    async:\n      protocol: ws\n      server: ws://" + s + "\n      channel: /ws\n      send:\n        body:\n          text: ping\n      receive:\n        count: 1\n        timeout: 5s\n    assert: ['text == \"pong\"']\n"
		}},
		{"a subscription that ended early", engine.StatusPassed, func(s string) string {
			return "    method: POST\n    url: http://" + s + "/graphql\n    body:\n      graphql:\n        query: 'subscription S { tick }'\n        operation: S\n        receive:\n          count: 5\n          timeout: 5s\n"
		}},
		{"a subscription that timed out", engine.StatusFailed, func(string) string {
			return "    method: POST\n    url: " + silentSubscriptions(t) + "\n    body:\n      graphql:\n        query: 'subscription S { tick }'\n        operation: S\n        receive:\n          count: 1\n          timeout: 200ms\n"
		}},
		{"a gRPC call the server answered with an error status", engine.StatusPassed, func(string) string {
			return "    grpc:\n      server: grpc://" + startReflectingServer(t) + "\n      method: shop.Shop/Get\n      body:\n        json: '{\"id\": \"1\"}'\n"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original, replay := recordThenReplay(t, tt.version)

			if original.Status != tt.want {
				t.Fatalf("the original run: %s (%s)", original.Status, diagText(original))
			}
			if replay.Status != original.Status {
				t.Fatalf("replay %s (%s), original %s (%s)", replay.Status, diagText(replay), original.Status, diagText(original))
			}
			if got, want := runCodes(replay), runCodes(original); !slices.Equal(got, want) || slices.Contains(got, diag.CodeReplayNotPlayed) {
				t.Errorf("diags %v, original %v", got, want)
			}
			if got, want := messageTexts(replay), messageTexts(original); !slices.Equal(got, want) {
				t.Errorf("messages %q, original %q", got, want)
			}
		})
	}
}

// silentSubscriptions is a graphql-transport-ws server that accepts a subscription and never sends an event.
func silentSubscriptions(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"graphql-transport-ws"}})
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for {
			_, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if bytes.Contains(data, []byte("connection_init")) {
				_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"type":"connection_ack"}`))
			}
		}
	}))
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	return srv.URL
}

// Before: a step that used a connection an earlier step had opened could not be played back.
func TestOpenBundle_Given_steps_that_share_a_connection_Then_each_replays_its_own_messages(t *testing.T) {
	version := func(s string) string {
		return "    async:\n      protocol: ws\n      server: ws://" + s + "\n      channel: /ws\n      send:\n        body:\n          text: ping\n      receive:\n        count: 1\n        timeout: 5s\n"
	}

	original, replay := recordThenReplay(t, version, model.RequestCall{Open: "chat"}, model.RequestCall{Over: "chat", Close: true})

	if original.Status != engine.StatusPassed || replay.Status != engine.StatusPassed {
		t.Fatalf("original %s (%s), replay %s (%s)", original.Status, diagText(original), replay.Status, diagText(replay))
	}
	if got, want := messageTexts(replay), messageTexts(original); len(got) != 4 || !slices.Equal(got, want) {
		t.Errorf("messages %q, original %q", got, want)
	}
}

func runCodes(res engine.RunResult) []diag.Code {
	var out []diag.Code
	for _, d := range res.Diags {
		out = append(out, d.Code)
	}
	return out
}
