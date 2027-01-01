// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestRequestService_Capture_Given_a_recording_When_used_as_data_Then_it_is_saved_and_a_new_data_file_request_opens_over_the_file(t *testing.T) {
	// Before: a recording could be saved and sent, but not used as the data of a request.
	reqs, v, pub, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	reqs.LiveConnect(v.Node)
	_ = reqs.CaptureStart(v.Node, 1, 0, "")
	sess.Push(`{"id":1}`)
	capturePhase(t, reqs, v.Node, "recorded")

	asked := reqs.CaptureUseAsData(v.Node)
	choice := reqs.CaptureState(v.Node)
	used := reqs.CaptureUseData(v.Node, "", "")
	after := reqs.CaptureState(v.Node)

	if asked != nil || choice.Data == nil || choice.Data.File != "captures/login.csv" || choice.Data.Name != "login" || choice.File != "captures/login.csv" {
		t.Fatalf("asked %v choice %+v", asked, choice.Data)
	}
	if got := b.SavedStreams(); len(got) != 1 || got[0].Into != "captures/login.csv" {
		t.Errorf("files written %+v", got)
	}
	if used != nil || !b.Called("NewFileRequestOver login csv captures/login.csv") || pub.last["open"] != "r:C1:new" || after.Data != nil {
		t.Errorf("used %v calls %v opened %v data after %+v", used, b.CallLog(), pub.last["open"], after.Data)
	}
}

func TestRequestService_Capture_Given_no_saved_recording_When_a_request_is_to_read_it_Then_it_says_so(t *testing.T) {
	// Before: n/a. A request can only be pointed at a recording that is saved.
	reqs, v, _, _, _ := openLoginOptions(t)

	err := reqs.CaptureUseData(v.Node, "", "")

	if err == nil || !strings.Contains(err.Error(), "no saved recording") {
		t.Errorf("err %v", err)
	}
}

func TestCollectionService_Replay_Given_a_capture_file_Then_it_is_opened_sent_as_a_dry_run_and_closed(t *testing.T) {
	// Before: yesterday's recording could only be sent again from the command line.
	_, _, pub, app, b := openLoginOptions(t)
	b.StreamFiles = map[string][]flowi.CapturedMessage{"captures/day.csv": {{Seq: 1, Body: "a"}, {Seq: 2, Body: "b"}}}
	svc := app.Collection()

	opened, err := svc.ReplayOpen("C1", "captures/day.csv")
	token := opened.Node
	sent := svc.ReplaySend(token, "auth/verify", 0, true)
	view, _ := pub.last["capture"].(bridge.CaptureView)
	svc.ReplayClose(token)
	after := svc.ReplaySend(token, "auth/verify", 0, true)

	if err != nil || token != "replay:C1:captures/day.csv" || opened.File != "captures/day.csv" {
		t.Fatalf("opened %+v err %v", opened, err)
	}
	if sent != nil || view.Node != token || view.Ticked != 2 || view.Report == nil || !view.Report.Dry || view.Report.Sent != 2 || view.Busy != "" {
		t.Errorf("sent %v view %+v", sent, view)
	}
	if after == nil {
		t.Error("a closed file was still sent")
	}
}

func TestCollectionService_Replay_Given_a_file_that_is_not_a_csv_or_cannot_be_read_Then_it_says_why(t *testing.T) {
	// Before: n/a. Only a CSV inside the collection is opened for sending.
	_, _, _, app, b := openLoginOptions(t)
	b.StreamReadErr = errors.New("not a capture file")
	svc := app.Collection()

	_, notCSV := svc.ReplayOpen("C1", "captures/day.txt")
	_, outside := svc.ReplayOpen("C1", "../day.csv")
	opened, err := svc.ReplayOpen("C1", "captures/day.csv")

	if notCSV == nil || outside == nil || err != nil || !strings.Contains(opened.Problem, "not a capture file") || opened.Busy == "reading" {
		t.Fatalf("not csv %v outside %v err %v opened %+v", notCSV, outside, err, opened)
	}
}
