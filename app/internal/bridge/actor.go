// SPDX-License-Identifier: AGPL-3.0-or-later

// Package bridge connects the Svelte front end to the view-models in
// flowi/internal/vm. The view-models expect one "UI goroutine"; here it is
// the Actor. Services expose their methods to the front end, run them on
// the actor, and publish a fresh view (a plain struct) whenever one changes.
package bridge

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/githugt/flowi/app/internal/uithread"
)

// Actor runs functions one at a time, in order, on a single goroutine.
//
// Goroutine ownership: NewActor starts the goroutine; it ends when ctx is
// done. Functions still queued then are dropped, and Do returns without
// having run its function.
type Actor struct {
	inline bool
	mu     sync.Mutex
	queue  []func()
	wake   chan struct{}
	stop   <-chan struct{}
	failed chan struct{} // closed, and replaced, each time a function panics
	gid    atomic.Uint64 // goroutine id of the loop; 0 before it starts and for inline actors

	// An inline actor runs a function on its caller, but one at a time, as the real actor does: a run is followed and
	// the workspace reloads on goroutines of their own. Before: those ran at once, and the race detector caught them.
	// holder is the goroutine running a function now, so a function that calls Do or Post again runs at once.
	inlineMu sync.Mutex
	holder   atomic.Uint64

	// OnPanic, when set, is called (on the actor) with the value of a panic that a queued function raised. Set it
	// before the first Post.
	OnPanic func(recovered any)
}

// NewActor starts an actor that runs until ctx is done.
func NewActor(ctx context.Context) *Actor {
	a := &Actor{wake: make(chan struct{}, 1), stop: ctx.Done(), failed: make(chan struct{})}
	go a.loop()
	return a
}

// NewInlineActor runs every function at once on the caller, in the order
// called. Tests use it, as vm.NewInlineWorker does.
func NewInlineActor() *Actor { return &Actor{inline: true, failed: make(chan struct{})} }

// Failed returns a channel closed when a function on the actor next panics.
func (a *Actor) Failed() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.failed
}

func (a *Actor) fail() {
	a.mu.Lock()
	defer a.mu.Unlock()
	close(a.failed)
	a.failed = make(chan struct{})
}

func (a *Actor) loop() {
	a.gid.Store(uithread.GoroutineID())
	for {
		select {
		case <-a.stop:
			return
		case <-a.wake:
		}
		for f := a.next(); f != nil; f = a.next() {
			a.run(f)
		}
	}
}

// run calls f and keeps the actor alive when f panics. Before: no panic was recovered, so one bad view-model call
// ended the process and the person lost every unsaved edit. The panic is logged with its stack and handed to OnPanic.
func (a *Actor) run(f func()) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("a function on the UI actor panicked", "panic", r, "stack", string(debug.Stack()))
			a.fail()
			if a.OnPanic != nil {
				a.OnPanic(r)
			}
		}
	}()
	f()
}

func (a *Actor) next() func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.queue) == 0 {
		return nil
	}
	f := a.queue[0]
	a.queue = a.queue[1:]
	return f
}

// Post queues f to run on the actor. It is the vm.Poster of the app.
func (a *Actor) Post(f func()) {
	if a.inline {
		a.runInline(f)
		return
	}
	a.mu.Lock()
	a.queue = append(a.queue, f)
	a.mu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default: // a wake-up is already pending; the loop drains the whole queue
	}
}

// runInline runs f on the caller once no other goroutine is running a function of the inline actor.
func (a *Actor) runInline(f func()) {
	id := uithread.GoroutineID()
	if a.holder.Load() == id {
		f()
		return
	}
	a.inlineMu.Lock()
	a.holder.Store(id)
	defer func() {
		a.holder.Store(0)
		a.inlineMu.Unlock()
	}()
	f()
}

// OnActor reports whether the caller is the actor's own goroutine.
func (a *Actor) OnActor() bool {
	id := a.gid.Load()
	return id != 0 && id == uithread.GoroutineID()
}

// Stopped is closed when the actor ends (nil for an inline actor, which never ends).
func (a *Actor) Stopped() <-chan struct{} { return a.stop }

// MarkGuard records the actor's goroutine as the UI goroutine of g.
func (a *Actor) MarkGuard(g *uithread.Guard) {
	if a.inline {
		g.Mark()
		return
	}
	a.Post(g.Mark)
}

// Do runs f on the actor and waits for it. Called from a function the actor
// is running it runs f at once instead of waiting on itself. Before: that call
// queued f behind the running function and waited for it, a silent deadlock.
// It returns without having run f when the actor has stopped.
func (a *Actor) Do(f func()) {
	if a.inline {
		a.runInline(f)
		return
	}
	if a.OnActor() {
		f()
		return
	}
	done := make(chan struct{})
	a.Post(func() {
		defer close(done)
		f()
	})
	select {
	case <-done:
	case <-a.stop:
	}
}
