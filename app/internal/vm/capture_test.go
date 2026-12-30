// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// captureFixture is a message request with an open connection, a recording of it, and a collection that holds
// destinations: one that reads {{payload}}, one that does not, and a plain HTTP request.
type captureFixture struct {
	c       *vm.Capture
	live    *vm.Live
	sess    *vmtest.Session
	streams *vmtest.Backend
	p       *pumped
	clock   *time.Time
	sched   *manualScheduler
}

func captureCollection() model.Collection {
	async := func(send *model.AsyncSend) []model.RequestVersion {
		return []model.RequestVersion{{Label: "1", Async: &model.Async{Protocol: "ws", Server: "wss://x", Channel: "/", Send: send}}}
	}
	return model.Collection{
		Root:     "/c",
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1", Name: "Shop"}},
		Requests: []model.Request{
			{Meta: model.Meta{ID: "R1", Name: "Orders stream"}, Path: "orders/stream", Versions: async(nil)},
			{Meta: model.Meta{ID: "R2", Name: "Orders sink"}, Path: "orders/sink", Versions: async(&model.AsyncSend{Body: model.Body{Text: "{{payload}}"}})},
			{Meta: model.Meta{ID: "R3", Name: "Fixed sink"}, Path: "orders/fixed", Versions: async(&model.AsyncSend{Body: model.Body{Text: "hello"}})},
			{Meta: model.Meta{ID: "R4", Name: "Health"}, Path: "health", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "https://h"}}},
		},
	}
}

func newCaptureFixture(t *testing.T) *captureFixture {
	t.Helper()
	return newCaptureFixtureOf(t, captureCollection())
}

// newCaptureFixtureOf is newCaptureFixture over the collection col, whose first request is the one recorded.
func newCaptureFixtureOf(t *testing.T, col model.Collection) *captureFixture {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{col}}
	c0 := b.Cols[0]
	req := vm.NewRequest(b, vmtest.SyncWorker(), c0, c0.Requests[0])
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	p := newPumped()
	live := vm.NewLive(b, p.w)
	f := &captureFixture{live: live, sess: sess, streams: b, p: p, clock: new(time.Time), sched: &manualScheduler{}}
	*f.clock = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	f.c = vm.NewCapture(f.streams, vmtest.SyncWorker(), live, req, func() string { return "staging" }, f.sched, func() time.Time { return *f.clock })
	live.Connect(req, "staging")
	p.until(t, func() bool { return live.State() == vm.LiveOpen })
	return f
}

// push makes messages arrive and waits until the connection has listed them.
func (f *captureFixture) push(t *testing.T, bodies ...string) {
	t.Helper()
	before := len(f.live.Messages()) + f.live.Dropped()
	for _, b := range bodies {
		f.sess.Push(b)
	}
	f.p.until(t, func() bool { return len(f.live.Messages())+f.live.Dropped() == before+len(bodies) })
}

func rowBodies(c *vm.Capture) []string {
	var out []string
	for _, r := range c.Rows() {
		out = append(out, r.Body)
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// recorded starts a recording, lets the given messages arrive and stops it.
func (f *captureFixture) recorded(t *testing.T, bodies ...string) {
	t.Helper()
	if err := f.c.Start(vm.CaptureLimits{}); err != nil {
		t.Fatal(err)
	}
	f.push(t, bodies...)
	f.c.Stop()
}

// Before: n/a. The live feed could be read and cleared, but a set of its messages could not be kept.
func TestCapture_Given_an_open_connection_When_recording_until_the_count_Then_it_keeps_that_many_and_says_it_stopped_at_the_count(t *testing.T) {
	f := newCaptureFixture(t)
	changes := 0
	f.c.OnChange(func() { changes++ })

	err := f.c.Start(vm.CaptureLimits{Max: 2})
	recording := f.c.Phase()
	f.push(t, `{"id":1}`, `{"id":2}`, `{"id":3}`)

	if err != nil || recording != vm.CaptureRecording {
		t.Fatalf("start %v phase %q", err, recording)
	}
	if f.c.Phase() != vm.CaptureRecorded || f.c.Stopped() != vm.StoppedCount || !equalStrings(rowBodies(f.c), []string{`{"id":1}`, `{"id":2}`}) || changes == 0 {
		t.Errorf("phase %q stopped %q rows %v changes %d", f.c.Phase(), f.c.Stopped(), rowBodies(f.c), changes)
	}
	if _, _, _, masked := f.c.Counts(); masked != 0 || !f.c.Rows()[0].Include || f.c.Rows()[0].Origin != vm.OriginRecorded {
		t.Errorf("row %+v", f.c.Rows()[0])
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_no_open_connection_When_starting_Then_it_says_to_connect_first(t *testing.T) {
	f := newCaptureFixture(t)
	f.live.Disconnect()

	err := f.c.Start(vm.CaptureLimits{})

	if err == nil || !strings.Contains(err.Error(), "connect first") || f.c.Phase() != vm.CaptureIdle {
		t.Errorf("err %v phase %q", err, f.c.Phase())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_no_recording_When_the_connection_closes_Then_the_screens_are_told_because_recording_is_no_longer_possible(t *testing.T) {
	f := newCaptureFixture(t)
	changes := 0
	f.c.OnChange(func() { changes++ })

	f.live.Disconnect()

	if changes != 1 {
		t.Errorf("the recording told the screens %d times", changes)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_recording_When_starting_again_Then_it_is_refused_until_the_first_is_discarded(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")

	again := f.c.Start(vm.CaptureLimits{})
	f.c.Discard()
	afterDiscard := f.c.Start(vm.CaptureLimits{})

	if again == nil || afterDiscard != nil || f.c.Count() != 0 {
		t.Errorf("again %v after discard %v count %d", again, afterDiscard, f.c.Count())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_time_limit_When_the_time_has_passed_Then_it_stops_and_keeps_what_arrived(t *testing.T) {
	f := newCaptureFixture(t)
	_ = f.c.Start(vm.CaptureLimits{ForSeconds: 30})
	f.push(t, "a")

	*f.clock = f.clock.Add(12 * time.Second)
	f.sched.fire()
	midway := f.c.Phase()
	elapsed := f.c.Elapsed()
	*f.clock = f.clock.Add(18 * time.Second)
	f.sched.fire()

	if midway != vm.CaptureRecording || elapsed != 12 {
		t.Errorf("after 12 s: phase %q elapsed %d", midway, elapsed)
	}
	if f.c.Phase() != vm.CaptureRecorded || f.c.Stopped() != vm.StoppedTime || f.c.Count() != 1 {
		t.Errorf("after 30 s: phase %q stopped %q count %d", f.c.Phase(), f.c.Stopped(), f.c.Count())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_recording_When_the_connection_ends_Then_the_recording_stops_with_what_arrived(t *testing.T) {
	f := newCaptureFixture(t)
	_ = f.c.Start(vm.CaptureLimits{})
	f.push(t, "a", "b")

	f.sess.End("receiving: the server went away")
	f.p.until(t, func() bool { return f.live.State() == vm.LiveEnded })

	if f.c.Phase() != vm.CaptureRecorded || f.c.Stopped() != vm.StoppedEnded || f.c.Count() != 2 {
		t.Errorf("phase %q stopped %q count %d", f.c.Phase(), f.c.Stopped(), f.c.Count())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_recording_When_stopped_by_the_person_Then_the_messages_stay(t *testing.T) {
	f := newCaptureFixture(t)
	_ = f.c.Start(vm.CaptureLimits{})
	f.push(t, "a")

	f.c.Stop()
	f.push(t, "after the stop")

	if f.c.Stopped() != vm.StoppedByYou || !equalStrings(rowBodies(f.c), []string{"a"}) {
		t.Errorf("stopped %q rows %v", f.c.Stopped(), rowBodies(f.c))
	}
}

// Before: a binary message was counted and left out, so a binary stream could not be recorded or sent on.
func TestCapture_Given_binary_messages_When_recording_Then_their_bytes_are_kept_in_base64_and_sent_as_bytes(t *testing.T) {
	f := newCaptureFixture(t)
	_ = f.c.Start(vm.CaptureLimits{})
	short := string([]byte{0xff, 0xfe, 0x00})
	long := strings.Repeat("a", 20<<10) + string([]byte{0xff}) // the start of it reads as text

	f.push(t, "ok", short, long)
	f.c.Stop()

	rows := f.c.Rows()
	if len(rows) != 3 || rows[0].Binary || !rows[1].Binary || !rows[2].Binary || f.c.Partial() != 0 {
		t.Fatalf("rows %d partial %d", len(rows), f.c.Partial())
	}
	for i, want := range []string{short, long} {
		if got, err := base64.StdEncoding.DecodeString(rows[i+1].Body); err != nil || string(got) != want {
			t.Errorf("row %d holds %d bytes, want %d (%v)", i+1, len(got), len(want), err)
		}
	}
}

// Before: a recording held no more than 1000 messages, and the window was given all of them on every change.
func TestCapture_Given_more_than_a_thousand_messages_Then_all_are_kept_and_shown_a_page_at_a_time(t *testing.T) {
	f := newCaptureFixture(t)
	_ = f.c.Start(vm.CaptureLimits{})
	bodies := make([]string, 1205)
	for i := range bodies {
		bodies[i] = strconv.Itoa(i + 1)
	}

	f.push(t, bodies...)
	f.c.Stop()

	if f.c.Count() != 1205 || f.c.Pages() != 13 {
		t.Fatalf("count %d pages %d", f.c.Count(), f.c.Pages())
	}
	f.c.SetPage(99)
	rows, before := f.c.PageRows()
	if f.c.Page() != 12 || before != 1200 || len(rows) != 5 || rows[0].Body != "1201" {
		t.Errorf("page %d before %d rows %d", f.c.Page(), before, len(rows))
	}
	for _, r := range rows {
		f.c.Remove(r.ID)
	}
	if rows, _ := f.c.PageRows(); f.c.Page() != 11 || len(rows) != 100 {
		t.Errorf("after deleting the last page: page %d rows %d", f.c.Page(), len(rows))
	}
	f.c.SetPage(0)
	if err := f.c.Add(0, "mine"); err != nil || f.c.Page() != 12 {
		t.Errorf("an added message is shown: page %d %v", f.c.Page(), err)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_message_longer_than_the_list_holds_When_recording_Then_the_whole_message_is_kept(t *testing.T) {
	// Before: n/a. The list cuts a long message, and a recording of the cut text would send half a message.
	f := newCaptureFixture(t)
	long := strings.Repeat("x", 20<<10)
	_ = f.c.Start(vm.CaptureLimits{})

	f.push(t, long)

	if got := rowBodies(f.c); len(got) != 1 || got[0] != long {
		t.Errorf("kept %d bytes", len(rowBodies(f.c)[0]))
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_file_in_the_limits_When_the_recording_stops_Then_the_ticked_messages_are_saved_there(t *testing.T) {
	f := newCaptureFixture(t)
	_ = f.c.Start(vm.CaptureLimits{Max: 2, File: `captures\orders.csv`})

	f.push(t, "a", "b")

	saved := f.streams.SavedStreams()
	if len(saved) != 1 || saved[0].Collection != "C1" || saved[0].Into != "captures/orders.csv" || len(saved[0].Messages) != 2 || saved[0].Messages[1].Seq != 2 {
		t.Fatalf("saved %+v", saved)
	}
	if f.c.File() != "captures/orders.csv" || f.c.Unsaved() || f.c.Busy() != "" {
		t.Errorf("file %q unsaved %v busy %q", f.c.File(), f.c.Unsaved(), f.c.Busy())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_file_that_cannot_be_written_When_the_recording_stops_Then_the_messages_stay_and_it_says_why(t *testing.T) {
	f := newCaptureFixture(t)
	f.streams.StreamSaveErr = errors.New("disk full")
	_ = f.c.Start(vm.CaptureLimits{Max: 1, File: "captures/orders.csv"})

	f.push(t, "a")

	if f.c.Count() != 1 || !strings.Contains(f.c.Problem(), "disk full") || f.c.File() != "" {
		t.Errorf("count %d problem %q file %q", f.c.Count(), f.c.Problem(), f.c.File())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_file_outside_the_collection_or_not_a_csv_When_starting_Then_it_is_refused(t *testing.T) {
	f := newCaptureFixture(t)

	for _, name := range []string{"../orders.csv", "/etc/orders.csv", "orders.txt", "captures/.."} {
		if err := f.c.Start(vm.CaptureLimits{File: name}); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
	if f.c.Phase() != vm.CaptureIdle {
		t.Errorf("phase %q", f.c.Phase())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_recording_When_a_message_is_edited_and_put_back_Then_it_is_marked_edited_and_then_recorded_again(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, `{"id":1}`, `{"id":2}`)
	id := f.c.Rows()[1].ID

	f.c.SetBody(id, `{"id":99}`)
	edited := f.c.Rows()[1]
	_, nEdited, _, _ := f.c.Counts()
	f.c.SetBody(id, `{"id":2}`)

	if edited.Origin != vm.OriginEdited || edited.Original != `{"id":2}` || nEdited != 1 {
		t.Errorf("edited row %+v, edited count %d", edited, nEdited)
	}
	if f.c.Rows()[1].Origin != vm.OriginRecorded {
		t.Errorf("put back: %+v", f.c.Rows()[1])
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_an_edited_message_When_undone_Then_it_is_as_it_arrived(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")
	id := f.c.Rows()[0].ID
	f.c.SetBody(id, "changed")

	f.c.Undo(id)

	if r := f.c.Rows()[0]; r.Body != "a" || r.Origin != vm.OriginRecorded {
		t.Errorf("row %+v", r)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_recording_When_messages_are_unticked_removed_and_added_Then_the_list_is_what_will_be_sent(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a", "b", "c")
	rows := f.c.Rows()
	first, second, third := rows[0].ID, rows[1].ID, rows[2].ID

	f.c.SetInclude(second, false)
	f.c.Remove(third)
	addedAt := f.c.Add(first, `{"id":"TEST"}`)
	addedEnd := f.c.Add(0, "last")

	ticked, _, added, _ := f.c.Counts()
	if got := rowBodies(f.c); !equalStrings(got, []string{"a", `{"id":"TEST"}`, "b", "last"}) {
		t.Errorf("rows %v", got)
	}
	if addedAt != nil || addedEnd != nil || ticked != 3 || added != 2 || f.c.Rows()[1].Origin != vm.OriginAdded {
		t.Errorf("add %v %v ticked %d added %d", addedAt, addedEnd, ticked, added)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_an_empty_message_When_added_Then_it_is_refused(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")

	err := f.c.Add(0, "  \n")

	if err == nil || f.c.Count() != 1 {
		t.Errorf("err %v count %d", err, f.c.Count())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_recording_that_still_runs_When_a_message_is_edited_Then_nothing_changes(t *testing.T) {
	f := newCaptureFixture(t)
	_ = f.c.Start(vm.CaptureLimits{})
	f.push(t, "a")

	f.c.SetBody(f.c.Rows()[0].ID, "changed")
	err := f.c.Add(0, "x")

	if f.c.Rows()[0].Body != "a" || err == nil || f.c.Count() != 1 {
		t.Errorf("rows %v err %v", rowBodies(f.c), err)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_edits_When_saved_Then_only_the_ticked_messages_are_written_in_order_and_later_edits_say_unsaved(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a", "b", "c")
	f.c.SetInclude(f.c.Rows()[1].ID, false)
	f.c.SetBody(f.c.Rows()[2].ID, "C")

	err := f.c.Save("captures/mine.csv")
	saved := f.streams.SavedStreams()
	unsavedAfterSave := f.c.Unsaved()
	f.c.SetBody(f.c.Rows()[0].ID, "A")

	if err != nil || len(saved) != 1 || len(saved[0].Messages) != 2 || saved[0].Messages[0].Body != "a" || saved[0].Messages[1].Body != "C" || saved[0].Messages[1].Seq != 2 {
		t.Fatalf("err %v saved %+v", err, saved)
	}
	if unsavedAfterSave || !f.c.Unsaved() || f.c.File() != "captures/mine.csv" {
		t.Errorf("unsaved after save %v, after an edit %v, file %q", unsavedAfterSave, f.c.Unsaved(), f.c.File())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_nothing_ticked_When_saved_or_sent_Then_it_says_to_tick_a_message(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")
	f.c.SetInclude(f.c.Rows()[0].ID, false)

	saveErr := f.c.Save("captures/x.csv")
	sendErr := f.c.Send(vm.SendSpec{To: "orders/sink"})

	if saveErr == nil || sendErr == nil || len(f.streams.SavedStreams()) != 0 || len(f.streams.PublishedStreams()) != 0 {
		t.Errorf("save %v send %v", saveErr, sendErr)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_dry_run_When_a_message_holds_a_masked_secret_Then_it_is_listed_as_skipped_and_nothing_is_sent_for_real(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a", "token="+vault.Mask, "c")

	err := f.c.Send(vm.SendSpec{To: "orders/sink", ToName: "Orders sink", Dry: true})

	rep := f.c.Report()
	if err != nil || rep == nil || !rep.Dry || rep.To != "Orders sink" || rep.Sent != 2 || rep.Skipped != 1 || rep.Failed != 0 {
		t.Fatalf("err %v report %+v", err, rep)
	}
	if rep.Lines[0].Result != vm.SendWould || rep.Lines[1].Result != vm.SendSkipped || rep.Lines[1].Why != "holds a masked secret" || rep.Lines[2].Number != 3 {
		t.Errorf("lines %+v", rep.Lines)
	}
	if got := f.streams.PublishedStreams(); len(got) != 1 || !got[0].Dry || got[0].Env != "staging" || got[0].Collection != "C1" || got[0].To != "orders/sink" {
		t.Errorf("asked the library for %+v", got)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_send_When_one_message_is_refused_Then_the_report_counts_sent_failed_and_why(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a", "bad", "c")
	f.streams.StreamReject = map[string]string{"bad": "the sink said no"}

	_ = f.c.Send(vm.SendSpec{To: "orders/sink", ToName: "Orders sink"})

	rep := f.c.Report()
	if rep == nil || rep.Dry || rep.Sent != 2 || rep.Failed != 1 || rep.Lines[1].Result != vm.SendFailed || rep.Lines[1].Why != "the sink said no" || rep.Lines[0].Result != vm.SendSent {
		t.Errorf("report %+v", rep)
	}
	if f.c.Busy() != "" {
		t.Errorf("busy %q", f.c.Busy())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_first_n_When_sending_Then_only_the_first_ticked_messages_go_and_they_are_numbered_from_one(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a", "b", "c", "d")
	f.c.SetInclude(f.c.Rows()[0].ID, false)

	_ = f.c.Send(vm.SendSpec{To: "orders/sink", First: 2})

	got := f.streams.PublishedStreams()
	if len(got) != 1 || len(got[0].Messages) != 2 || got[0].Messages[0].Body != "b" || got[0].Messages[0].Seq != 1 || got[0].Messages[1].Body != "c" {
		t.Errorf("sent %+v", got)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_destination_that_cannot_be_found_When_sending_Then_the_report_says_why_and_no_message_counts_as_sent(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")
	f.streams.StreamPublishErr = errors.New("no request named orders/gone")

	_ = f.c.Send(vm.SendSpec{To: "orders/gone"})

	rep := f.c.Report()
	if rep == nil || !strings.Contains(rep.Problem, "orders/gone") || rep.Sent != 0 || rep.Left != 1 || rep.Lines[0].Result != vm.SendNot {
		t.Errorf("report %+v", rep)
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_report_When_a_message_is_edited_Then_the_report_goes_because_it_is_no_longer_true(t *testing.T) {
	f := newCaptureFixture(t)
	f.recorded(t, "a")
	_ = f.c.Send(vm.SendSpec{To: "orders/sink", Dry: true})

	f.c.SetBody(f.c.Rows()[0].ID, "changed")

	if f.c.Report() != nil {
		t.Errorf("report %+v", f.c.Report())
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCapture_Given_a_collection_When_asking_for_destinations_Then_only_other_message_requests_that_send_are_listed(t *testing.T) {
	f := newCaptureFixture(t)

	got := f.c.Targets()

	if len(got) != 2 || got[0].Path != "orders/sink" || got[0].Name != "Orders sink" || got[0].Protocol != "ws" || got[0].Note != "" {
		t.Fatalf("targets %+v", got)
	}
	if got[1].Path != "orders/fixed" || !strings.Contains(got[1].Note, "{{payload}}") {
		t.Errorf("a destination that ignores the message: %+v", got[1])
	}
}

// Before: n/a. A recording of the live feed, and what to do with it, did not exist.
func TestCaptureFile_Given_names_Then_a_csv_inside_the_collection_is_accepted_and_the_rest_refused(t *testing.T) {
	ok, err := vm.CaptureFile(` captures\\orders.csv `)
	_, noExt := vm.CaptureFile("orders")
	_, empty := vm.CaptureFile(" ")
	_, up := vm.CaptureFile("a/../../b.csv")

	if err != nil || ok != "captures/orders.csv" || noExt == nil || empty == nil || up == nil {
		t.Errorf("%q %v %v %v %v", ok, err, noExt, empty, up)
	}
	if got := vm.CaptureFileFor("Orders stream (v2)"); got != "captures/orders-stream-v2.csv" {
		t.Errorf("suggested %q", got)
	}
	if got := vm.CaptureFileFor("***"); got != "captures/messages.csv" {
		t.Errorf("suggested %q", got)
	}
}
