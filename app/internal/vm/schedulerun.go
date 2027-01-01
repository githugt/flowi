// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	flowi "github.com/githugt/flowi/lib"
)

// ScheduleRunnerState is where the schedule runner is in its life.
type ScheduleRunnerState int

// States.
const (
	ScheduleStopped ScheduleRunnerState = iota
	ScheduleStarting
	ScheduleRunning
	ScheduleStopping
)

// UpcomingRun is when a schedule fires next.
type UpcomingRun struct {
	Name string
	At   time.Time
}

// ScheduleRunner runs the schedules (and the HTTP triggers, when a token
// exists) of `flowi serve` inside the app, so a schedule fires while the
// window is open. The replayer is not part of it: it has its own screen.
// Schedules fire only while it runs, and `flowi serve` does the same without a
// window.
//
// State changes happen on the UI goroutine. Goroutine ownership: Start
// launches one goroutine that waits for the server to finish; Close waits for
// it.
type ScheduleRunner struct {
	b  ServingBackend
	w  *Worker
	wg tracker

	state    ScheduleRunnerState
	err      string
	notes    []string
	upcoming []UpcomingRun
	trigger  string
	cancelMu sync.Mutex // Close reads cancel off the UI goroutine
	cancel   context.CancelFunc
	restart  bool // Restart was asked while running: start again when the stop is done
	closed   atomic.Bool
	onChange []func()
}

// NewScheduleRunner returns a stopped runner.
func NewScheduleRunner(b ServingBackend, w *Worker) *ScheduleRunner {
	return &ScheduleRunner{b: b, w: w}
}

// OnChange registers f to run (on the UI goroutine) after anything changes.
func (r *ScheduleRunner) OnChange(f func()) { r.onChange = append(r.onChange, f) }

func (r *ScheduleRunner) changed() {
	for _, f := range r.onChange {
		f()
	}
}

// State is the runner's state.
func (r *ScheduleRunner) State() ScheduleRunnerState { return r.state }

// Err is the last problem, or "".
func (r *ScheduleRunner) Err() string { return r.err }

// Notes say what is off or unusual: triggers without a token, skipped schedules.
func (r *ScheduleRunner) Notes() []string { return r.notes }

// Upcoming is when each schedule fires next, while the runner runs.
func (r *ScheduleRunner) Upcoming() []UpcomingRun { return r.upcoming }

// TriggerAddr is where HTTP triggers listen while the runner runs; "" otherwise.
func (r *ScheduleRunner) TriggerAddr() string { return r.trigger }

// setCancel stores the func that stops the server, or nil; cancelFunc reads it from any goroutine.
func (r *ScheduleRunner) setCancel(c context.CancelFunc) {
	r.cancelMu.Lock()
	r.cancel = c
	r.cancelMu.Unlock()
}

func (r *ScheduleRunner) cancelFunc() context.CancelFunc {
	r.cancelMu.Lock()
	defer r.cancelMu.Unlock()
	return r.cancel
}

// Start starts the schedules. Starting twice, or while stopping, does nothing.
func (r *ScheduleRunner) Start() {
	if r.state != ScheduleStopped || r.closed.Load() {
		return
	}
	r.err = ""
	r.state = ScheduleStarting
	r.changed()
	ctx, cancel := context.WithCancel(context.Background())
	// Before: the cancel func was stored only once the server ran, so Close while it was starting could not stop it
	// and the server leaked; Close also read the field from another goroutine.
	r.setCancel(cancel)
	type started struct {
		srv Serving
		err error
	}
	r.wg.Add(1) // Close waits for the start to finish, so it can stop a server that comes up after it
	RunFail(r.w, func() started {
		defer r.wg.Done()
		o := r.b.ServeDefaults()
		o.NoReplay = true
		srv, err := r.b.Serve(ctx, o)
		if err == nil && r.closed.Load() {
			cancel()
			_ = srv.Wait()
			return started{err: errRunnerClosed}
		}
		return started{srv, err}
	}, func(s started) {
		if s.err != nil {
			cancel()
			r.setCancel(nil)
			r.restart = false
			r.state = ScheduleStopped
			if !errors.Is(s.err, errRunnerClosed) {
				r.err = ErrorText(s.err)
			}
			r.changed()
			return
		}
		r.running(cancel, s.srv)
	}, func(err error) {
		cancel()
		r.setCancel(nil)
		r.state, r.err = ScheduleStopped, ErrorText(err)
		r.changed()
	})
}

var errRunnerClosed = errors.New("the schedule runner was closed")

func (r *ScheduleRunner) running(cancel context.CancelFunc, srv Serving) {
	r.state, r.notes, r.trigger = ScheduleRunning, screenNotes(srv.Notes()), srv.TriggerAddr()
	r.setCancel(cancel)
	for _, u := range srv.Upcoming() {
		r.upcoming = append(r.upcoming, UpcomingRun{Name: u.Name, At: u.At})
	}
	r.changed()
	r.wg.Go(func() {
		err := srv.Wait()
		r.w.Post(func() { r.stopped(err) })
	})
	// A Restart or a Close that came while it was starting: the server just started has the old settings, so stop it
	// (stopped starts it again for a restart).
	if r.restart || r.closed.Load() {
		r.Stop()
	}
}

// screenNotes is the server's notes without what the screen says itself: it shows that triggers are off and makes the
// token with a button, so the note that names a command for it is left out.
func screenNotes(notes []string) []string {
	return slices.DeleteFunc(slices.Clone(notes), func(n string) bool { return n == flowi.NoteNoTriggerToken })
}

func (r *ScheduleRunner) stopped(err error) {
	r.state, r.notes, r.upcoming, r.trigger = ScheduleStopped, nil, nil, ""
	r.setCancel(nil)
	// A forced stop is the shutdown timeout doing its job, not a failure.
	if err != nil && !errors.Is(err, flowi.ErrShutdownTimeout) {
		r.err = ErrorText(err)
	}
	r.changed()
	if r.restart {
		r.restart = false
		r.Start()
	}
}

// Restart makes a running runner pick up what changed: it stops (runs in progress finish first) and starts again.
// Before, the jobs and the trigger token were fixed when the server started, so removing, editing or adding a
// schedule changed the rows and not what fired, and a token made after a leak did not revoke the old one. A runner
// that is not running stays as it is.
func (r *ScheduleRunner) Restart() {
	if r.state == ScheduleStarting {
		r.restart = true // running() applies it: Before, a Restart while starting was dropped and the old settings stayed
		return
	}
	if r.state != ScheduleRunning {
		return
	}
	r.restart = true
	r.Stop()
}

// Stop asks the runner to stop; runs in progress finish first.
func (r *ScheduleRunner) Stop() {
	cancel := r.cancelFunc()
	if r.state != ScheduleRunning || cancel == nil {
		return
	}
	r.state = ScheduleStopping
	cancel()
	r.changed()
}

// Close stops the runner and waits for it; the app calls it on shutdown, off
// the UI goroutine.
func (r *ScheduleRunner) Close() {
	r.closed.Store(true) // a restart that is waiting for the stop must not start a server nobody will close
	if c := r.cancelFunc(); c != nil {
		c()
	}
	r.wg.Wait()
}
