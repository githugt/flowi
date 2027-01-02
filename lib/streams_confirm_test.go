// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
)

// queuedSource is a Redis stream with entries waiting for a consumer group, the workspace whose "listen" reads them and
// the destination its "publish" sends to.
func queuedSource(t *testing.T, server string, bodies ...string) (*Workspace, func() []string) {
	t.Helper()
	m := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: m.Addr(), Protocol: 2, DisableIdentity: true})
	t.Cleanup(func() { _ = rdb.Close() })
	ids := map[string]string{}
	for _, b := range bodies {
		id, err := rdb.XAdd(context.Background(), &goredis.XAddArgs{Stream: "orders", Values: []any{"body", b}}).Result()
		if err != nil {
			t.Fatal(err)
		}
		ids[id] = b
	}
	listen := fmt.Sprintf("id: 01JA00000000000000000000A1\nname: Listen\nversions:\n  \"1\":\n    async:\n      protocol: redis\n      server: \"redis://%s\"\n      channel: orders\n"+
		"      binding:\n        mode: stream\n        group: g\n        consumer: c1\n        start: \"0\"\n      receive:\n        count: %d\n        timeout: 10s\n", m.Addr(), len(bodies))
	w := streamWorkspace(t, map[string]string{"listen": listen, "publish": publishRequest(server)})
	return w, func() []string {
		t.Helper()
		pending, err := rdb.XPendingExt(context.Background(), &goredis.XPendingExtArgs{Stream: "orders", Group: "g", Start: "-", End: "+", Count: 100}).Result()
		if err != nil {
			t.Fatal(err)
		}
		var still []string
		for _, p := range pending {
			still = append(still, ids[p.ID])
		}
		return still
	}
}

func TestStreamsForward_Given_a_source_that_holds_messages_When_they_are_sent_Then_they_are_taken_off_it(t *testing.T) {
	to := newSink(t)
	w, held := queuedSource(t, to.URL, "a", "b")

	c, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	if err != nil {
		t.Fatal(err)
	}
	to.waitFor(t, 2)
	if len(c.Messages) != 2 || r.Sent != 2 || !slices.Equal(to.texts(), []string{"a", "b"}) {
		t.Fatalf("captured %d sent %d got %q", len(c.Messages), r.Sent, to.texts())
	}
	if still := held(); len(still) != 0 {
		t.Fatalf("still on the source: %q", still)
	}
}

func TestStreamsForward_Given_a_destination_that_cannot_be_reached_Then_every_message_stays_on_the_source(t *testing.T) {
	// Before: the messages were taken off the source first, so a destination that was down lost them all.
	w, held := queuedSource(t, "ws://127.0.0.1:1", "a", "b")

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	if err != nil || r.Sent != 0 || len(r.Failed) != 2 {
		t.Fatalf("err %v sent %d failed %+v", err, r.Sent, r.Failed)
	}
	if still := held(); !slices.Equal(still, []string{"a", "b"}) {
		t.Fatalf("still on the source: %q, want both", still)
	}
}

func TestStreamsForward_Given_a_held_message_that_is_not_sent_Then_only_that_one_stays_on_the_source(t *testing.T) {
	// Before: a message left out for carrying a masked secret was taken off the source all the same.
	to := newSink(t)
	w, held := queuedSource(t, to.URL, "ok", "has •••••• in it", "fine")

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	if err != nil || r.Sent != 2 || !slices.Equal(r.Skipped, []int{2}) {
		t.Fatalf("err %v sent %d skipped %v", err, r.Sent, r.Skipped)
	}
	if still := held(); !slices.Equal(still, []string{"has •••••• in it"}) {
		t.Fatalf("still on the source: %q", still)
	}
}

func TestStreamsForward_Given_dry_on_a_source_that_holds_messages_Then_nothing_is_taken_off_it(t *testing.T) {
	// Before: a dry run consumed what it listened to and sent it nowhere.
	to := newSink(t)
	w, held := queuedSource(t, to.URL, "a", "b")

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish", Dry: true})

	if err != nil || r.Sent != 2 || len(to.texts()) != 0 {
		t.Fatalf("err %v would send %d, the destination got %q", err, r.Sent, to.texts())
	}
	if still := held(); !slices.Equal(still, []string{"a", "b"}) {
		t.Fatalf("still on the source: %q, want both", still)
	}
}

func TestStreamsForward_Given_max_below_what_the_request_keeps_Then_the_rest_stays_on_the_source(t *testing.T) {
	// Before: what arrived past Max could be taken off the source and was never sent.
	to := newSink(t)
	w, held := queuedSource(t, to.URL, "a", "b")

	c, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen", Max: 1}, To: "publish"})

	if err != nil || r.Sent != 1 || len(c.Messages) != 1 || c.Stopped != "max" {
		t.Fatalf("err %v sent %d captured %d stopped %q", err, r.Sent, len(c.Messages), c.Stopped)
	}
	if still := held(); slices.Contains(still, "a") {
		t.Fatalf("still on the source: %q, the one sent must not be", still)
	}
}
