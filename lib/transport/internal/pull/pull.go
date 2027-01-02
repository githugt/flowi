// SPDX-License-Identifier: Apache-2.0

// Package pull is the shared shape of the queue-like transports (Pub/Sub,
// SQS, Service Bus): messages are fetched a round at a time, each one's handle
// held, the receive keeps some of them, and when the run ends the kept handles
// are acknowledged (with a Receive.Confirm, those it confirms) and every other handle is given back to the service.
//
// A round is fetched only when the receive wants a message and has none left.
// Before: a goroutine fetched ahead, so a receive that had what it asked for
// had often already asked for more, and abandoned that request; the service
// could still give it the next message, which nobody then saw until the lock
// or visibility timeout ran out.
//
// Skipped messages are held until the end rather than given back at once: an
// immediate give-back would deliver them to this same run again and again.
package pull

import (
	"context"
	"errors"
	"time"

	"github.com/githugt/flowi/lib/transport"
)

// settleTimeout bounds the final acknowledge and give-back calls, which run
// even when the run's own context has ended.
const settleTimeout = 10 * time.Second

// Book remembers the handle (an ack id, a receipt handle, a received message)
// of every message fetched, by message id, and which ones were kept.
type Book[H any] struct {
	handles map[string]H
	order   []string
	kept    map[string]bool
}

// NewBook returns an empty book.
func NewBook[H any]() *Book[H] {
	return &Book[H]{handles: map[string]H{}, kept: map[string]bool{}}
}

// Hold records the handle of a message fetched. A message fetched again keeps
// its place and gets the newer handle.
func (b *Book[H]) Hold(id string, handle H) {
	if _, seen := b.handles[id]; !seen {
		b.order = append(b.order, id)
	}
	b.handles[id] = handle
}

// Kept is how many messages the receive has kept so far, so that a Fetch can ask
// for no more than it still lacks.
func (b *Book[H]) Kept() int { return len(b.kept) }

func (b *Book[H]) keep(id string) { b.kept[id] = true }

// split returns the handles of the kept messages and of all the others, each
// in the order the messages were fetched.
func (b *Book[H]) split() (kept, others []H) {
	for _, id := range b.order {
		if b.kept[id] {
			kept = append(kept, b.handles[id])
		} else {
			others = append(others, b.handles[id])
		}
	}
	return kept, others
}

// Fetch asks the service once, holds the handle of every message it got in
// book, and returns the messages the receive should see (not the run's own, for
// instance, which is still held so that it is given back). No message is not
// the end. ctx ends with the receive. The error is a failed request.
type Fetch[H any] func(ctx context.Context, book *Book[H]) ([]transport.Message, error)

// Settle acknowledges the kept handles and gives the others back. It gets a
// context of its own that outlives the run.
type Settle[H any] func(ctx context.Context, kept, others []H) error

// Collect collects the receive from the rounds fetch gets, then settles. idOf
// names a message the way fetch's Hold calls do. The messages kept are returned
// with any error, including ErrTimeout (the partial list); a settle failure is
// returned only when nothing else failed.
func Collect[H any](ctx context.Context, rc transport.Receive, idOf func(transport.Message) string, fetch Fetch[H], settle Settle[H]) ([]transport.Message, error) {
	book := NewBook[H]()
	next := rc.OnMessage
	rc.OnMessage = func(m transport.Message) {
		book.keep(idOf(m))
		if next != nil {
			next(m)
		}
	}
	kept, err := transport.Collect(ctx, rc, rounds(book, fetch))
	if rc.Confirm != nil && len(kept) > 0 {
		// What is not confirmed is given back with the others.
		confirmed := map[string]bool{}
		for i, ok := range rc.Acknowledge(kept) {
			if ok {
				confirmed[idOf(kept[i])] = true
			}
		}
		book.kept = confirmed
	}

	settleCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer stop()
	keptHandles, others := book.split()
	if serr := settle(settleCtx, keptHandles, others); serr != nil {
		err = errors.Join(err, serr)
	}
	return kept, err
}

// rounds hands out the messages of the last round one by one, and fetches the
// next round once they are used up.
func rounds[H any](book *Book[H], fetch Fetch[H]) func(context.Context) (transport.Message, error) {
	var round []transport.Message
	return func(ctx context.Context) (transport.Message, error) {
		for ctx.Err() == nil {
			if len(round) > 0 {
				m := round[0]
				round = round[1:]
				return m, nil
			}
			var err error
			if round, err = fetch(ctx, book); err != nil && ctx.Err() == nil {
				return transport.Message{}, err
			}
		}
		return transport.Message{}, context.Cause(ctx)
	}
}
