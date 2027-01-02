// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

// headerCopy is a workspace whose "listen" reads one stream entry carrying headers and whose "publish" appends to
// another stream, with a header of its own. It returns the fields of what was appended.
func headerCopy(t *testing.T, headers ...any) (*Workspace, func() map[string]any) {
	t.Helper()
	m := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: m.Addr(), Protocol: 2, DisableIdentity: true})
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.XAdd(context.Background(), &goredis.XAddArgs{Stream: "orders", Values: append([]any{"body", "a"}, headers...)}).Err(); err != nil {
		t.Fatal(err)
	}
	listen := fmt.Sprintf("id: 01JA00000000000000000000A1\nname: Listen\nversions:\n  \"1\":\n    async:\n      protocol: redis\n      server: \"redis://%s\"\n      channel: orders\n"+
		"      binding:\n        mode: stream\n        start: \"0\"\n      receive:\n        count: 1\n        timeout: 10s\n", m.Addr())
	publish := fmt.Sprintf("id: 01JA00000000000000000000B1\nname: Publish\nversions:\n  \"1\":\n    async:\n      protocol: redis\n      server: \"redis://%s\"\n      channel: copies\n"+
		"      binding:\n        mode: stream\n      send:\n        headers:\n          source: flowi\n        body:\n          text: \"{{payload}}\"\n", m.Addr())
	w := streamWorkspace(t, map[string]string{"listen": listen, "publish": publish})
	return w, func() map[string]any {
		t.Helper()
		entries, err := rdb.XRange(context.Background(), "copies", "-", "+").Result()
		if err != nil || len(entries) != 1 {
			t.Fatalf("err %v, entries %v", err, entries)
		}
		return entries[0].Values
	}
}

func TestStreamsForward_Given_headers_Then_the_senders_headers_are_copied_without_the_credential_ones(t *testing.T) {
	// Before: forward sent the body and key only, so a destination that reads headers got none.
	w, copied := headerCopy(t, "tenant", "acme", "source", "prod", "Authorization", "Bearer fake-token", "x-api-key", "fake-key")

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish", Headers: true})

	if err != nil || r.Sent != 1 {
		t.Fatalf("err %v sent %d failed %v", err, r.Sent, r.Failed)
	}
	if got := copied(); len(got) != 3 || got["body"] != "a" || got["tenant"] != "acme" || got["source"] != "flowi" {
		t.Fatalf("copied %v: want the sender's tenant, and the request's own source", got)
	}
	if !slices.Equal(r.LeftOut, []string{"Authorization", "x-api-key"}) {
		t.Fatalf("left out %q", r.LeftOut)
	}
}

func TestStreamsForward_Given_no_headers_option_Then_none_are_copied(t *testing.T) {
	w, copied := headerCopy(t, "tenant", "acme")

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	if err != nil || r.Sent != 1 {
		t.Fatalf("err %v sent %d", err, r.Sent)
	}
	if got := copied(); got["tenant"] != nil {
		t.Fatalf("copied %v", got)
	}
}

func TestStreamsForward_Given_headers_and_a_destination_without_message_headers_Then_it_is_refused_before_listening(t *testing.T) {
	to := newSink(t)
	w, _ := queuedSource(t, to.URL, "a")

	_, _, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish", Headers: true})

	if !errors.Is(err, ErrNoMessageHeaders) {
		t.Fatalf("err %v", err)
	}
	if len(to.texts()) != 0 {
		t.Fatalf("sent %q", to.texts())
	}
}
