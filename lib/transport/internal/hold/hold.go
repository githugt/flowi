// SPDX-License-Identifier: Apache-2.0

// Package hold keeps what each message of a receive is acknowledged with until the receive has been confirmed
// (transport.Receive.Confirm), for the transports that are handed their messages one by one.
package hold

import "github.com/githugt/flowi/lib/transport"

// MaxHeld is how many messages a receive that waits for a confirmation leaves unacknowledged at most.
const MaxHeld = 1000

// Window is how many unacknowledged messages to let the broker hand over for a receive that will be confirmed: as
// many as it keeps (and the run's own), or MaxHeld when that is not known (it listens for a time, or it filters, and
// a message filtered out is held too).
func Window(r transport.Receive) int {
	r = r.Normalized()
	if r.Count > 0 && r.Match == nil && r.Count < MaxHeld {
		return r.Count + 1
	}
	return MaxHeld
}

// Book pairs the messages kept with their handles (a delivery, a received message). Add and the function Watch returns
// may run on different goroutines; Settle is for after both have stopped.
type Book[H any] struct {
	handles []H
	matched []int // which of the messages handed over were kept, in order
	seen    int
}

// Add holds the handle of the next message handed to the collector.
func (b *Book[H]) Add(h H) { b.handles = append(b.handles, h) }

// Watch returns r with its filter noting which messages it keeps. It must be the outermost filter of the receive.
func (b *Book[H]) Watch(r transport.Receive) transport.Receive {
	match := r.Match
	r.Match = func(m transport.Message) (bool, error) {
		n := b.seen
		b.seen++
		ok, err := true, error(nil)
		if match != nil {
			ok, err = match(m)
		}
		if ok && err == nil {
			b.matched = append(b.matched, n)
		}
		return ok, err
	}
	return r
}

// Settle asks r which of the kept messages to acknowledge, and returns the handles of those and of all the others.
func (b *Book[H]) Settle(r transport.Receive, kept []transport.Message) (ack, leave []H) {
	confirmed := r.Acknowledge(kept)
	taken := make([]bool, len(b.handles))
	for i, ok := range confirmed {
		if ok && i < len(b.matched) && b.matched[i] < len(b.handles) {
			taken[b.matched[i]] = true
		}
	}
	for i, h := range b.handles {
		if taken[i] {
			ack = append(ack, h)
		} else {
			leave = append(leave, h)
		}
	}
	return ack, leave
}
