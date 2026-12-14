// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"sync/atomic"
	"testing"
)

// Before: a view that had not changed was sent again whole.
func TestDedupeEmit_Given_the_same_view_twice_Then_it_is_sent_once_and_a_notice_every_time(t *testing.T) {
	var sent []string
	emit := DedupeEmit(func(name string, data any) {
		b, _ := json.Marshal(data)
		sent = append(sent, name+string(b))
	})

	emit("panels", map[string]int{"a": 1})
	emit("panels", map[string]int{"a": 1})
	emit("panels", map[string]int{"a": 2})
	emit("notice", "x")
	emit("notice", "x")

	want := []string{`panels{"a":1}`, `panels{"a":2}`, `notice"x"`, `notice"x"`}
	if len(sent) != len(want) {
		t.Fatalf("sent %v", sent)
	}
	for i := range want {
		if sent[i] != want[i] {
			t.Fatalf("sent %v", sent)
		}
	}
}

func TestDedupeEmit_Given_a_per_tab_view_twice_Then_it_is_sent_both_times(t *testing.T) {
	// A flow run view sent again after its flow view replaced the held run must reach the window.
	sent := 0
	emit := DedupeEmit(func(string, any) { sent++ })

	for _, name := range []string{"flowrun", "flowrun", "request", "request", "flow", "flow", "environment", "environment"} {
		emit(name, map[string]string{"node": "n1"})
	}

	if sent != 8 {
		t.Fatalf("sent %d, want 8", sent)
	}
}

// Before: every log line or proxied call sent a whole view.
func TestThrottle_Given_a_burst_of_calls_Then_one_runs_at_once_and_one_trails(t *testing.T) {
	ctx := t.Context()
	a := NewActor(ctx)
	var n atomic.Int32
	done := make(chan struct{}, 8)
	th := newThrottle(a, 20_000_000, func() { n.Add(1); done <- struct{}{} }) // 20 ms

	a.Do(func() {
		for range 50 {
			th.Call()
		}
	})
	<-done
	<-done // the trailing run
	a.Do(func() {})

	if n.Load() != 2 {
		t.Fatalf("sends %d, want 2", n.Load())
	}
}
