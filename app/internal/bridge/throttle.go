// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"sync"
	"time"
)

// throttle runs a send at most once per interval, latest wins: a call inside the interval is owed one trailing run,
// and any number of calls inside it are covered by that one.
//
// Before: panels and the replayer sent a whole view for every log line or proxied call.
//
// With an inline actor (tests) every call runs at once.
type throttle struct {
	actor *Actor
	every time.Duration
	send  func() // runs on the actor

	mu       sync.Mutex
	last     time.Time
	trailing *time.Timer
}

func newThrottle(a *Actor, every time.Duration, send func()) *throttle {
	return &throttle{actor: a, every: every, send: send}
}

// Call asks for a send; it runs on the actor, so call it from there.
func (t *throttle) Call() {
	if t.actor.inline {
		t.send()
		return
	}
	t.mu.Lock()
	wait := t.every - time.Since(t.last)
	if wait > 0 {
		if t.trailing == nil {
			t.trailing = time.AfterFunc(wait, t.owed)
		}
		t.mu.Unlock()
		return
	}
	if t.trailing != nil {
		t.trailing.Stop()
		t.trailing = nil
	}
	t.last = time.Now()
	t.mu.Unlock()
	t.send()
}

// owed sends the view that Call held back, unless a later call has carried it.
func (t *throttle) owed() {
	t.actor.Post(func() {
		t.mu.Lock()
		due := t.trailing != nil
		t.trailing = nil
		if due {
			t.last = time.Now()
		}
		t.mu.Unlock()
		if due {
			t.send()
		}
	})
}
