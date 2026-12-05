// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// pumped is a worker whose results are posted to a queue the test runs by hand, as the app runs them on its UI
// goroutine: the reader goroutine of a connection must not touch the state itself.
type pumped struct {
	w      *vm.Worker
	posted chan func()
}

func newPumped() *pumped {
	p := &pumped{posted: make(chan func(), 4096)}
	p.w = vm.NewWorker(func(f func()) { p.posted <- f })
	return p
}

// next runs the next posted function, waiting for it.
func (p *pumped) next(t *testing.T) {
	t.Helper()
	select {
	case f := <-p.posted:
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was posted to the UI goroutine")
	}
}

// until runs posted functions until ok says the state is what the test waits for.
func (p *pumped) until(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("the state the test waits for never came")
		}
		select {
		case f := <-p.posted:
			f()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func liveFixture(t *testing.T) (*vm.Live, *vm.Request, *vmtest.Session, *vmtest.Backend, *pumped) {
	t.Helper()
	b := sampleBackend()
	req, _ := newRequestVM(t, b)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	p := newPumped()
	return vm.NewLive(b, p.w), req, sess, b, p
}

// Before: a WebSocket request sent one message, waited for a count and closed: nothing could be typed to a live socket.
func TestLive_Given_a_connection_Then_messages_come_and_go_over_it_until_the_person_disconnects(t *testing.T) {
	// Arrange
	l, req, sess, _, p := liveFixture(t)
	changes := 0
	l.OnChange(func() { changes++ })

	// Act
	l.Connect(req, "staging")
	connecting := l.State()
	p.until(t, func() bool { return l.State() == vm.LiveOpen })
	sess.Push("welcome")
	p.until(t, func() bool { return len(l.Messages()) == 1 })
	sendErr := l.Send("hello")
	l.Disconnect()

	// Assert
	if connecting != vm.LiveConnecting {
		t.Errorf("state while connecting %q", connecting)
	}
	got := l.Messages()
	if sendErr != nil || len(got) != 2 || got[0].Direction != "received" || got[0].Body != "welcome" || got[1].Direction != "sent" || got[1].Body != "hello" || got[1].Seq != 2 {
		t.Fatalf("messages %+v send %v", got, sendErr)
	}
	if l.State() != vm.LiveIdle || !sess.Closed() || l.Target() != "wss://chat.example/live" || changes == 0 {
		t.Errorf("state %q closed %v target %q changes %d", l.State(), sess.Closed(), l.Target(), changes)
	}
	if sent := sess.Sent(); len(sent) != 1 || string(sent[0].Body) != "hello" {
		t.Errorf("sent over the connection: %+v", sent)
	}
}

func TestLive_Given_the_server_ends_the_connection_Then_what_arrived_is_listed_and_the_end_is_said(t *testing.T) {
	l, req, sess, _, p := liveFixture(t)
	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })

	sess.Push("last words")
	sess.End("receiving: the server went away")
	p.until(t, func() bool { return l.State() == vm.LiveEnded })

	if got := l.Messages(); len(got) != 1 || got[0].Body != "last words" {
		t.Errorf("messages %+v", got)
	}
	if !strings.Contains(l.Error(), "the server went away") || !sess.Closed() {
		t.Errorf("error %q closed %v", l.Error(), sess.Closed())
	}
	l.Clear()
	if l.State() != vm.LiveIdle || l.Error() != "" || len(l.Messages()) != 0 {
		t.Errorf("after clear: state %q error %q messages %d", l.State(), l.Error(), len(l.Messages()))
	}
	if err := l.Send("too late"); err == nil {
		t.Error("a send on an ended connection was accepted")
	}
}

func TestLive_Given_the_connection_cannot_be_made_Then_it_says_why_and_can_be_tried_again(t *testing.T) {
	l, req, sess, b, p := liveFixture(t)
	b.KeptConn, b.KeptErr = nil, errors.New("connecting to wss://chat.example: refused")

	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveEnded })
	failed := l.Error()
	b.KeptConn, b.KeptErr = sess.Kept("ws", "wss://chat.example/live", true), nil
	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })

	if !strings.Contains(failed, "refused") || l.Error() != "" {
		t.Errorf("failed %q, then %q", failed, l.Error())
	}
}

func TestLive_Given_a_disconnect_while_connecting_Then_the_late_connection_is_closed_and_nothing_opens(t *testing.T) {
	l, req, sess, _, p := liveFixture(t)

	l.Connect(req, "")
	l.Disconnect()
	p.next(t) // the connection that was being made arrives

	if l.State() != vm.LiveIdle || !sess.Closed() {
		t.Errorf("state %q closed %v", l.State(), sess.Closed())
	}
}

func TestLive_Given_more_messages_than_the_list_holds_Then_the_oldest_are_counted_and_dropped(t *testing.T) {
	l, req, sess, _, p := liveFixture(t)
	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })

	for i := 0; i < 1005; i++ {
		sess.Push(fmt.Sprint("m", i))
	}
	p.until(t, func() bool { return l.Dropped() == 5 })

	got := l.Messages()
	if len(got) != 1000 || got[0].Body != "m5" || got[999].Body != "m1004" {
		t.Errorf("held %d, first %q last %q", len(got), got[0].Body, got[len(got)-1].Body)
	}
	l.Clear()
	if len(l.Messages()) != 0 || l.Dropped() != 0 {
		t.Errorf("after clear %d held, %d dropped", len(l.Messages()), l.Dropped())
	}
	l.Disconnect()
}

func TestLive_Given_a_receive_only_connection_or_a_failed_send_Then_the_send_says_why(t *testing.T) {
	l, req, sess, b, p := liveFixture(t)
	b.KeptConn = sess.Kept("sse", "https://feed.example/events", false)
	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })

	receiveOnly := l.Send("x")
	l.Disconnect()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	sess.SendErr = errors.New("sending: broken pipe")
	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })
	failed := l.Send("x")
	l.Disconnect()

	if receiveOnly == nil || !strings.Contains(receiveOnly.Error(), "only receives") {
		t.Errorf("receive only: %v", receiveOnly)
	}
	if failed == nil || !strings.Contains(failed.Error(), "broken pipe") || len(l.Messages()) != 0 {
		t.Errorf("failed: %v, messages %+v", failed, l.Messages())
	}
}

func TestLive_Given_a_message_longer_than_the_list_holds_Then_it_is_cut_and_says_so(t *testing.T) {
	l, req, sess, _, p := liveFixture(t)
	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })

	sess.Push(strings.Repeat("a", 20000))
	p.until(t, func() bool { return len(l.Messages()) == 1 })

	m := l.Messages()[0]
	if !m.Cut || len(m.Body) != 16<<10 || m.Size != 20000 {
		t.Errorf("cut %v body %d size %d", m.Cut, len(m.Body), m.Size)
	}
	l.Disconnect()
}

// Before: the messages of a connection kept open were gone when it closed.
func TestLive_Given_a_connection_that_carried_messages_Then_its_record_is_handed_on_when_it_ends(t *testing.T) {
	// Arrange
	l, req, sess, _, p := liveFixture(t)
	var got []*engine.Record
	var outcomes []string
	l.OnRecord(func(_ flowi.RequestTarget, version string, rec *engine.Record, err error) {
		if rec != nil && err == nil {
			got = append(got, rec)
			outcomes = append(outcomes, rec.Outcome+" "+version)
		}
	})
	l.Connect(req, "staging")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })
	sess.Push("welcome")
	p.until(t, func() bool { return len(l.Messages()) == 1 })
	_ = l.Send("hello")

	// Act
	l.Disconnect()
	p.until(t, func() bool { return len(got) == 1 })

	// Assert
	if len(got[0].Messages) != 2 || got[0].Messages[0].Body.Text != "welcome" || got[0].Messages[1].Direction != "sent" || got[0].Kind != engine.KindAsync {
		t.Fatalf("record %+v", got[0])
	}
	if !strings.HasPrefix(outcomes[0], "ok ") {
		t.Errorf("a connection the person closed is ok: %v", outcomes)
	}
}

func TestLive_Given_a_connection_that_carried_nothing_Then_no_record_is_made(t *testing.T) {
	l, req, _, _, p := liveFixture(t)
	called := false
	l.OnRecord(func(flowi.RequestTarget, string, *engine.Record, error) { called = true })
	l.Connect(req, "")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })

	l.Disconnect()
	for settled := false; !settled; { // the record is made on the worker, then reported on the UI goroutine
		select {
		case f := <-p.posted:
			f()
		case <-time.After(200 * time.Millisecond):
			settled = true
		}
	}

	if called {
		t.Error("an empty connection was recorded")
	}
}

func TestLive_Given_a_paused_list_When_messages_arrive_Then_they_wait_and_appear_on_resume(t *testing.T) {
	// Before: a busy stream moved the list under the pointer; the only way to hold it still was to disconnect.
	l, req, sess, _, p := liveFixture(t)
	l.Connect(req, "staging")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })
	sess.Push("one")
	p.until(t, func() bool { return len(l.Messages()) == 1 })

	l.Pause()
	sess.Push("two")
	sess.Push("three")
	p.until(t, func() bool { return len(l.Messages()) == 3 })
	heldShown, heldWaiting := len(l.Shown()), l.Waiting()
	l.Resume()
	l.Disconnect()

	if heldShown != 1 || heldWaiting != 2 {
		t.Errorf("paused: showing %d, waiting %d", heldShown, heldWaiting)
	}
	if len(l.Shown()) != 3 || l.Waiting() != 0 || l.Paused() {
		t.Errorf("resumed: showing %d, waiting %d, paused %v", len(l.Shown()), l.Waiting(), l.Paused())
	}
}

func TestLive_Given_received_and_sent_messages_When_marked_read_Then_only_later_received_ones_are_unread(t *testing.T) {
	l, req, sess, _, p := liveFixture(t)
	l.Connect(req, "staging")
	p.until(t, func() bool { return l.State() == vm.LiveOpen })
	sess.Push("a")
	sess.Push("b")
	p.until(t, func() bool { return len(l.Messages()) == 2 })
	before := l.Unread()
	l.MarkRead()
	afterRead := l.Unread()
	_ = l.Send("mine") // what the person sent is never unread
	sess.Push("c")
	p.until(t, func() bool { return len(l.Messages()) == 4 })
	later := l.Unread()
	l.Disconnect()

	if before != 2 || afterRead != 0 || later != 1 {
		t.Errorf("unread %d, then %d, then %d", before, afterRead, later)
	}
}
