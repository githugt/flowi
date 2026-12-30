// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/transport"
)

// LiveState is where a kept-open connection stands.
type LiveState string

// The states of a kept-open connection.
const (
	LiveIdle       LiveState = "idle"       // never connected from this screen, or disconnected by the person
	LiveConnecting LiveState = "connecting" // the handshake is under way
	LiveOpen       LiveState = "open"
	LiveEnded      LiveState = "ended" // the server closed it, or the connection was lost: Error says which
)

const (
	// liveKeep is how many messages the screen holds: the newest, the older ones are counted and dropped.
	liveKeep = 1000
	// liveBodyMax is how much of one message's body the list holds.
	liveBodyMax = 16 << 10
	// liveFlush is how long the messages that arrive in a burst are gathered before the screen is told.
	liveFlush = 80 * time.Millisecond
	// liveSendLimit is how long a send may take: a peer that stopped reading must not hold the window.
	liveSendLimit = 15 * time.Second
	// liveWait is how long one wait for a message lasts before it asks again: the connection has no end of its own.
	liveWait = time.Hour
)

// LiveMessage is one message of a kept-open connection, sent or received.
type LiveMessage struct {
	Seq       int
	Direction string // sent or received
	At        time.Time
	Type      string // the protocol's name for it: text or binary frame, an SSE event name
	Body      string // the text, or a note of how big a binary message was; cut at liveBodyMax
	Binary    bool
	Size      int
	Cut       bool // the body was longer than the list holds
	// full is the whole text of a message that was cut, kept only while KeepFull is on: a recording needs the message
	// as it was, not as the list shows it.
	full string
	// raw is a binary message's bytes, secrets masked: of a short message always, of a long one only while KeepFull is on.
	raw []byte
}

// Raw is a binary message's bytes as far as they were kept, nil for a text message or a long one that was not.
func (m LiveMessage) Raw() []byte { return m.raw }

// Live is a connection the person keeps open from a message request's screen: they send over it and read what comes
// as long as they like, then disconnect. It is the opposite of a send, which sends once and waits for a count.
//
// Goroutine ownership: Connect starts one reader goroutine per connection; it ends when Disconnect cancels its context
// or the connection ends. It never waits for the UI goroutine while the UI goroutine waits for it. Everything else runs on the UI goroutine.
type Live struct {
	b        ProtocolsBackend
	w        *Worker
	state    LiveState
	err      string
	target   string
	canSend  bool
	prefill  string
	messages []LiveMessage
	dropped  int
	seq      int
	// pausedAt is the sequence number of the last message listed when the list was paused; paused says it is. Messages
	// still arrive and are kept (and saved with the response), but the list does not move until it is resumed.
	paused   bool
	pausedAt int
	// readSeq is the last message the person has seen: Unread counts the received ones after it.
	readSeq  int
	kept     *engine.Kept
	cancel   context.CancelFunc
	onChange []func()
	onRecord []func(t flowi.RequestTarget, version string, rec *engine.Record, err error)
	// onReceived are told of each received message as it is listed; keepFull makes cut messages carry their whole text.
	onReceived []func(LiveMessage)
	keepFull   atomic.Bool
	at         flowi.RequestTarget // the request the connection was made from, and its version's label
	label      string

	mu         sync.Mutex // guards incoming and flushing: the reader goroutine adds, the UI goroutine takes
	incoming   []LiveMessage
	flushing   bool
	generation int // which connection the reader belongs to: a late message of an earlier one is dropped
}

// NewLive returns the live connection of a request, not yet connected.
func NewLive(b ProtocolsBackend, w *Worker) *Live { return &Live{b: b, w: w, state: LiveIdle} }

// OnChange registers f to run when anything about the connection changes.
func (l *Live) OnChange(f func()) { l.onChange = append(l.onChange, f) }

// OnRecord registers f to run when a connection that carried messages has ended and its record was made: the request's
// latest saved response. err is why the record could not be saved, when it could not.
func (l *Live) OnRecord(f func(t flowi.RequestTarget, version string, rec *engine.Record, err error)) {
	l.onRecord = append(l.onRecord, f)
}

// OnReceived registers f to run, on the UI goroutine, with each message received once it is listed. A recording of the
// connection is built on it.
func (l *Live) OnReceived(f func(LiveMessage)) { l.onReceived = append(l.onReceived, f) }

// KeepFull says whether a message that is cut for the list also keeps its whole text (for a recording, which must not
// send half a message). It applies to the messages that arrive from then on.
func (l *Live) KeepFull(on bool) { l.keepFull.Store(on) }

// Text is the message as received: the whole text of a cut message when KeepFull was on as it arrived, else the body.
func (m LiveMessage) Text() string {
	if m.full != "" {
		return m.full
	}
	return m.Body
}

func (l *Live) changed() {
	for _, f := range l.onChange {
		f()
	}
}

// State says where the connection stands.
func (l *Live) State() LiveState { return l.state }

// Error is why the connection ended or could not be made, "" when nothing went wrong.
func (l *Live) Error() string { return l.err }

// Target is where it is connected, with secrets masked.
func (l *Live) Target() string { return l.target }

// CanSend says whether the connection sends at all (an event stream only receives).
func (l *Live) CanSend() bool { return l.canSend }

// Prefill is the message the request itself would send: the composer starts with it.
func (l *Live) Prefill() string { return l.prefill }

// Messages are the messages held, oldest first, and Dropped how many older ones were let go.
func (l *Live) Messages() []LiveMessage { return l.messages }

// Shown is the messages the list shows: all of them, or up to the one that was last when it was paused.
//
// Before: a busy stream moved the list under the pointer, so a message could not be read or selected, and the only way to
// hold it still was to disconnect.
func (l *Live) Shown() []LiveMessage {
	if !l.paused {
		return l.messages
	}
	n := 0
	for n < len(l.messages) && l.messages[n].Seq <= l.pausedAt {
		n++
	}
	return l.messages[:n]
}

// Paused says the list is held still.
func (l *Live) Paused() bool { return l.paused }

// Waiting is how many messages came while the list was paused: they are kept, and appear on Resume.
func (l *Live) Waiting() int {
	if !l.paused {
		return 0
	}
	return len(l.messages) - len(l.Shown())
}

// Pause holds the list still while the connection goes on. It does nothing without a list to hold.
func (l *Live) Pause() {
	if l.paused || (l.state != LiveOpen && len(l.messages) == 0) {
		return
	}
	l.paused, l.pausedAt = true, l.seq
	l.changed()
}

// Resume lets the list move again, with everything that came meanwhile.
func (l *Live) Resume() {
	if !l.paused {
		return
	}
	l.paused = false
	l.changed()
}

// Unread is how many messages were received that the person has not seen: those after the last MarkRead.
func (l *Live) Unread() int {
	n := 0
	for i := len(l.messages) - 1; i >= 0 && l.messages[i].Seq > l.readSeq; i-- {
		if l.messages[i].Direction == "received" {
			n++
		}
	}
	return n
}

// MarkRead says everything received so far was seen. It tells the screens only when that changes the unread count.
func (l *Live) MarkRead() {
	had := l.Unread() > 0
	l.readSeq = l.seq
	if had {
		l.changed()
	}
}

// Dropped is how many of the oldest messages are no longer held.
func (l *Live) Dropped() int { return l.dropped }

// Connect opens the connection of the request req as its selected version, as edited, in the selected environment
// says, and starts reading what arrives. It does nothing while a connection is open or being made.
func (l *Live) Connect(req *Request, env string) {
	if l.state == LiveConnecting || l.state == LiveOpen {
		return
	}
	version, target := req.Current(), req.Target()
	l.at, l.label = target, version.Label
	l.state, l.err, l.messages, l.dropped, l.seq, l.prefill = LiveConnecting, "", nil, 0, 0, ""
	l.paused, l.pausedAt, l.readSeq = false, 0, 0
	l.generation++
	gen := l.generation
	l.changed()
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	type outcome struct {
		kept *engine.Kept
		err  error
	}
	Run(l.w, func() outcome {
		kept, err := l.b.OpenConnection(ctx, target, version, flowi.SendOptions{Env: env, Version: version.Label})
		return outcome{kept, err}
	}, func(o outcome) {
		if gen != l.generation || l.state != LiveConnecting { // disconnected while connecting
			if o.kept != nil {
				_ = o.kept.Close() // nobody wants this one any more
			}
			return
		}
		if o.err != nil {
			l.state, l.err = LiveEnded, o.err.Error()
			l.changed()
			return
		}
		l.kept, l.state, l.target, l.canSend, l.prefill = o.kept, LiveOpen, o.kept.Target, o.kept.CanSend, o.kept.Prefill
		go l.read(ctx, o.kept, gen)
		l.changed()
	})
}

// read takes what arrives from the connection and hands it to the screen, until the connection ends.
func (l *Live) read(ctx context.Context, kept *engine.Kept, gen int) {
	for {
		got, err := kept.Session.Receive(ctx, transport.Receive{Count: 1, Timeout: liveWait})
		for _, m := range got {
			l.add(gen, kept, m)
		}
		if errors.Is(err, transport.ErrTimeout) {
			continue
		}
		if err != nil {
			if ctx.Err() == nil {
				msg := kept.Mask(err.Error())
				l.w.Post(func() { l.ended(gen, msg) })
			}
			return
		}
	}
}

// add queues a message from the reader goroutine and schedules the flush that tells the screen.
func (l *Live) add(gen int, kept *engine.Kept, m transport.Message) {
	kept.Note(m)
	lm := liveMessageOf(m, kept, l.keepFull.Load())
	l.mu.Lock()
	l.incoming = append(l.incoming, lm)
	first := !l.flushing
	l.flushing = true
	l.mu.Unlock()
	if first {
		time.AfterFunc(liveFlush, func() { l.w.Post(func() { l.flush(gen) }) })
	}
}

// flush moves the messages that arrived to the held list.
func (l *Live) flush(gen int) {
	l.mu.Lock()
	got := l.incoming
	l.incoming, l.flushing = nil, false
	l.mu.Unlock()
	if gen != l.generation || len(got) == 0 {
		return
	}
	for _, m := range got {
		l.listReceived(m)
	}
	l.changed()
}

// listReceived lists a received message and tells whoever follows what is received.
func (l *Live) listReceived(m LiveMessage) {
	l.append(m)
	listed := l.messages[len(l.messages)-1]
	for _, f := range l.onReceived {
		f(listed)
	}
}

func (l *Live) append(m LiveMessage) {
	l.seq++
	m.Seq = l.seq
	l.messages = append(l.messages, m)
	if over := len(l.messages) - liveKeep; over > 0 {
		l.messages = append([]LiveMessage(nil), l.messages[over:]...)
		l.dropped += over
	}
}

// ended notes that the connection ended by itself: the server closed it, or it was lost.
func (l *Live) ended(gen int, why string) {
	if gen != l.generation || l.state != LiveOpen {
		return
	}
	l.flush(gen) // what arrived before the end is shown before it
	l.state, l.err = LiveEnded, why
	l.record(errors.New(why))
	l.closeKept()
	l.changed()
}

func (l *Live) closeKept() {
	if l.cancel != nil {
		l.cancel()
	}
	if l.kept != nil {
		_ = l.kept.Close() // the connection is going away; a goodbye that failed changes nothing
		l.kept = nil
	}
}

// Send sends text over the connection and adds it to the list as sent. It says why when it cannot.
func (l *Live) Send(text string) error {
	if l.state != LiveOpen || l.kept == nil {
		return errors.New("not connected")
	}
	if !l.canSend {
		return errors.New("this connection only receives")
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveSendLimit)
	defer cancel()
	sent, err := l.kept.Session.Send(ctx, transport.Message{Body: []byte(text)})
	if err != nil {
		return errors.New(l.kept.Mask(err.Error()))
	}
	l.kept.Note(sent)
	l.append(liveMessageOf(sent, l.kept, false))
	l.changed()
	return nil
}

// Disconnect closes the connection, whatever it is doing, and keeps the messages for reading.
func (l *Live) Disconnect() {
	if l.state != LiveOpen && l.state != LiveConnecting {
		return
	}
	l.generation++ // a message or an end that is already on its way belongs to this connection, which is over
	l.flushPending()
	l.state, l.err = LiveIdle, ""
	l.record(nil)
	l.closeKept()
	l.changed()
}

// record has what the connection carried made the request's latest saved response, and tells whoever listens. cause is
// why it ended, nil when the person closed it. The connection is closed by the caller.
func (l *Live) record(cause error) {
	kept, at, label := l.kept, l.at, l.label
	if kept == nil || len(l.onRecord) == 0 {
		return
	}
	type outcome struct {
		rec *engine.Record
		err error
	}
	Run(l.w, func() outcome {
		rec, err := kept.Finish(cause)
		return outcome{rec, err}
	}, func(o outcome) {
		if o.rec == nil && o.err == nil {
			return
		}
		for _, f := range l.onRecord {
			f(at, label, o.rec, o.err)
		}
	})
}

// flushPending keeps the messages that had arrived but not been listed, so a disconnect does not lose the last ones.
func (l *Live) flushPending() {
	l.mu.Lock()
	got := l.incoming
	l.incoming, l.flushing = nil, false
	l.mu.Unlock()
	for _, m := range got {
		l.listReceived(m)
	}
}

// Clear empties the list, keeping an open connection. A connection that had ended is let go as well, so the screen can
// go back to what it showed before.
func (l *Live) Clear() {
	l.messages, l.dropped = nil, 0
	l.paused, l.pausedAt = false, 0
	if l.state == LiveEnded {
		l.state, l.err = LiveIdle, ""
	}
	l.changed()
}

// liveMessageOf lists a message: text as it is, binary as a note of its size, long ones cut.
func liveMessageOf(m transport.Message, kept *engine.Kept, keepFull bool) LiveMessage {
	lm := LiveMessage{Direction: m.Direction, At: m.At, Type: m.Type, Size: len(m.Body), Cut: len(m.Body) > liveBodyMax}
	// Before: a long binary message was trimmed until what was left read as text, and was listed as that text.
	if !utf8.Valid(m.Body) {
		lm.Binary, lm.Body = true, fmt.Sprintf("%d bytes of binary data", len(m.Body))
		if keepFull || !lm.Cut {
			lm.raw = []byte(kept.Mask(string(m.Body)))
		}
		return lm
	}
	body := m.Body
	if lm.Cut {
		body = body[:liveBodyMax]
		if keepFull {
			lm.full = kept.Mask(string(m.Body))
		}
		for len(body) > 0 && !utf8.Valid(body) { // do not cut a character in two
			body = body[:len(body)-1]
		}
	}
	lm.Body = kept.Mask(strings.ToValidUTF8(string(body), ""))
	return lm
}
