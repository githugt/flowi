// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// eventStream serves the texts as server-sent events and then keeps the connection open until the client goes.
func eventStream(t *testing.T, texts ...string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, s := range texts {
			fmt.Fprintf(w, "data: %s\n\n", s)
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func streamEnv(t *testing.T, texts ...string) *sendEnv {
	t.Helper()
	e := newSendEnv(t)
	listen := fmt.Sprintf("id: 01JA00000000000000000000A1\nname: Listen\nversions:\n  \"1\":\n    async:\n      protocol: sse\n      server: %q\n      receive:\n        count: all\n        timeout: 20s\n", eventStream(t, texts...))
	publish := "id: 01JA00000000000000000000B1\nname: Publish\nversions:\n  \"1\":\n    async:\n      protocol: ws\n      server: ws://127.0.0.1:1\n      channel: /\n      send:\n        body:\n          text: \"{{payload}}\"\n"
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "listen.req.yaml"), listen)
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "publish.req.yaml"), publish)
	return e
}

func TestStream_Given_a_stream_When_captured_with_max_Then_the_messages_are_printed_and_kept_in_a_csv(t *testing.T) {
	// Before: n/a. A message request could listen, but not keep or send on what it heard.
	e := streamEnv(t, `{"id":1,"token":"typed-tok"}`, "two", "three")

	code, out, errOut := e.run(context.Background(), "stream", "capture", "listen", "--collection", "Tools", "--max", "2", "--into", "data/m.csv")

	if code != 0 || !strings.Contains(out, "two") || strings.Contains(out, "three") || !strings.Contains(errOut, "2 messages (stopped: max)") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	data, err := os.ReadFile(filepath.Join(e.dir, "tools", "data", "m.csv"))
	if err != nil || strings.Contains(string(data), "typed-tok") || !strings.Contains(string(data), "(redacted)") {
		t.Fatalf("file: %v\n%s", err, data)
	}
}

func TestStream_Given_into_outside_the_collection_Then_it_fails_and_writes_nothing(t *testing.T) {
	e := streamEnv(t, "a")
	outside := filepath.Join(e.dir, "escape.csv")

	code, _, errOut := e.run(context.Background(), "stream", "capture", "listen", "--collection", "Tools", "--max", "1", "--into", "../escape.csv")

	if code == 0 || !strings.Contains(errOut, "inside the collection") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("a file was written outside the collection")
	}
}

func TestStream_Given_dry_forward_Then_it_says_what_it_would_send_and_sends_nothing(t *testing.T) {
	e := streamEnv(t, "a", "b")

	code, out, errOut := e.run(context.Background(), "stream", "forward", "listen", "publish", "--collection", "Tools", "--max", "2", "--dry")

	if code != 0 || !strings.Contains(out, "Heard 2 messages (stopped: max).") || !strings.Contains(out, "Would send 2 messages.") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestStream_Given_a_destination_that_cannot_be_reached_Then_forward_lists_each_failure_and_exits_1(t *testing.T) {
	e := streamEnv(t, "a")

	code, out, _ := e.run(context.Background(), "stream", "forward", "listen", "publish", "--collection", "Tools", "--max", "1")

	if code != 1 || !strings.Contains(out, "Message 1 failed:") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestStream_Given_a_listen_that_ran_into_a_problem_When_forwarding_Then_the_problem_is_said(t *testing.T) {
	// Before: forward said nothing of what went wrong while listening, or in taking a sent message off its source.
	e := streamEnv(t, "a")
	listen := fmt.Sprintf("id: 01JA00000000000000000000A1\nname: Listen\nversions:\n  \"1\":\n    async:\n      protocol: sse\n      server: %q\n      receive:\n        count: 2\n        timeout: 300ms\n", eventStream(t, "a"))
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "listen.req.yaml"), listen)

	code, out, errOut := e.run(context.Background(), "stream", "forward", "listen", "publish", "--collection", "Tools", "--dry")

	if code != 0 || !strings.Contains(out, "Would send 1 messages.") || !strings.Contains(errOut, "FLW-") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}
