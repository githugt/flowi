// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "sync"

// tracker is a sync.WaitGroup that may be added to while a Wait is under way, which a WaitGroup forbids when its
// count is zero. The runner and the replayer register their server's waiter from the UI goroutine while Close
// waits on another; a Close that returns first has already cancelled the server, so what registers later ends by
// itself.
type tracker struct {
	mu   sync.Mutex
	cond *sync.Cond
	n    int
}

func (t *tracker) wake() *sync.Cond {
	if t.cond == nil {
		t.cond = sync.NewCond(&t.mu)
	}
	return t.cond
}

// Add registers n more goroutines.
func (t *tracker) Add(n int) {
	t.mu.Lock()
	t.n += n
	t.mu.Unlock()
}

// Done marks one goroutine finished.
func (t *tracker) Done() {
	t.mu.Lock()
	t.n--
	if t.n <= 0 {
		t.wake().Broadcast()
	}
	t.mu.Unlock()
}

// Go runs f on a new goroutine and tracks it.
func (t *tracker) Go(f func()) {
	t.Add(1)
	go func() {
		defer t.Done()
		f()
	}()
}

// Wait blocks until no tracked goroutine is running.
func (t *tracker) Wait() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.n > 0 {
		t.wake().Wait()
	}
}
