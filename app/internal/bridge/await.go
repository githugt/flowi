// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"time"
)

var (
	errStopped = errors.New("Flowi is shutting down") //nolint:staticcheck // shown to the user as written; Flowi is a name
	errFailed  = errors.New("something went wrong inside Flowi; check the log for details")
	errTimeout = errors.New("this took too long")
)

// waiter waits, off the actor, for a result that a view-model posts to a
// channel. Take it (App.watch) before starting the work that fills the channel.
type waiter struct {
	app          *App
	actorFailed  <-chan struct{}
	workerFailed <-chan struct{}
}

// watch returns a waiter that gives up when the actor stops or a function on
// the actor or the worker panics from now on. Before: ~25 bridge methods did
// "<-ch", so a panic in the work or a stopped actor left the window's call
// hanging for good.
func (a *App) watch() waiter {
	return waiter{app: a, actorFailed: a.actor.Failed(), workerFailed: a.worker.Failed()}
}

// await waits for a value on ch, or an error when the actor stops or a
// background call or actor function fails first. A value already in ch wins.
func await[T any](w waiter, ch <-chan T) (T, error) {
	return awaitFor(w, ch, 0)
}

// awaitFor is await with a limit; 0 waits without one.
func awaitFor[T any](w waiter, ch <-chan T, limit time.Duration) (T, error) {
	select {
	case v := <-ch:
		return v, nil
	default:
	}
	var timeout <-chan time.Time
	if limit > 0 {
		t := time.NewTimer(limit)
		defer t.Stop()
		timeout = t.C
	}
	var zero T
	select {
	case v := <-ch:
		return v, nil
	case <-w.app.actor.Stopped():
		return zero, errStopped
	case <-w.actorFailed:
		return zero, errFailed
	case <-w.workerFailed:
		return zero, errFailed
	case <-timeout:
		return zero, errTimeout
	}
}

// awaitErr is await for a channel of errors: a wait that fails returns that error.
func awaitErr(w waiter, ch <-chan error) error {
	err, werr := await(w, ch)
	if werr != nil {
		return werr
	}
	return err
}
