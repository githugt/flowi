// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/serve/replay"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// uiQueue stands in for the UI goroutine: posted functions wait until the
// test runs them, so the test never races the vm's own goroutines.
type uiQueue struct{ posted chan func() }

func newUIQueue() (*uiQueue, *vm.Worker) {
	q := &uiQueue{posted: make(chan func(), 64)}
	return q, vm.NewWorker(func(f func()) { q.posted <- f })
}

// run executes n posted functions (blocking until they arrive).
func (q *uiQueue) run(n int) {
	for range n {
		(<-q.posted)()
	}
}

func startReplayer(t *testing.T, b *vmtest.Backend) (*vm.Replayer, *uiQueue) {
	t.Helper()
	q, w := newUIQueue()
	r := vm.NewReplayer(b, w)
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() { r.Close(); close(closed) }()
		for { // keep acting as the UI goroutine until the replayer has finished posting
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

func TestReplayer_Start_should_serve_only_the_replayer_with_the_form_values(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	r.Start(vm.ReplayerForm{Addr: "127.0.0.1:9000", Latency: "250ms", Sequence: true, CORS: true})
	if r.State() != vm.ReplayerStarting {
		t.Fatalf("state %v", r.State())
	}
	q.run(1)

	if r.State() != vm.ReplayerRunning || r.Addr() != "127.0.0.1:9000" || len(r.Notes()) != 1 || r.Err() != "" {
		t.Fatalf("state %v addr %q notes %v err %q", r.State(), r.Addr(), r.Notes(), r.Err())
	}
	o := b.ServedWith[0]
	if o.ReplayAddr != "127.0.0.1:9000" || o.Latency.String() != "250ms" || !o.Sequence || !o.CORS || !o.NoTriggers || !o.NoSchedules || o.NoReplay {
		t.Fatalf("served with %+v", o)
	}
}

func TestReplayer_Start_Given_a_bad_latency_Then_says_so_and_does_not_start(t *testing.T) {
	b := &vmtest.Backend{}
	r, _ := startReplayer(t, b)

	r.Start(vm.ReplayerForm{Latency: "soon"})

	if r.State() != vm.ReplayerStopped || r.Err() == "" || len(b.ServedWith) != 0 {
		t.Fatalf("state %v err %q served %d", r.State(), r.Err(), len(b.ServedWith))
	}
}

func TestReplayer_Start_Given_the_server_cannot_start_Then_shows_why(t *testing.T) {
	b := &vmtest.Backend{ServeErr: errors.New("replayer: listen tcp 127.0.0.1:8525: address already in use")}
	r, q := startReplayer(t, b)

	r.Start(vm.ReplayerForm{})
	q.run(1)

	if r.State() != vm.ReplayerStopped || r.Err() == "" {
		t.Fatalf("state %v err %q", r.State(), r.Err())
	}
}

func TestReplayer_should_collect_traffic_newest_last_and_clear_it(t *testing.T) {
	log := replay.NewLog(10)
	b := &vmtest.Backend{ServeLog: log}
	r, q := startReplayer(t, b)
	r.Start(vm.ReplayerForm{})
	q.run(1)

	log.Add(replay.Entry{Method: "GET", Path: "/a", Status: 200})
	log.Add(replay.Entry{Method: "POST", Path: "/b", Status: 404})
	q.run(2)
	got := r.Entries()
	r.Clear()

	if len(got) != 2 || got[0].Path != "/a" || got[1].Status != 404 {
		t.Fatalf("entries %+v", got)
	}
	if len(r.Entries()) != 0 {
		t.Fatal("Clear left entries")
	}
}

func TestReplayer_should_keep_only_the_newest_entries(t *testing.T) {
	log := replay.NewLog(10000)
	b := &vmtest.Backend{ServeLog: log}
	r, q := startReplayer(t, b)
	r.Start(vm.ReplayerForm{})
	q.run(1)

	// A subscriber's buffer is small and Add never blocks, so feed it in
	// batches the UI queue can take.
	const total, batch = vm.MaxReplayerEntries + 5, 50
	for sent := 0; sent < total; {
		n := min(batch, total-sent)
		for i := range n {
			log.Add(replay.Entry{Seq: sent + i, Path: "/x"})
		}
		q.run(n)
		sent += n
	}

	got := r.Entries()
	if len(got) != vm.MaxReplayerEntries || got[len(got)-1].Seq != vm.MaxReplayerEntries+5 {
		t.Fatalf("%d entries, last seq %d", len(got), got[len(got)-1].Seq)
	}
}

func TestReplayer_Stop_should_drain_then_report_stopped(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)
	r.Start(vm.ReplayerForm{})
	q.run(1)

	r.Stop()
	stopping := r.State()
	q.run(1)

	if stopping != vm.ReplayerStopping || r.State() != vm.ReplayerStopped || r.Err() != "" {
		t.Fatalf("stopping %v then %v err %q", stopping, r.State(), r.Err())
	}
}

func TestReplayer_should_report_a_forced_stop_only_as_a_note_not_an_error(t *testing.T) {
	b := &vmtest.Backend{ServeWait: flowi.ErrShutdownTimeout}
	r, q := startReplayer(t, b)
	r.Start(vm.ReplayerForm{})
	q.run(1)

	r.Stop()
	q.run(1)

	if r.State() != vm.ReplayerStopped || r.Err() != "" {
		t.Fatalf("state %v err %q", r.State(), r.Err())
	}
}

func TestReplayer_should_show_a_server_that_died_on_its_own(t *testing.T) {
	b := &vmtest.Backend{ServeWait: errors.New("replayer: accept failed")}
	r, q := startReplayer(t, b)
	r.Start(vm.ReplayerForm{})
	q.run(1)

	r.Stop()
	q.run(1)

	if r.Err() == "" {
		t.Fatal("a failure while serving was hidden")
	}
}

func TestReplayer_LoadDefaults_should_fill_the_form_from_settings(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	r.LoadDefaults()
	q.run(1)

	if f := r.Form(); f.Addr != "127.0.0.1:8525" || f.Latency != "" {
		t.Fatalf("form %+v", f)
	}
}

func TestReplayer_Start_twice_should_start_once(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	r.Start(vm.ReplayerForm{})
	r.Start(vm.ReplayerForm{})
	q.run(1)

	if len(b.ServedWith) != 1 {
		t.Fatalf("served %d times", len(b.ServedWith))
	}
}

func TestReplayer_Start_should_forward_as_the_form_says(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	r.Start(vm.ReplayerForm{Addr: "127.0.0.1:9000", Forward: "save", ForwardTo: "  https://api.example.com/v1 ",
		ForwardOnly: "https://a.test, https://b.test ,", Env: "dev"})
	q.run(1)

	o := b.ServedWith[0]
	if r.State() != vm.ReplayerRunning || o.Forward != "save" || o.ForwardTo != "https://api.example.com/v1" ||
		len(o.ForwardOnly) != 2 || o.ForwardOnly[1] != "https://b.test" || o.ForwardEnv != "dev" {
		t.Fatalf("state %v, served with %+v", r.State(), b.ServedWith)
	}
}

func TestReplayer_Start_Given_an_upstream_that_is_not_a_web_address_Then_says_so_and_does_not_start(t *testing.T) {
	for _, bad := range []string{"api.example.com", "ftp://api.example.com", "https://"} {
		b := &vmtest.Backend{}
		r, _ := startReplayer(t, b)

		r.Start(vm.ReplayerForm{Forward: "pass", ForwardTo: bad})

		if r.State() != vm.ReplayerStopped || r.Err() == "" || len(b.ServedWith) != 0 {
			t.Fatalf("%q: state %v err %q served %d", bad, r.State(), r.Err(), len(b.ServedWith))
		}
	}
}

func TestReplayer_Start_Given_CORS_and_an_upstream_Then_refuses_before_starting(t *testing.T) {
	b := &vmtest.Backend{}
	r, _ := startReplayer(t, b)

	r.Start(vm.ReplayerForm{CORS: true, Forward: "pass", ForwardTo: "https://api.example.com"})

	if r.State() != vm.ReplayerStopped || r.Err() == "" || len(b.ServedWith) != 0 {
		t.Fatalf("state %v err %q", r.State(), r.Err())
	}
}

func TestReplayer_Start_Given_fault_fields_Then_the_percentages_become_rates_and_the_jitter_a_duration(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	// Act
	r.Start(vm.ReplayerForm{FaultErrorPercent: "20", FaultStatus: "502", FaultDropPercent: "5", FaultJitter: "300ms"})
	q.run(1)

	// Assert
	f := b.ServedWith[0].Faults
	if f.ErrorRate != 0.2 || f.ErrorStatus != 502 || f.DropRate != 0.05 || f.Jitter.String() != "300ms" {
		t.Fatalf("faults %+v", f)
	}
}

func TestReplayer_Start_Given_a_bad_fault_value_Then_it_says_which_field_and_does_not_start(t *testing.T) {
	for name, form := range map[string]vm.ReplayerForm{
		"error percent text":      {FaultErrorPercent: "lots"},
		"error percent over 100":  {FaultErrorPercent: "120"},
		"drop percent negative":   {FaultDropPercent: "-1"},
		"status not a number":     {FaultErrorPercent: "10", FaultStatus: "oops"},
		"jitter not a duration":   {FaultJitter: "soon"},
		"rates over 100 together": {FaultErrorPercent: "70", FaultDropPercent: "40"},
	} {
		t.Run(name, func(t *testing.T) {
			b := &vmtest.Backend{}
			r, _ := startReplayer(t, b)

			r.Start(form)

			if r.State() != vm.ReplayerStopped || r.Err() == "" || len(b.ServedWith) != 0 {
				t.Fatalf("state %v err %q served %d", r.State(), r.Err(), len(b.ServedWith))
			}
		})
	}
}

func TestReplayer_Start_Given_an_api_but_forwarding_off_Then_refuses(t *testing.T) {
	b := &vmtest.Backend{}
	r, _ := startReplayer(t, b)

	r.Start(vm.ReplayerForm{ForwardOnly: "https://a.test"})

	if r.State() != vm.ReplayerStopped || r.Err() == "" || len(b.ServedWith) != 0 {
		t.Fatalf("state %v err %q", r.State(), r.Err())
	}
}

func TestReplayer_Start_Given_a_har_file_Then_it_goes_with_the_options_in_any_mode(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	r.Start(vm.ReplayerForm{RecordHAR: " /tmp/s.har "})
	q.run(1)

	if len(b.ServedWith) != 1 || b.ServedWith[0].RecordHAR != "/tmp/s.har" {
		t.Fatalf("served %+v", b.ServedWith)
	}
}

func TestReplayer_Given_a_restart_Then_call_numbers_do_not_repeat(t *testing.T) {
	// Before: each run's log counted from 1, so after Stop and Start old and new calls shared numbers and opening
	// one showed the other's headers and body.
	first := replay.NewLog(10)
	b := &vmtest.Backend{ServeLog: first}
	r, q := startReplayer(t, b)
	r.Start(vm.ReplayerForm{})
	q.run(1)
	first.Add(replay.Entry{Path: "/old-1"})
	first.Add(replay.Entry{Path: "/old-2"})
	q.run(2)
	r.Stop()
	q.run(1)

	b.Mu.Lock()
	b.ServeLog = replay.NewLog(10) // the new server has a new log that counts from 1
	second := b.ServeLog
	b.Mu.Unlock()
	r.Start(vm.ReplayerForm{})
	q.run(1)
	second.Add(replay.Entry{Path: "/new-1"})
	q.run(1)

	seen := map[int]string{}
	for _, e := range r.Entries() {
		if other, dup := seen[e.Seq]; dup {
			t.Fatalf("number %d is used by %s and %s", e.Seq, other, e.Path)
		}
		seen[e.Seq] = e.Path
	}
	if got, ok := r.Entry(3); !ok || got.Path != "/new-1" {
		t.Fatalf("call 3 is %+v (found %v), want the new call", got, ok)
	}
}

// settleClose runs Close on its own goroutine and acts as the UI goroutine until it returns.
func (q *uiQueue) settleClose(closeFn func()) {
	closed := make(chan struct{})
	go func() { closeFn(); close(closed) }()
	for {
		select {
		case f := <-q.posted:
			f()
		case <-closed:
			return
		}
	}
}

func TestReplayer_Close_Given_it_is_still_starting_Then_the_server_is_stopped_and_it_ends_stopped(t *testing.T) {
	// Before: the cancel func was stored only once the server ran, so Close during Starting stopped nothing and the
	// server stayed up; Close also read the field from a goroutine that was not the UI's.
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)
	r.Start(vm.ReplayerForm{})

	q.settleClose(r.Close)
	for r.State() != vm.ReplayerStopped {
		q.run(1)
	}

	if r.State() != vm.ReplayerStopped {
		t.Fatalf("state %v", r.State())
	}
}

func TestReplayer_Start_Given_it_was_closed_Then_does_not_start(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)
	q.settleClose(r.Close)

	r.Start(vm.ReplayerForm{})

	if r.State() != vm.ReplayerStopped || len(b.ServedWith) != 0 {
		t.Fatalf("state %v, served %d times", r.State(), len(b.ServedWith))
	}
}

// Before: the replayer screen had no Strict switch, so a call that broke the API description was answered as usual.
func TestReplayer_Start_Given_strict_Then_it_is_served_strict(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	r.Start(vm.ReplayerForm{Addr: "127.0.0.1:0", Strict: true})
	q.run(1)

	if len(b.ServedWith) != 1 || !b.ServedWith[0].Strict {
		t.Fatalf("served with %+v", b.ServedWith)
	}
}

func TestReplayer_Start_Given_strict_with_forwarding_Then_says_so_and_does_not_start(t *testing.T) {
	b := &vmtest.Backend{}
	r, _ := startReplayer(t, b)

	r.Start(vm.ReplayerForm{Strict: true, Forward: "pass", ForwardTo: "https://api.example.com"})

	if r.State() != vm.ReplayerStopped || r.Err() == "" || len(b.ServedWith) != 0 {
		t.Fatalf("state %v err %q served %d", r.State(), r.Err(), len(b.ServedWith))
	}
}

func TestReplayer_Start_Given_a_cut_rate_and_a_body_speed_Then_they_reach_the_server(t *testing.T) {
	// Before: a body could not be cut short or slowed down.
	b := &vmtest.Backend{}
	r, q := startReplayer(t, b)

	r.Start(vm.ReplayerForm{FaultCutPercent: "10", FaultBodyRate: "2000"})
	q.run(1)

	if f := b.ServedWith[0].Faults; f.CutRate != 0.1 || f.BodyRate != 2000 {
		t.Fatalf("faults %+v", f)
	}
}

func TestReplayer_Start_Given_a_body_speed_that_is_not_a_number_Then_it_does_not_start_and_says_which_box(t *testing.T) {
	b := &vmtest.Backend{}
	r, _ := startReplayer(t, b)

	r.Start(vm.ReplayerForm{FaultBodyRate: "fast"})

	if r.State() != vm.ReplayerStopped || !strings.Contains(r.Err(), "body speed") {
		t.Fatalf("state %v err %q", r.State(), r.Err())
	}
}
