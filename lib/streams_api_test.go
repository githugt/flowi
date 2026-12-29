// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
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

// feed is a WebSocket server that sends the given texts to whoever connects and then waits until they go.
func feed(t *testing.T, texts ...string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for _, s := range texts {
			if c.Write(r.Context(), websocket.MessageText, []byte(s)) != nil {
				return
			}
		}
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// sink is a WebSocket server that keeps every text it is sent.
type sink struct {
	URL string
	mu  sync.Mutex
	got []string
}

func newSink(t *testing.T) *sink {
	t.Helper()
	s := &sink{}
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

func (s *sink) texts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

// waitFor waits until the sink has n texts: a send ends when the frame is written, before the server has read it.
func (s *sink) waitFor(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for len(s.texts()) < n && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

func listenRequest(server, count, timeout string) string {
	return fmt.Sprintf("id: 01JA00000000000000000000A1\nname: Listen\nversions:\n  \"1\":\n    async:\n      protocol: ws\n      server: %q\n      channel: /\n      receive:\n        count: %s\n        timeout: %s\n", server, count, timeout)
}

func publishRequest(server string) string {
	return fmt.Sprintf("id: 01JA00000000000000000000B1\nname: Publish\nversions:\n  \"1\":\n    async:\n      protocol: ws\n      server: %q\n      channel: /\n      send:\n        body:\n          text: \"{{payload}}\"\n", server)
}

// streamWorkspace is a workspace with one collection holding the requests given (path → file text).
func streamWorkspace(t *testing.T, requests map[string]string) *Workspace {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, text string) {
		file := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("flowi.yaml", "format: 1\nid: 01JA00000000000000000000C1\nname: Streams\n")
	for p, text := range requests {
		write("requests/"+p+".req.yaml", text)
	}
	e := newEnv(t)
	e.opts.Keys = &memKeys{}
	w := e.open(t)
	mustMount(t, w, dir)
	return w
}

func bodies(c Capture) []string {
	var out []string
	for _, m := range c.Messages {
		out = append(out, m.Body)
	}
	return out
}

func TestStreamsCapture_Given_more_messages_than_max_Then_it_keeps_max_and_says_it_stopped_there(t *testing.T) {
	// Before: n/a. A message request could listen, but there was nowhere to keep what it heard.
	feedURL := feed(t, `{"n":1}`, `{"n":2}`, `{"n":3}`, `{"n":4}`, `{"n":5}`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "all", "10s")})

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", Max: 3})

	if err != nil {
		t.Fatal(err)
	}
	if got := bodies(c); !slices.Equal(got, []string{`{"n":1}`, `{"n":2}`, `{"n":3}`}) || c.Stopped != "max" {
		t.Fatalf("messages %v stopped %q", got, c.Stopped)
	}
}

func TestStreamsCapture_Given_a_quiet_stream_When_for_passes_Then_what_arrived_is_kept(t *testing.T) {
	feedURL := feed(t, `a`, `b`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "all", "30s")})

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", For: 400 * time.Millisecond})

	if err != nil {
		t.Fatal(err)
	}
	if got := bodies(c); !slices.Equal(got, []string{"a", "b"}) || c.Stopped != "time" {
		t.Fatalf("messages %v stopped %q", got, c.Stopped)
	}
}

func TestStreamsCapture_Given_a_request_that_ends_itself_Then_stopped_is_ended(t *testing.T) {
	feedURL := feed(t, `a`, `b`, `c`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "2", "10s")})

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen"})

	if err != nil || len(c.Messages) != 2 || c.Stopped != "ended" {
		t.Fatalf("err %v messages %v stopped %q", err, bodies(c), c.Stopped)
	}
}

func TestStreamsCapture_Given_into_Then_a_csv_is_written_without_credential_fields_and_a_dataset_can_read_it_back(t *testing.T) {
	feedURL := feed(t, `{"id":7,"token":"typed-tok","note":"a, \"quoted\"\nline"}`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "1", "10s")})

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", Into: "data/orders.csv"})

	if err != nil {
		t.Fatal(err)
	}
	data, readErr := os.ReadFile(c.File)
	if readErr != nil || strings.Contains(string(data), "typed-tok") || !strings.Contains(string(data), "(redacted)") || !strings.Contains(string(data), `""id"":7`) {
		t.Fatalf("file %s: %v\n%s", c.File, readErr, data)
	}
	back, err := readCapture(c.File)
	if err != nil || len(back) != 1 || !strings.Contains(back[0].Body, `"note":"a, \"quoted\"\nline"`) {
		t.Fatalf("read back %+v: %v", back, err)
	}
}

func TestStreamsCapture_Given_a_file_outside_the_collection_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	feedURL := feed(t, `a`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "1", "10s")})
	outside := filepath.Join(t.TempDir(), "x.csv")

	for _, into := range []string{"../escape.csv", outside} {
		_, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", Into: into})
		if !errors.Is(err, ErrStreamPath) {
			t.Errorf("%q: err %v", into, err)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("a file was written outside the collection")
	}
}

func TestStreamsCapture_Given_a_request_that_does_not_receive_Then_it_says_so(t *testing.T) {
	w := streamWorkspace(t, map[string]string{"publish": publishRequest("ws://127.0.0.1:1")})

	_, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "publish", For: time.Second})

	if err == nil {
		t.Fatal("a request that only sends listened to nothing and called it a capture")
	}
}

func TestStreamsForward_Given_a_stream_Then_every_message_arrives_at_the_destination_in_order_and_unchanged(t *testing.T) {
	// Before: n/a. A message could be seen, but not sent on.
	odd := `{"t":"{{vars.x}} \"q\" ` + "\n" + `end","n":2}`
	feedURL := feed(t, `{"n":1}`, odd, `plain`)
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "3", "10s"), "publish": publishRequest(to.URL)})

	c, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	if err != nil {
		t.Fatal(err)
	}
	to.waitFor(t, 3)
	if len(c.Messages) != 3 || r.Sent != 3 || len(r.Failed) != 0 {
		t.Fatalf("captured %d sent %d failed %v", len(c.Messages), r.Sent, r.Failed)
	}
	if got := to.texts(); !slices.Equal(got, []string{`{"n":1}`, odd, `plain`}) {
		t.Fatalf("the destination got %q", got)
	}
}

func TestStreamsForward_Given_dry_Then_it_says_what_would_be_sent_and_sends_nothing(t *testing.T) {
	feedURL := feed(t, `a`, `b`)
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "2", "10s"), "publish": publishRequest(to.URL)})

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish", Dry: true})
	time.Sleep(100 * time.Millisecond)

	if err != nil || r.Sent != 2 || len(to.texts()) != 0 {
		t.Fatalf("err %v sent %d, the destination got %q", err, r.Sent, to.texts())
	}
}

func TestStreamsForward_Given_a_message_that_carries_a_masked_secret_Then_it_is_not_forwarded_and_the_rest_are(t *testing.T) {
	// Before: n/a. Forwarding a masked message would have sent the mask where the secret was.
	feedURL := feed(t, `ok`, `has •••••• in it`, `fine`)
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "3", "10s"), "publish": publishRequest(to.URL)})

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	if err != nil {
		t.Fatal(err)
	}
	to.waitFor(t, 2)
	if r.Sent != 2 || !slices.Equal(r.Skipped, []int{2}) || !slices.Equal(to.texts(), []string{"ok", "fine"}) {
		t.Fatalf("sent %d skipped %v got %q", r.Sent, r.Skipped, to.texts())
	}
}

func TestStreamsForward_Given_a_destination_that_cannot_be_reached_Then_each_failure_is_listed_with_its_number(t *testing.T) {
	feedURL := feed(t, `a`, `b`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "2", "10s"), "publish": publishRequest("ws://127.0.0.1:1")})

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	if err != nil {
		t.Fatal(err)
	}
	if r.Sent != 0 || len(r.Failed) != 2 || r.Failed[0].Seq != 1 || r.Failed[1].Seq != 2 || r.Failed[0].Reason == "" {
		t.Fatalf("sent %d failed %+v", r.Sent, r.Failed)
	}
}

func TestStreamsReplay_Given_a_capture_file_Then_its_messages_are_sent_in_order(t *testing.T) {
	feedURL := feed(t, `one`, `two`, `three`)
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "3", "10s"), "publish": publishRequest(to.URL)})
	if _, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", Into: "data/m.csv"}); err != nil {
		t.Fatal(err)
	}

	r, err := w.Streams().Replay(context.Background(), ReplayOptions{From: "data/m.csv", To: "publish", Max: 2})

	if err != nil {
		t.Fatal(err)
	}
	to.waitFor(t, 2)
	if r.Sent != 2 || !slices.Equal(to.texts(), []string{"one", "two"}) {
		t.Fatalf("sent %d got %q", r.Sent, to.texts())
	}
}

func TestStreamsReplay_Given_a_file_that_is_not_a_capture_or_outside_the_collection_Then_it_is_refused(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	dir := w.Collections().List()[0].Root
	if err := os.WriteFile(filepath.Join(dir, "notes.csv"), []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, notCapture := w.Streams().Replay(context.Background(), ReplayOptions{From: "notes.csv", To: "publish"})
	_, outside := w.Streams().Replay(context.Background(), ReplayOptions{From: "../notes.csv", To: "publish"})

	if !errors.Is(notCapture, ErrNoCapture) || !errors.Is(outside, ErrStreamPath) {
		t.Fatalf("not a capture: %v; outside: %v", notCapture, outside)
	}
}

func TestStreamsCapture_Given_on_message_Then_each_message_is_handed_over_as_it_arrives_in_order(t *testing.T) {
	feedURL := feed(t, `a`, `b`, `c`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "3", "10s")})
	var live []string

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", OnMessage: func(m CapturedMessage) { live = append(live, fmt.Sprintf("%d:%s", m.Seq, m.Body)) }})

	if err != nil || !slices.Equal(live, []string{"1:a", "2:b", "3:c"}) || len(c.Messages) != 3 {
		t.Fatalf("err %v live %v", err, live)
	}
}

func TestStreamsPublish_Given_messages_the_caller_holds_When_one_carries_a_mask_Then_the_rest_arrive_in_order_and_it_is_skipped(t *testing.T) {
	// Before: only messages just listened to, or in a file, could be sent; ones changed after capture could not.
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	msgs := []CapturedMessage{{Seq: 1, Body: "first"}, {Seq: 2, Body: "has •••••• in it"}, {Seq: 3, Body: "third"}}

	r, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: id, To: "publish", Messages: msgs})

	if err != nil {
		t.Fatal(err)
	}
	to.waitFor(t, 2)
	if r.Sent != 2 || !slices.Equal(r.Skipped, []int{2}) || !slices.Equal(to.texts(), []string{"first", "third"}) {
		t.Fatalf("sent %d skipped %v got %q", r.Sent, r.Skipped, to.texts())
	}
}

func TestStreamsPublish_Given_dry_When_publishing_Then_it_counts_what_would_go_and_sends_nothing(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID

	r, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: id, To: "publish", Dry: true, Messages: []CapturedMessage{{Seq: 1, Body: "a"}}})

	if err != nil || r.Sent != 1 || len(to.texts()) != 0 {
		t.Fatalf("err %v sent %d, the destination got %q", err, r.Sent, to.texts())
	}
}

func TestStreamsSave_Given_edited_messages_When_saved_Then_replay_reads_the_file_back_and_no_credential_is_in_it(t *testing.T) {
	// Before: a capture file could only be written by a capture, so an edited set could not be kept.
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID

	file, err := w.Streams().Save(id, "captures/edited.csv", []CapturedMessage{{Seq: 1, Body: `{"id":1}`}, {Seq: 2, Body: `{"id":2,"token":"typed-tok"}`}})
	if err != nil {
		t.Fatal(err)
	}
	r, replayErr := w.Streams().Replay(context.Background(), ReplayOptions{From: "captures/edited.csv", To: "publish"})

	data, _ := os.ReadFile(file)
	if replayErr != nil || r.Sent != 2 || strings.Contains(string(data), "typed-tok") {
		t.Fatalf("replay %v sent %d, file:\n%s", replayErr, r.Sent, data)
	}
}

func TestStreamsSave_Given_a_file_outside_the_collection_When_saved_Then_it_is_refused(t *testing.T) {
	w := streamWorkspace(t, map[string]string{})
	id := w.Collections().List()[0].Manifest.ID

	_, err := w.Streams().Save(id, "../escape.csv", []CapturedMessage{{Seq: 1, Body: "a"}})

	if !errors.Is(err, ErrStreamPath) {
		t.Fatalf("err %v", err)
	}
}
