// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
	flowi "github.com/githugt/flowi/lib"
)

func startScheduleRunner(t *testing.T, b *vmtest.Backend) (*vm.ScheduleRunner, *uiQueue) {
	t.Helper()
	q, w := newUIQueue()
	r := vm.NewScheduleRunner(b, w)
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() { r.Close(); close(closed) }()
		for {
			select {
			case f := <-q.posted:
				f()
			case <-closed:
				return
			}
		}
	})
	return r, q
}

func TestScheduleRunner_Start_should_serve_schedules_and_triggers_without_the_replayer(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startScheduleRunner(t, b)

	r.Start()
	if r.State() != vm.ScheduleStarting {
		t.Fatalf("state %v", r.State())
	}
	q.run(1)

	o := b.ServedWith[0]
	if r.State() != vm.ScheduleRunning || !o.NoReplay || o.NoTriggers || o.NoSchedules {
		t.Fatalf("state %v, served with %+v", r.State(), o)
	}
	if up := r.Upcoming(); len(up) != 1 || up[0].Name != "nightly" || r.TriggerAddr() == "" {
		t.Fatalf("upcoming %+v, triggers on %q", up, r.TriggerAddr())
	}
}

func TestScheduleRunner_Start_Given_no_trigger_token_Then_the_note_naming_a_command_is_left_out(t *testing.T) {
	// Before: the Schedules screen said to make a token with "flowi serve tokens new", above its own New token button.
	b := &vmtest.Backend{ServeNotes: []string{flowi.NoteNoTriggerToken, "skipped a schedule"}}
	r, q := startScheduleRunner(t, b)

	r.Start()
	q.run(1)

	if got := r.Notes(); !slices.Equal(got, []string{"a note", "skipped a schedule"}) {
		t.Fatalf("notes %v", got)
	}
}

func TestScheduleRunner_Stop_should_end_the_run_and_forget_what_was_upcoming(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startScheduleRunner(t, b)
	r.Start()
	q.run(1)

	r.Stop()
	stopping := r.State()
	q.run(1) // the waiter reports the stop

	if stopping != vm.ScheduleStopping || r.State() != vm.ScheduleStopped || len(r.Upcoming()) != 0 || r.Err() != "" {
		t.Fatalf("stopping %v, then %v, upcoming %+v, err %q", stopping, r.State(), r.Upcoming(), r.Err())
	}
}

func TestScheduleRunner_Start_Given_the_server_cannot_start_Then_shows_why(t *testing.T) {
	b := &vmtest.Backend{ServeErr: errors.New("address already in use")}
	r, q := startScheduleRunner(t, b)

	r.Start()
	q.run(1)

	if r.State() != vm.ScheduleStopped || r.Err() == "" {
		t.Fatalf("state %v err %q", r.State(), r.Err())
	}
}

func TestScheduleRunner_Restart_Given_a_running_runner_Then_it_stops_and_starts_again_with_what_changed(t *testing.T) {
	// Before: the jobs and the token were fixed at Start, so a removed schedule kept firing and a rotated token kept working.
	b := &vmtest.Backend{}
	r, q := startScheduleRunner(t, b)
	r.Start()
	q.run(1)

	r.Restart()
	stopping := r.State()
	q.run(1) // the waiter reports the stop, and the runner starts again
	q.run(1) // the new server is up

	if stopping != vm.ScheduleStopping || r.State() != vm.ScheduleRunning || len(b.ServedWith) != 2 {
		t.Fatalf("while stopping %v, now %v, started %d times", stopping, r.State(), len(b.ServedWith))
	}
}

func TestScheduleRunner_Restart_Given_a_stopped_runner_Then_it_stays_stopped(t *testing.T) {
	b := &vmtest.Backend{}
	r, _ := startScheduleRunner(t, b)

	r.Restart()

	if r.State() != vm.ScheduleStopped || len(b.ServedWith) != 0 {
		t.Fatalf("state %v, started %d times", r.State(), len(b.ServedWith))
	}
}

func TestScheduleRunner_Restart_Given_it_is_still_starting_Then_it_restarts_once_up(t *testing.T) {
	// Before: Restart was ignored while Starting, so the server came up with the settings from before the change.
	b := &vmtest.Backend{}
	r, q := startScheduleRunner(t, b)
	r.Start()

	r.Restart()
	q.run(1) // the first server is up, and stops at once
	stopping := r.State()
	q.run(1) // the waiter reports the stop, and the runner starts again
	q.run(1) // the new server is up

	if stopping != vm.ScheduleStopping || r.State() != vm.ScheduleRunning || len(b.ServedWith) != 2 {
		t.Fatalf("while stopping %v, now %v, started %d times", stopping, r.State(), len(b.ServedWith))
	}
}

func TestScheduleRunner_Close_Given_it_is_still_starting_Then_the_server_is_stopped_and_it_ends_stopped(t *testing.T) {
	// Before: the cancel func was stored only once the server ran, so Close during Starting stopped nothing.
	b := &vmtest.Backend{}
	r, q := startScheduleRunner(t, b)
	r.Start()

	q.settleClose(r.Close)
	for r.State() != vm.ScheduleStopped {
		q.run(1)
	}

	if r.State() != vm.ScheduleStopped {
		t.Fatalf("state %v", r.State())
	}
}
