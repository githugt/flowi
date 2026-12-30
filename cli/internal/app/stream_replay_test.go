// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// wsSink is a WebSocket server that keeps every text it is sent.
type wsSink struct {
	URL string
	mu  sync.Mutex
	got []string
}

func newWSSink(t *testing.T) *wsSink {
	t.Helper()
	s := &wsSink{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for {
			_, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			s.mu.Lock()
			s.got = append(s.got, string(data))
			s.mu.Unlock()
		}
	}))
	t.Cleanup(srv.Close)
	s.URL = "ws" + strings.TrimPrefix(srv.URL, "http")
	return s
}

func (s *wsSink) texts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

// waitFor polls until the sink holds n texts (a send ends when the frame is written, not when it is read).
func (s *wsSink) waitFor(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for len(s.texts()) < n && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

// replayEnv is a collection with a listening request over the texts, and a request that publishes each message to the
// sink; textBody says whether it sends the message as text or inside a JSON body.
func replayEnv(t *testing.T, sink *wsSink, jsonBody bool, texts ...string) *sendEnv {
	t.Helper()
	e := newSendEnv(t)
	listen := fmt.Sprintf("id: 01JA00000000000000000000A1\nname: Listen\nversions:\n  \"1\":\n    async:\n      protocol: sse\n      server: %q\n      receive:\n        count: all\n        timeout: 20s\n", eventStream(t, texts...))
	body := "text: \"{{payload}}\""
	if jsonBody {
		body = "json: '{\"line\": \"{{payload}}\"}'"
	}
	publish := fmt.Sprintf("id: 01JA00000000000000000000B1\nname: Publish\nversions:\n  \"1\":\n    async:\n      protocol: ws\n      server: %q\n      channel: /\n      send:\n        body:\n          %s\n", sink.URL, body)
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "listen.req.yaml"), listen)
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "publish.req.yaml"), publish)
	return e
}

func TestStream_Given_a_capture_file_When_replayed_Then_each_message_reaches_the_destination_in_order(t *testing.T) {
	sink := newWSSink(t)
	e := replayEnv(t, sink, false, "one", "two", "three")
	if code, _, errOut := e.run(context.Background(), "stream", "capture", "listen", "--collection", "Tools", "--max", "3", "--into", "captures/m.csv"); code != 0 {
		t.Fatalf("capture: %d %s", code, errOut)
	}

	code, out, errOut := e.run(context.Background(), "stream", "replay", "captures/m.csv", "publish", "--collection", "Tools")

	sink.waitFor(t, 3)
	if code != 0 || !strings.Contains(out, "Sent 3 messages.") || !slices.Equal(sink.texts(), []string{"one", "two", "three"}) {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s\nthe destination got %q", code, out, errOut, sink.texts())
	}
}

func TestStream_Given_a_capture_file_When_replayed_with_max_Then_only_that_many_are_sent_and_dry_sends_none(t *testing.T) {
	sink := newWSSink(t)
	e := replayEnv(t, sink, false, "one", "two", "three")
	if code, _, errOut := e.run(context.Background(), "stream", "capture", "listen", "--collection", "Tools", "--max", "3", "--into", "captures/m.csv"); code != 0 {
		t.Fatalf("capture: %d %s", code, errOut)
	}

	dryCode, dryOut, _ := e.run(context.Background(), "stream", "replay", "captures/m.csv", "publish", "--collection", "Tools", "--dry")
	code, out, _ := e.run(context.Background(), "stream", "replay", "captures/m.csv", "publish", "--collection", "Tools", "--max", "2")

	sink.waitFor(t, 2)
	if dryCode != 0 || !strings.Contains(dryOut, "Would send 3 messages.") {
		t.Errorf("dry: exit %d\n%s", dryCode, dryOut)
	}
	if code != 0 || !strings.Contains(out, "Sent 2 messages.") || !slices.Equal(sink.texts(), []string{"one", "two"}) {
		t.Errorf("max: exit %d\n%s\nthe destination got %q", code, out, sink.texts())
	}
}

func TestStream_Given_a_json_destination_When_a_message_is_not_json_Then_replay_lists_it_and_exits_1(t *testing.T) {
	sink := newWSSink(t)
	e := replayEnv(t, sink, true, `{"id":1}`, "plain words")
	if code, _, errOut := e.run(context.Background(), "stream", "capture", "listen", "--collection", "Tools", "--max", "2", "--into", "captures/m.csv"); code != 0 {
		t.Fatalf("capture: %d %s", code, errOut)
	}

	code, out, _ := e.run(context.Background(), "stream", "replay", "captures/m.csv", "publish", "--collection", "Tools")

	sink.waitFor(t, 1)
	if code != 1 || !strings.Contains(out, "Sent 1 messages.") || !strings.Contains(out, "Message 2 not sent, not valid for the destination") || len(sink.texts()) != 1 {
		t.Errorf("exit %d\n%s\nthe destination got %q", code, out, sink.texts())
	}
}

func TestStream_Given_a_file_that_is_missing_outside_or_not_a_capture_When_replayed_Then_it_fails_with_a_message_and_sends_nothing(t *testing.T) {
	sink := newWSSink(t)
	e := replayEnv(t, sink, false, "one")
	writeFile(t, filepath.Join(e.dir, "tools", "data", "notes.csv"), "a,b\n1,2\n")
	tests := []struct {
		name, file, want string
	}{
		{"missing", "captures/none.csv", "reading the capture"},
		{"outside the collection", "../outside.csv", "inside the collection"},
		{"not a capture", "data/notes.csv", "not a capture file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := e.run(context.Background(), "stream", "replay", tt.file, "publish", "--collection", "Tools")

			if code == 0 || !strings.Contains(errOut, tt.want) || strings.Contains(out, "Sent") {
				t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
			}
		})
	}
	if got := sink.texts(); len(got) != 0 {
		t.Errorf("the destination got %q", got)
	}
}

func TestStream_Given_a_request_that_does_not_exist_Then_capture_forward_and_replay_fail_with_the_request_error(t *testing.T) {
	sink := newWSSink(t)
	e := replayEnv(t, sink, false, "one")
	writeFile(t, filepath.Join(e.dir, "tools", "captures", "m.csv"), "seq,body\n1,one\n")
	tests := []struct {
		name string
		args []string
	}{
		{"capture", []string{"stream", "capture", "no/such", "--collection", "Tools", "--max", "1"}},
		{"forward from", []string{"stream", "forward", "no/such", "publish", "--collection", "Tools", "--max", "1"}},
		{"forward to", []string{"stream", "forward", "listen", "no/such", "--collection", "Tools", "--max", "1"}},
		{"replay to", []string{"stream", "replay", "captures/m.csv", "no/such", "--collection", "Tools"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, errOut := e.run(context.Background(), tt.args...)

			if code == 0 || !strings.Contains(errOut, "FLW-REQ-001") {
				t.Errorf("exit %d\n%s", code, errOut)
			}
		})
	}
}

func TestStream_Given_for_Then_capture_stops_when_the_time_has_passed_and_says_so(t *testing.T) {
	e := streamEnv(t, "a", "b")

	code, out, errOut := e.run(context.Background(), "stream", "capture", "listen", "--collection", "Tools", "--for", "300ms")

	if code != 0 || !strings.Contains(out, "b") || !strings.Contains(errOut, "2 messages (stopped: time)") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestStream_Given_a_request_that_only_sends_Then_capture_says_it_does_not_receive_messages(t *testing.T) {
	e := streamEnv(t, "a")

	code, _, errOut := e.run(context.Background(), "stream", "capture", "publish", "--collection", "Tools", "--for", "200ms")

	if code == 0 || !strings.Contains(errOut, "does not receive messages") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

func TestStream_Given_a_credential_in_a_message_When_captured_and_replayed_Then_the_file_holds_the_redaction_and_that_is_what_is_sent(t *testing.T) {
	sink := newWSSink(t)
	e := replayEnv(t, sink, false, `{"id":1,"api_key":"typed-key"}`)
	if code, _, errOut := e.run(context.Background(), "stream", "capture", "listen", "--collection", "Tools", "--max", "1", "--into", "captures/m.csv"); code != 0 {
		t.Fatalf("capture: %d %s", code, errOut)
	}

	code, _, _ := e.run(context.Background(), "stream", "replay", "captures/m.csv", "publish", "--collection", "Tools")

	data, _ := os.ReadFile(filepath.Join(e.dir, "tools", "captures", "m.csv"))
	sink.waitFor(t, 1)
	if code != 0 || strings.Contains(string(data), "typed-key") || len(sink.texts()) != 1 || strings.Contains(sink.texts()[0], "typed-key") || !strings.Contains(sink.texts()[0], "(redacted)") {
		t.Errorf("exit %d\nfile:\n%s\nthe destination got %q", code, data, sink.texts())
	}
}
