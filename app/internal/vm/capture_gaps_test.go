// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// gapsCollection is captureCollection with a destination that sends JSON and a CSV data file request.
func gapsCollection() model.Collection {
	col := captureCollection()
	col.Requests = append(col.Requests,
		model.Request{Meta: model.Meta{ID: "R5", Name: "JSON sink"}, Path: "orders/json", Versions: []model.RequestVersion{{Label: "1", Async: &model.Async{Protocol: "ws", Server: "wss://x", Channel: "/", Send: &model.AsyncSend{Body: model.Body{JSON: `{"order": {{payload}}}`}}}}}},
		model.Request{Meta: model.Meta{ID: "R6", Name: "Sales"}, Path: "reports/sales", Versions: []model.RequestVersion{{Label: "1", File: &model.DataFile{Format: model.FormatCSV, Path: "data.csv", Query: "SELECT * FROM data"}}}},
		model.Request{Meta: model.Meta{ID: "R7", Name: "Sheet"}, Path: "reports/sheet", Versions: []model.RequestVersion{{Label: "1", File: &model.DataFile{Format: model.FormatXLSX, Path: "a.xlsx", Query: "SELECT * FROM Sheet1"}}}},
	)
	return col
}

func TestCapture_Given_a_destination_that_sends_json_When_a_message_is_not_valid_Then_the_dry_run_lists_it_as_not_valid_with_why(t *testing.T) {
	// Before: a dry run counted every message as one that would be sent, so a text line for a JSON destination went unnoticed.
	f := newCaptureFixtureOf(t, gapsCollection())
	f.recorded(t, `{"id":1}`, "just text")
	f.streams.StreamInvalid = map[string]string{"just text": "not valid JSON, which this destination sends"}

	err := f.c.Send(vm.SendSpec{To: "orders/json", ToName: "JSON sink", Dry: true})

	rep := f.c.Report()
	if err != nil || rep == nil || rep.Sent != 1 || rep.Invalid != 1 || rep.Failed != 0 {
		t.Fatalf("err %v report %+v", err, rep)
	}
	if rep.Lines[0].Result != vm.SendWould || rep.Lines[1].Result != vm.SendInvalid || !strings.Contains(rep.Lines[1].Why, "not valid JSON") {
		t.Errorf("lines %+v", rep.Lines)
	}
}

func TestCapture_Given_a_real_send_When_a_message_is_not_valid_Then_it_is_not_sent_and_the_rest_are(t *testing.T) {
	// Before: a real send put a message the destination could not take among the failures, or sent it anyway.
	f := newCaptureFixtureOf(t, gapsCollection())
	f.recorded(t, "bad", `{"id":2}`, `{"id":3}`)
	f.streams.StreamInvalid = map[string]string{"bad": "not valid JSON"}

	_ = f.c.Send(vm.SendSpec{To: "orders/json"})

	rep := f.c.Report()
	if rep == nil || rep.Dry || rep.Sent != 2 || rep.Invalid != 1 || rep.Left != 0 || rep.Lines[0].Result != vm.SendInvalid || rep.Lines[2].Result != vm.SendSent {
		t.Fatalf("report %+v", rep)
	}
}

func TestCapture_Given_a_destination_that_sends_json_When_listing_destinations_Then_it_says_a_message_must_be_json(t *testing.T) {
	// Before: nothing said what a destination needs of a message.
	f := newCaptureFixtureOf(t, gapsCollection())

	var json, text vm.CaptureTarget
	for _, tg := range f.c.Targets() {
		switch tg.Path {
		case "orders/json":
			json = tg
		case "orders/sink":
			text = tg
		}
	}

	if !strings.Contains(json.Needs, "valid JSON") || text.Needs != "" {
		t.Errorf("json %+v text %+v", json, text)
	}
}

func TestCapture_Given_a_send_When_messages_are_dealt_with_Then_the_screen_is_told_how_far_it_has_come_and_not_after_it_ends(t *testing.T) {
	// Before: a real send had no progress, only Stop.
	f := newCaptureFixture(t)
	f.recorded(t, "a", "b", "c")
	type step struct{ done, total int }
	var told []step
	f.c.OnChange(func() {
		if d, n := f.c.Progress(); n > 0 {
			told = append(told, step{d, n})
		}
	})

	_ = f.c.Send(vm.SendSpec{To: "orders/sink"})

	// With the clock standing still, the screen hears the start, the first message and the last: not each message.
	want := []step{{0, 3}, {1, 3}, {3, 3}}
	if len(told) != len(want) || told[0] != want[0] || told[1] != want[1] || told[2] != want[2] {
		t.Errorf("told %v, want %v", told, want)
	}
	if d, n := f.c.Progress(); d != 0 || n != 0 {
		t.Errorf("progress after the send %d of %d", d, n)
	}
}

func TestCapture_Given_a_recording_not_saved_When_used_as_data_Then_it_is_saved_where_suggested_and_the_choice_opens(t *testing.T) {
	// Before: a recording could be saved and sent, but not offered as the data of a request.
	f := newCaptureFixtureOf(t, gapsCollection())
	f.recorded(t, "a", "b")

	err := f.c.UseAsData()

	saved := f.streams.SavedStreams()
	if err != nil || len(saved) != 1 || saved[0].Into != "captures/orders-stream.csv" || !f.c.UseData() || f.c.File() != "captures/orders-stream.csv" {
		t.Fatalf("err %v saved %+v use data %v file %q", err, saved, f.c.UseData(), f.c.File())
	}
	targets := f.c.DataTargets()
	if len(targets) != 1 || targets[0].Path != "reports/sales" {
		t.Errorf("data requests %+v: only a data file request that reads a CSV can read it", targets)
	}
}

func TestCapture_Given_a_saved_recording_When_used_as_data_Then_nothing_is_saved_again_unless_it_changed(t *testing.T) {
	// Before: n/a. Using a recording as data must not write the file again when it is as it was saved.
	f := newCaptureFixtureOf(t, gapsCollection())
	f.recorded(t, "a", "b")
	_ = f.c.Save("captures/mine.csv")

	_ = f.c.UseAsData()
	savedOnce := len(f.streams.SavedStreams())
	f.c.CloseData()
	f.c.SetBody(f.c.Rows()[0].ID, "A")
	openAfterEdit := f.c.UseData()
	_ = f.c.UseAsData()

	if savedOnce != 1 || openAfterEdit || len(f.streams.SavedStreams()) != 2 || f.streams.SavedStreams()[1].Into != "captures/mine.csv" || !f.c.UseData() {
		t.Errorf("saved %d then %d, open after an edit %v, use data %v", savedOnce, len(f.streams.SavedStreams()), openAfterEdit, f.c.UseData())
	}
}

func TestCapture_Given_a_file_that_cannot_be_written_When_used_as_data_Then_the_choice_stays_closed_and_it_says_why(t *testing.T) {
	// Before: n/a. A recording that could not be saved cannot be used as data.
	f := newCaptureFixtureOf(t, gapsCollection())
	f.recorded(t, "a")
	f.streams.StreamSaveErr = errors.New("disk full")

	_ = f.c.UseAsData()

	if f.c.UseData() || !strings.Contains(f.c.Problem(), "disk full") {
		t.Errorf("use data %v problem %q", f.c.UseData(), f.c.Problem())
	}
}

func TestWorkspace_UseFileAsData_Given_no_request_Then_a_new_data_file_request_reads_the_file_and_opens(t *testing.T) {
	// Before: a data file request started on a sample path, with nothing connecting it to a recording.
	b := &vmtest.Backend{Cols: []model.Collection{gapsCollection()}}
	ws, w := loadedWorkspace(t, b)
	var opened string

	ws.UseFileAsData("C1", "captures/orders.csv", "", "", func(node string) { opened = node }, func(err error) { t.Fatal(err) })
	w.Wait()

	if !b.Called("NewFileRequestOver orders csv captures/orders.csv") || !b.Called("SeedRequestHooks new") || opened != "r:C1:new" {
		t.Fatalf("calls %v opened %q", b.CallLog(), opened)
	}
}

func TestWorkspace_UseFileAsData_Given_a_request_Then_it_is_pointed_at_the_file_as_an_unsaved_change(t *testing.T) {
	// Before: a data file request could only be pointed at a file by typing its path in the editor.
	b := &vmtest.Backend{Cols: []model.Collection{gapsCollection()}}
	ws, w := loadedWorkspace(t, b)
	var opened string

	ws.UseFileAsData("C1", "captures/orders.csv", "reports/sales", "", func(node string) { opened = node }, func(err error) { t.Fatal(err) })
	w.Wait()

	if len(b.Edits) != 1 || b.Edits[0].Version.File.Path != "captures/orders.csv" || b.Edits[0].Version.File.Query != "SELECT * FROM data" || b.Edits[0].Target.Request != "R6" || opened != "r:C1:R6" {
		t.Fatalf("edits %+v opened %q", b.Edits, opened)
	}
}

func TestWorkspace_UseFileAsData_Given_a_request_that_does_not_read_a_csv_or_is_unknown_Then_it_says_so(t *testing.T) {
	// Before: n/a. Only a data file request that reads a CSV can be pointed at a capture file.
	b := &vmtest.Backend{Cols: []model.Collection{gapsCollection()}}
	ws, w := loadedWorkspace(t, b)
	var failures []string

	for _, request := range []string{"reports/sheet", "orders/sink", "nothing/here"} {
		ws.UseFileAsData("C1", "captures/orders.csv", request, "", func(string) { t.Error("opened") }, func(err error) { failures = append(failures, err.Error()) })
	}
	w.Wait()

	if len(failures) != 3 || len(b.Edits) != 0 {
		t.Errorf("failures %v edits %+v", failures, b.Edits)
	}
}

func TestDataRequestFor_Given_a_capture_file_Then_the_request_is_named_after_it(t *testing.T) {
	// Before: n/a. A new data file request needs a name, and the file already has one.
	if got := vm.DataRequestFor("captures/orders-stream.csv"); got != "orders-stream" {
		t.Errorf("got %q", got)
	}
}

// replayFixture is a replay of a file of the collection, with the messages the file holds.
func replayFixture(t *testing.T, file string, msgs ...string) (*vm.FileReplay, *vmtest.Backend) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{gapsCollection()}, Streams: vmtest.Streams{StreamFiles: map[string][]flowi.CapturedMessage{}}}
	for i, m := range msgs {
		b.StreamFiles[file] = append(b.StreamFiles[file], flowi.CapturedMessage{Seq: i + 1, Body: m})
	}
	clock := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	r := vm.NewFileReplay(b, vmtest.SyncWorker(), b.Cols[0], file, func() string { return "staging" }, func() time.Time { return clock })
	return r, b
}

func TestFileReplay_Given_a_capture_file_When_loaded_Then_it_counts_its_messages_and_offers_every_message_request_that_sends(t *testing.T) {
	// Before: yesterday's recording could only be sent again from the command line.
	r, _ := replayFixture(t, "captures/day.csv", "a", "b", "c")
	changes := 0
	r.OnChange(func() { changes++ })

	loadedBefore := r.Loaded()
	r.Load()

	if loadedBefore || !r.Loaded() || r.Count() != 3 || r.Problem() != "" || changes != 1 {
		t.Errorf("loaded before %v after %v count %d problem %q changes %d", loadedBefore, r.Loaded(), r.Count(), r.Problem(), changes)
	}
	paths := []string{}
	for _, tg := range r.Targets() {
		paths = append(paths, tg.Path)
	}
	if strings.Join(paths, ",") != "orders/sink,orders/fixed,orders/json" {
		t.Errorf("destinations %v", paths)
	}
}

func TestFileReplay_Given_a_file_that_cannot_be_read_When_loaded_Then_it_says_why_and_sends_nothing(t *testing.T) {
	// Before: n/a. A file that is not a capture is refused before it is sent.
	r, b := replayFixture(t, "captures/day.csv")
	b.StreamReadErr = errors.New("not a capture file")
	r.Load()

	err := r.Send(vm.SendSpec{To: "orders/sink"})

	if err == nil || !strings.Contains(r.Problem(), "not a capture file") || len(b.PublishedStreams()) != 0 {
		t.Errorf("err %v problem %q", err, r.Problem())
	}
}

func TestFileReplay_Given_a_loaded_file_When_a_dry_run_is_asked_Then_it_lists_each_message_and_sends_nothing_for_real(t *testing.T) {
	// Before: a capture file could be replayed whole only, with no list of what would go.
	r, b := replayFixture(t, "captures/day.csv", `{"id":1}`, "text", `{"id":3}`)
	b.StreamInvalid = map[string]string{"text": "not valid JSON, which this destination sends"}
	r.Load()

	err := r.Send(vm.SendSpec{To: "orders/json", ToName: "JSON sink", First: 2, Dry: true})

	rep := r.Report()
	if err != nil || rep == nil || !rep.Dry || rep.To != "JSON sink" || len(rep.Lines) != 2 || rep.Sent != 1 || rep.Invalid != 1 {
		t.Fatalf("err %v report %+v", err, rep)
	}
	if got := b.PublishedStreams(); len(got) != 1 || !got[0].Dry || got[0].Env != "staging" || got[0].Collection != "C1" || len(got[0].Messages) != 2 {
		t.Errorf("asked the library for %+v", got)
	}
}

func TestFileReplay_Given_a_send_When_it_runs_Then_it_tells_how_far_it_has_come(t *testing.T) {
	// Before: n/a. A send from a file shows how far it has come like one from a recording.
	r, _ := replayFixture(t, "captures/day.csv", "a", "b")
	r.Load()
	var told []string
	r.OnChange(func() {
		d, n := r.Progress()
		told = append(told, fmt.Sprintf("%s %d/%d", r.Busy(), d, n))
	})

	_ = r.Send(vm.SendSpec{To: "orders/sink"})

	if strings.Join(told, ",") != "sending 0/2,sending 1/2,sending 2/2, 0/0" {
		t.Errorf("told %v", told)
	}
}
