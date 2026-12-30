// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestCapture_Given_a_send_under_way_When_the_person_stops_it_Then_the_report_says_which_were_sent_and_which_were_left(t *testing.T) {
	// Before: n/a. Stop on a send is how a person ends a long send; no test pressed it.
	f := newCaptureFixture(t)
	f.recorded(t, "a", "b", "c", "d")
	f.streams.StreamBefore = func(i int) {
		if i == 2 {
			f.c.CancelSend()
		}
	}

	err := f.c.Send(vm.SendSpec{To: "orders/sink"})

	rep := f.c.Report()
	if err != nil || rep == nil || rep.Sent != 2 || rep.Left != 2 || rep.Problem != "Stopped before every message was sent." {
		t.Fatalf("err %v report %+v", err, rep)
	}
	if rep.Lines[0].Result != vm.SendSent || rep.Lines[2].Result != vm.SendNot || rep.Lines[3].Result != vm.SendNot {
		t.Errorf("lines %+v", rep.Lines)
	}
	if f.c.Busy() != "" {
		t.Errorf("still busy: %q", f.c.Busy())
	}
}

func TestCapture_Given_a_send_under_way_When_the_recording_is_discarded_Then_the_send_is_stopped_and_no_report_comes_back(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a", "b", "c")
	f.streams.StreamBefore = func(i int) {
		if i == 1 {
			f.c.Discard()
		}
	}

	_ = f.c.Send(vm.SendSpec{To: "orders/sink"})

	if f.c.Report() != nil || f.c.Phase() != vm.CaptureIdle || f.c.Busy() != "" || f.c.Count() != 0 {
		t.Errorf("report %+v phase %q busy %q count %d", f.c.Report(), f.c.Phase(), f.c.Busy(), f.c.Count())
	}
}

func TestCapture_Given_no_send_When_stop_or_dismiss_is_pressed_Then_nothing_happens(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")
	changes := 0
	f.c.OnChange(func() { changes++ })

	f.c.CancelSend()
	f.c.DismissReport()

	if changes != 0 || f.c.Report() != nil {
		t.Errorf("changes %d report %+v", changes, f.c.Report())
	}
}

func TestCapture_Given_a_report_When_dismissed_Then_it_is_gone(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")
	_ = f.c.Send(vm.SendSpec{To: "orders/sink"})

	had := f.c.Report() != nil
	f.c.DismissReport()

	if !had || f.c.Report() != nil {
		t.Errorf("had a report %v, then %+v", had, f.c.Report())
	}
}

func TestCapture_Given_a_second_send_asked_for_while_one_is_under_way_Then_it_is_refused(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a", "b")
	var second error
	f.streams.StreamBefore = func(i int) {
		if i == 0 {
			second = f.c.Send(vm.SendSpec{To: "orders/sink"})
		}
	}

	first := f.c.Send(vm.SendSpec{To: "orders/sink"})

	if first != nil || second == nil || len(f.streams.PublishedStreams()) != 1 {
		t.Errorf("first %v, second %v, sends %d", first, second, len(f.streams.PublishedStreams()))
	}
}

func TestFileReplay_Given_a_send_under_way_When_the_person_stops_it_Then_the_report_says_which_were_left(t *testing.T) {
	r, b := replayFixture(t, "captures/day.csv", "a", "b", "c")
	r.Load()
	b.StreamBefore = func(i int) {
		if i == 1 {
			r.CancelSend()
		}
	}

	err := r.Send(vm.SendSpec{To: "orders/sink"})

	rep := r.Report()
	if err != nil || rep == nil || rep.Sent != 1 || rep.Left != 2 || rep.Problem == "" || r.Busy() != "" {
		t.Fatalf("err %v report %+v busy %q", err, rep, r.Busy())
	}
}

func TestFileReplay_Given_a_send_under_way_When_it_is_closed_Then_it_is_stopped_and_nothing_is_reported(t *testing.T) {
	r, b := replayFixture(t, "captures/day.csv", "a", "b", "c")
	r.Load()
	b.StreamBefore = func(i int) {
		if i == 1 {
			r.Close()
		}
	}

	_ = r.Send(vm.SendSpec{To: "orders/sink"})

	if r.Report() != nil {
		t.Errorf("a closed replay reported %+v", r.Report())
	}
}

func TestFileReplay_Given_a_report_When_dismissed_Then_it_is_gone_and_a_second_dismiss_changes_nothing(t *testing.T) {
	r, _ := replayFixture(t, "captures/day.csv", "a")
	r.Load()
	_ = r.Send(vm.SendSpec{To: "orders/sink", Dry: true})
	had := r.Report() != nil
	r.DismissReport()
	changes := 0
	r.OnChange(func() { changes++ })

	r.DismissReport()

	if !had || r.Report() != nil || changes != 0 {
		t.Errorf("had %v, report %+v, changes %d", had, r.Report(), changes)
	}
}

func TestFileReplay_Given_a_send_already_under_way_or_nothing_to_send_Then_a_new_send_says_why(t *testing.T) {
	empty, _ := replayFixture(t, "captures/none.csv")
	empty.Load()
	r, b := replayFixture(t, "captures/day.csv", "a", "b")
	r.Load()
	var again error
	b.StreamBefore = func(i int) {
		if i == 0 {
			again = r.Send(vm.SendSpec{To: "orders/sink"})
		}
	}

	emptyErr := empty.Send(vm.SendSpec{To: "orders/sink"})
	noTarget := r.Send(vm.SendSpec{To: "  "})
	first := r.Send(vm.SendSpec{To: "orders/sink"})

	if emptyErr == nil || noTarget == nil || first != nil || again == nil {
		t.Errorf("empty %v, no target %v, first %v, again %v", emptyErr, noTarget, first, again)
	}
}
