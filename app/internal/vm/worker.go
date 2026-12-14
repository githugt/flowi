// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
)

// Poster runs a function on the UI goroutine (the app posts it to its UI thread; tests
// may run it directly).
type Poster func(func())

// Worker runs backend calls off the UI goroutine and posts their results
// back.
//
// Goroutine ownership: Run starts one goroutine per call; it ends after
// posting the result. Wait blocks until every started call has posted.
type Worker struct {
	post   Poster
	inline bool // tests: run work and result on the caller, in order
	wg     sync.WaitGroup

	mu     sync.Mutex
	failed chan struct{} // closed, and replaced, each time a call panics
}

// NewWorker returns a worker posting results with post.
func NewWorker(post Poster) *Worker { return &Worker{post: post, failed: make(chan struct{})} }

// NewInlineWorker runs every call's work and result on the calling
// goroutine, at once. Headless tests use it: they act as the UI goroutine
// themselves, so results must not arrive from another goroutine.
func NewInlineWorker() *Worker { return NewInlineWorkerPosting(func(f func()) { f() }) }

// NewInlineWorkerPosting is an inline worker whose posts, such as a reload from the file watcher, go through post. The
// app's tests pass their inline actor, so a post from another goroutine waits its turn as it would in the app.
func NewInlineWorkerPosting(post Poster) *Worker {
	return &Worker{post: post, inline: true, failed: make(chan struct{})}
}

// Failed returns a channel that is closed when a background call next panics.
// A caller that waits for a result a call would have posted takes it before it
// starts the call, and stops waiting when it closes.
func (w *Worker) Failed() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.failed
}

func (w *Worker) fail() {
	w.mu.Lock()
	defer w.mu.Unlock()
	close(w.failed)
	w.failed = make(chan struct{})
}

// Run calls work on a new goroutine and then done with its result on the
// UI goroutine (inline workers: both at once on the caller). When work
// panics, done is not called, so the screen keeps the state it had; use
// RunFail to hear about it.
func Run[R any](w *Worker, work func() R, done func(R)) { RunFail(w, work, done, nil) }

// RunFail is Run that also calls fail, on the UI goroutine, with an error when
// work panics. Before: a panic was logged and nothing else happened, so anyone
// waiting for the result waited forever.
func RunFail[R any](w *Worker, work func() R, done func(R), fail func(error)) {
	if w.inline {
		done(work())
		return
	}
	w.wg.Go(func() {
		var r R
		if err := safely(work, &r); err != nil {
			w.fail()
			if fail != nil {
				w.post(func() { fail(err) })
			}
			return
		}
		w.post(func() { done(r) })
	})
}

// safely stores work's result in r; a panic is logged with its stack and returned as an error.
func safely[R any](work func() R, r *R) (err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("a background call panicked", "panic", p, "stack", string(debug.Stack()))
			err = fmt.Errorf("a background call failed: %v", p)
		}
	}()
	*r = work()
	return nil
}

// Post runs f on the UI goroutine.
func (w *Worker) Post(f func()) { w.post(f) }

// Wait blocks until every call started so far has posted its result.
func (w *Worker) Wait() { w.wg.Wait() }
