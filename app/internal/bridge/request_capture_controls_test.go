// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"
	"time"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestRequestService_Capture_Given_a_recording_When_stopped_edited_undone_and_a_message_removed_Then_the_view_follows_each_step(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	reqs.LiveConnect(v.Node)
	if err := reqs.CaptureStart(v.Node, 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	sess.Push("one")
	sess.Push("two")
	sess.Push("three")
	// The messages arrive on the connection's own goroutine: wait until the recording has counted them.
	deadline := time.Now().Add(5 * time.Second)
	for reqs.CaptureState(v.Node).Count < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("the recording counted %d of 3 messages", reqs.CaptureState(v.Node).Count)
		}
		time.Sleep(5 * time.Millisecond)
	}

	reqs.CaptureStop(v.Node)
	stopped := capturePhase(t, reqs, v.Node, "recorded")
	first, second := stopped.Messages[0].ID, stopped.Messages[1].ID
	reqs.CaptureSetBody(v.Node, first, "changed")
	edited := reqs.CaptureState(v.Node)
	reqs.CaptureUndo(v.Node, first)
	undone := reqs.CaptureState(v.Node)
	reqs.CaptureRemove(v.Node, second)
	removed := reqs.CaptureState(v.Node)

	if stopped.Stopped != "stopped" || stopped.StoppedText != "stopped by you" || len(stopped.Messages) != 3 {
		t.Errorf("stopped %+v", stopped)
	}
	if edited.Edited != 1 || edited.Messages[0].Body != "changed" || undone.Edited != 0 || undone.Messages[0].Body != "one" {
		t.Errorf("edited %+v, undone %+v", edited.Messages, undone.Messages)
	}
	if len(removed.Messages) != 2 || removed.Messages[0].Body != "one" || removed.Messages[1].Body != "three" || removed.Messages[1].Number != 2 {
		t.Errorf("removed %+v", removed.Messages)
	}
}

func TestRequestService_Capture_Given_a_recording_When_discarded_Then_the_view_is_idle_again_and_the_dismissals_do_nothing(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	reqs.LiveConnect(v.Node)
	if err := reqs.CaptureStart(v.Node, 1, 0, ""); err != nil {
		t.Fatal(err)
	}
	sess.Push("one")
	capturePhase(t, reqs, v.Node, "recorded")
	if err := reqs.CaptureSend(v.Node, "auth/verify", 0, true); err != nil {
		t.Fatal(err)
	}
	withReport := reqs.CaptureState(v.Node)

	reqs.CaptureDismiss(v.Node)
	dismissed := reqs.CaptureState(v.Node)
	reqs.CaptureCancelSend(v.Node) // no send is under way: nothing happens
	reqs.CaptureCloseData(v.Node)  // the choice is not open: nothing happens
	reqs.CaptureDiscard(v.Node)
	discarded := reqs.CaptureState(v.Node)

	if withReport.Report == nil || dismissed.Report != nil || dismissed.Phase != "recorded" {
		t.Errorf("with report %+v, dismissed %+v", withReport.Report, dismissed.Report)
	}
	if discarded.Phase != "idle" || len(discarded.Messages) != 0 || discarded.Count != 0 || !discarded.CanRecord {
		t.Errorf("discarded %+v", discarded)
	}
}

func TestRequestService_Capture_Given_a_recording_with_nothing_ticked_Then_save_and_send_say_to_tick_a_message(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	reqs.LiveConnect(v.Node)
	if err := reqs.CaptureStart(v.Node, 1, 0, ""); err != nil {
		t.Fatal(err)
	}
	sess.Push("one")
	done := capturePhase(t, reqs, v.Node, "recorded")
	reqs.CaptureInclude(v.Node, done.Messages[0].ID, false)

	saveErr := reqs.CaptureSave(v.Node, "captures/none.csv")
	sendErr := reqs.CaptureSend(v.Node, "auth/verify", 0, false)

	if saveErr == nil || sendErr == nil || len(b.SavedStreams()) != 0 || len(b.PublishedStreams()) != 0 {
		t.Errorf("save %v, send %v, saved %d, published %d", saveErr, sendErr, len(b.SavedStreams()), len(b.PublishedStreams()))
	}
}
