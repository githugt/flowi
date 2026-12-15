// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"sync"
	"time"
)

// firstLoadTimeout bounds how long State waits for a view-model's first load.
const firstLoadTimeout = 5 * time.Second

// firstLoad lets State wait for the view-model's first background load, so
// the first answer is complete. Events cannot stand in for it: one sent
// before the window has registered its handler is lost.
//
// The time limit starts when the workspace is open (see WithOpening): a workspace that takes long to read is waited for,
// not given up on. Before: the workspace was open before the window was.
type firstLoad struct {
	once   sync.Once
	done   chan struct{}
	opened <-chan struct{} // closed when the workspace is open; nil when it was open from the start
}

func newFirstLoad(opened <-chan struct{}) *firstLoad {
	return &firstLoad{done: make(chan struct{}), opened: opened}
}

// mark records that the view-model has loaded (call it from its OnChange).
func (f *firstLoad) mark() { f.once.Do(func() { close(f.done) }) }

// wait blocks until the first load, or the timeout. Call it off the actor.
func (f *firstLoad) wait() {
	if f.opened != nil {
		<-f.opened
	}
	select {
	case <-f.done:
	case <-time.After(firstLoadTimeout):
	}
}
