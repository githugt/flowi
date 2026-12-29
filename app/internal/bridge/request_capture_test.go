// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/vault"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// capturePhase polls the recording until it reaches phase: messages arrive on the connection's own goroutine.
func capturePhase(t *testing.T, reqs *bridge.RequestService, node, phase string) bridge.CaptureView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		v := reqs.CaptureState(node)
		if v.Phase == phase {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("the recording never reached %q: %+v", phase, v)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Before: n/a. The live feed could be read and cleared, but a set of its messages could not be kept, changed or sent on.
func TestRequestService_Capture_Given_an_open_connection_Then_messages_are_recorded_edited_checked_and_saved(t *testing.T) {
	// Arrange
	reqs, v, pub, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	reqs.LiveConnect(v.Node)

	// Act
	started := reqs.CaptureStart(v.Node, 2, 0, "captures/chat.csv")
	sess.Push(`{"id":1}`)
	sess.Push("token " + vault.Mask)
	done := capturePhase(t, reqs, v.Node, "recorded")
	first, second := done.Messages[0].ID, done.Messages[1].ID
	reqs.CaptureSetBody(v.Node, first, `{"id":10}`)
	added := reqs.CaptureAdd(v.Node, 0, "extra")
	sent := reqs.CaptureSend(v.Node, "auth/verify", 0, true)
	checked := reqs.CaptureState(v.Node)
	reqs.CaptureInclude(v.Node, second, false)
	saved := reqs.CaptureSave(v.Node, "captures/chat.csv")
	afterSave := reqs.CaptureState(v.Node)

	// Assert
	if started != nil || done.Stopped != "count" || done.StoppedText != "stopped at the count" || len(done.Messages) != 2 {
		t.Fatalf("recorded: err %v %+v", started, done)
	}
	if !done.Messages[1].Masked || done.Messages[0].Masked || done.Masked != 1 {
		t.Errorf("a message that holds a mask is not marked: %+v", done.Messages)
	}
	if added != nil || sent != nil || checked.Report == nil || !checked.Report.Dry || checked.Report.Sent != 2 || checked.Report.Skipped != 1 || checked.Report.Lines[0].Body != `{"id":10}` || checked.Report.To != "auth/verify" {
		t.Errorf("checked: added %v sent %v %+v", added, sent, checked.Report)
	}
	if saved != nil || afterSave.File != "captures/chat.csv" || afterSave.Unsaved || afterSave.Ticked != 2 || afterSave.Edited != 1 || afterSave.Added != 1 {
		t.Errorf("saved %v %+v", saved, afterSave)
	}
	if _, ok := pub.last["capture"].(bridge.CaptureView); !ok {
		t.Errorf("the recording published %v", pub.last["capture"])
	}
	if got := b.SavedStreams(); len(got) != 2 || got[0].Into != "captures/chat.csv" {
		t.Errorf("files written %+v", got)
	}
}

func TestRequestService_Capture_Given_no_connection_or_no_such_request_Then_it_says_so(t *testing.T) {
	reqs, v, _, _, _ := openLoginOptions(t)

	notOpen := reqs.CaptureStart(v.Node, 0, 0, "")
	unknown := reqs.CaptureSend("r:none", "x", 0, false)
	idle := reqs.CaptureState("r:none")

	if notOpen == nil || !strings.Contains(notOpen.Error(), "connect first") || unknown == nil || idle.Phase != "idle" || idle.Messages == nil || idle.Targets == nil {
		t.Errorf("not open %v unknown %v idle %+v", notOpen, unknown, idle)
	}
}

func TestRequestService_Capture_Given_the_connection_opens_Then_the_view_says_a_recording_can_start(t *testing.T) {
	reqs, v, pub, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	before := reqs.CaptureState(v.Node)

	reqs.LiveConnect(v.Node)
	after := reqs.CaptureState(v.Node)

	if before.CanRecord || !after.CanRecord || after.SuggestedFile != "captures/login.csv" {
		t.Errorf("before %+v after %+v", before.CanRecord, after)
	}
	if got, ok := pub.last["capture"].(bridge.CaptureView); !ok || !got.CanRecord {
		t.Errorf("published %+v", pub.last["capture"])
	}
}
