// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/vault"
)

// CapturePhase is where a recording of a live connection stands.
type CapturePhase string

// The phases of a recording.
const (
	CaptureIdle      CapturePhase = "idle"      // nothing recorded, nothing recording
	CaptureRecording CapturePhase = "recording" // messages are being kept as they arrive
	CaptureRecorded  CapturePhase = "recorded"  // stopped: the messages can be edited, saved and sent
)

// How a recording stopped.
const (
	StoppedCount = "count" // as many messages as asked for arrived
	StoppedTime  = "time"  // as long as asked for passed
	StoppedEnded = "ended" // the connection ended
	StoppedByYou = "stopped"
	StoppedFull  = "full" // as many bytes as a recording keeps arrived
)

// How a recorded message stands against what arrived.
const (
	OriginRecorded = "recorded"
	OriginEdited   = "edited"
	OriginAdded    = "added"
)

// What happened to a message when it was sent, or would be.
const (
	SendWould   = "would"   // a dry run: it would be sent
	SendSent    = "sent"    // it was sent
	SendSkipped = "skipped" // it holds a masked secret, so it was not sent
	SendInvalid = "invalid" // it is not valid for what the destination sends (not JSON, for a JSON destination), so it was not sent
	SendFailed  = "failed"  // the destination did not take it
	SendNot     = "not"     // the send was stopped before it came to it
)

const (
	// CaptureHold is the most messages one recording keeps, and captureBytes the most their bodies may come to.
	// Before: a recording held no more than the list of the connection does, 1000.
	CaptureHold  = 100_000
	captureBytes = 64 << 20
	// CapturePageSize is how many messages of a recording the window is given at a time.
	CapturePageSize = 100
	// captureTick is how often the time of a recording is told to the screen.
	captureTick = time.Second
)

// CaptureLimits say when a recording stops and where it is saved.
type CaptureLimits struct {
	// Max stops it after this many messages (1 to CaptureHold; 0 means CaptureHold).
	Max int
	// ForSeconds stops it after this long; 0 for as long as the connection lasts.
	ForSeconds int
	// File is a CSV inside the collection to write when it stops; "" writes nothing.
	File string
}

// CapturedRow is a message of a recording: as it arrived, changed, or added by the person.
type CapturedRow struct {
	ID       int // stable while the recording lives; the number a row is shown with is its place in the list
	At       time.Time
	Type     string
	Body     string // the text, or the bytes of a Binary message in base64
	Original string // what arrived, for a recorded or edited row
	Binary   bool
	Origin   string
	// Include says the message is sent and saved; an unticked one stays in the list.
	Include bool
}

// HoldsMask says the message carries the mask of a secret: sending it would send the mask in place of the secret.
func (r CapturedRow) HoldsMask() bool {
	if r.Binary {
		raw, err := base64.StdEncoding.DecodeString(r.Body)
		return err == nil && bytes.Contains(raw, []byte(vault.Mask))
	}
	return strings.Contains(r.Body, vault.Mask)
}

// SendSpec says where the recorded messages go and how many.
type SendSpec struct {
	// To is the path of the message request that sends each message.
	To string
	// ToName is how the destination is called on the screen.
	ToName string
	// First sends only the first this many ticked messages; 0 sends them all.
	First int
	// Dry lists what would be sent and sends nothing.
	Dry bool
}

// SendLine is one message of a send, and what happened to it.
type SendLine struct {
	Number int
	Body   string
	Result string // one of the Send* results
	Why    string // for a skipped, invalid or failed message
}

// SendReport is how a send, or a dry run, went.
type SendReport struct {
	To    string
	Dry   bool
	Lines []SendLine
	// Sent, Skipped (a masked secret), Invalid (not valid for the destination) and Failed count the messages by what
	// happened to them; Left are the ones not reached because the send was stopped.
	Sent, Skipped, Invalid, Failed, Left int
	// Problem is why the send stopped as a whole (the destination could not be found, say); "" when it ran.
	Problem string
}

// Capture is a recording of the messages a live connection receives. It keeps them until a count or a time is
// reached, the connection ends or the person stops it; then they can be edited (changed, ticked off, removed, added
// to), saved as a capture file in the collection and sent on with another message request. The connection is the
// one the person already has open, so recording opens nothing and the request's own receive count does not end it.
//
// Everything runs on the UI goroutine; saving and sending run on the worker.
type Capture struct {
	b     StreamsBackend
	w     *Worker
	live  *Live
	req   *Request      // the request the connection belongs to: its collection holds the capture files and the destinations
	env   func() string // the environment a send uses
	sched Scheduler
	now   func() time.Time

	phase    CapturePhase
	limits   CaptureLimits
	started  time.Time
	stopTick func()
	rows     []CapturedRow
	nextID   int
	stopped  string
	partial  int       // messages too long to have been kept whole, which arrived as the recording began
	bytes    int       // what the bodies of rows came to as they arrived
	page     int       // the page of rows the window shows, from 0
	seen     LiveState // the state of the connection when the screens were last told
	gen      int       // which recording the worker's answers belong to: a discarded one is not heard

	file     string // the file the messages were last saved to, relative to the collection
	rev      int    // changes to the rows, so a saved file can be told from the list as it stands
	savedRev int
	problem  string // why the file could not be written, or the recording could not start
	busy     string // "saving", "sending" or "checking" while the worker has the messages
	report   *SendReport
	cancel   context.CancelFunc
	progress sendProgress // how far the send that is under way has come
	useData  bool         // the person asked to use the saved file as data: the choice of the request is open

	onChange []func()
}

// NewCapture returns the recording of the connection live of the request req, with nothing recorded. env says the
// environment a send uses; sched runs the clock of the recording and now says what time it is.
func NewCapture(b StreamsBackend, w *Worker, live *Live, req *Request, env func() string, sched Scheduler, now func() time.Time) *Capture {
	c := &Capture{b: b, w: w, live: live, req: req, env: env, sched: sched, now: now, phase: CaptureIdle, seen: LiveIdle}
	live.OnReceived(c.received)
	live.OnChange(c.followConnection)
	return c
}

// OnChange registers f to run when anything about the recording changes.
func (c *Capture) OnChange(f func()) { c.onChange = append(c.onChange, f) }

func (c *Capture) changed() {
	for _, f := range c.onChange {
		f()
	}
}

// Live is the connection the recording listens to.
func (c *Capture) Live() *Live { return c.live }

// Phase says where the recording stands.
func (c *Capture) Phase() CapturePhase { return c.phase }

// Limits are what the recording was started with.
func (c *Capture) Limits() CaptureLimits { return c.limits }

// Rows are the recorded messages in the order they will be sent.
func (c *Capture) Rows() []CapturedRow { return c.rows }

// Count is how many messages are kept.
func (c *Capture) Count() int { return len(c.rows) }

// Elapsed is how long the recording has run, in whole seconds, while it runs.
func (c *Capture) Elapsed() int {
	if c.phase != CaptureRecording {
		return 0
	}
	return int(c.now().Sub(c.started) / time.Second)
}

// Percent is how far a recording has come toward its limit: the nearer of the count and the time, 0 to 100.
func (c *Capture) Percent() int {
	if c.phase == CaptureIdle {
		return 0
	}
	if c.phase == CaptureRecorded {
		return 100
	}
	pct := len(c.rows) * 100 / max(c.limits.Max, 1)
	if c.limits.ForSeconds > 0 {
		pct = max(pct, c.Elapsed()*100/c.limits.ForSeconds)
	}
	pct = max(pct, c.bytes/(captureBytes/100))
	return min(pct, 100)
}

// StoppedText says in words why the recording ended, "" while it runs or before it began.
func (c *Capture) StoppedText() string {
	switch c.stopped {
	case StoppedCount:
		return "stopped at the count"
	case StoppedTime:
		return "stopped at the time limit"
	case StoppedEnded:
		return "the connection ended"
	case StoppedByYou:
		return "stopped by you"
	case StoppedFull:
		return "stopped when the recording was full, at 64 MiB"
	}
	return ""
}

// Stopped says why the recording ended (one of the Stopped* values); "" while it runs or before it began.
func (c *Capture) Stopped() string { return c.stopped }

// Partial is how many messages were left out because they arrived as the recording began, too long to have been
// kept whole.
func (c *Capture) Partial() int { return c.partial }

// Pages is how many pages of CapturePageSize the messages make, at least 1.
func (c *Capture) Pages() int { return max(1, (len(c.rows)+CapturePageSize-1)/CapturePageSize) }

// Page is the page the window shows, from 0.
func (c *Capture) Page() int { return min(c.page, c.Pages()-1) }

// SetPage shows the page n, or the nearest there is.
func (c *Capture) SetPage(n int) {
	n = max(0, min(n, c.Pages()-1))
	if n != c.Page() {
		c.page = n
		c.changed()
	}
}

// PageRows are the messages of the page shown, and how many come before them.
func (c *Capture) PageRows() (rows []CapturedRow, before int) {
	before = c.Page() * CapturePageSize
	return c.rows[before:min(before+CapturePageSize, len(c.rows))], before
}

// File is the file the messages were last saved to, "" when none was.
func (c *Capture) File() string { return c.file }

// Unsaved says the list has changed since it was saved to File.
func (c *Capture) Unsaved() bool { return c.file != "" && c.rev != c.savedRev }

// Problem is why the last save or start failed, "" for none.
func (c *Capture) Problem() string { return c.problem }

// Busy says what the worker is doing with the messages: "saving", "sending" or "checking" (a dry run); "" for nothing.
func (c *Capture) Busy() string { return c.busy }

// Report is how the last send, or dry run, went; nil when there is none.
func (c *Capture) Report() *SendReport { return c.report }

// Counts says how many messages are ticked, changed and added by the person, and how many hold a masked secret.
func (c *Capture) Counts() (ticked, edited, added, masked int) {
	for _, r := range c.rows {
		if r.Include {
			ticked++
		}
		switch r.Origin {
		case OriginEdited:
			edited++
		case OriginAdded:
			added++
		}
		if r.HoldsMask() {
			masked++
		}
	}
	return ticked, edited, added, masked
}

// Start begins recording what the open connection receives from now on. It says why it cannot: no connection is
// open, a recording is under way, or an earlier one has not been discarded.
func (c *Capture) Start(l CaptureLimits) error {
	switch {
	case c.phase == CaptureRecording:
		return errors.New("a recording is already under way")
	case c.phase == CaptureRecorded:
		return errors.New("discard the recording you have before you start another")
	case c.live.State() != LiveOpen:
		return errors.New("connect first: a recording keeps what the open connection receives")
	}
	if l.Max <= 0 || l.Max > CaptureHold {
		l.Max = CaptureHold
	}
	if l.ForSeconds < 0 {
		l.ForSeconds = 0
	}
	l.File = strings.TrimSpace(l.File)
	if l.File != "" {
		clean, err := CaptureFile(l.File)
		if err != nil {
			return err
		}
		l.File = clean
	}
	c.limits, c.phase, c.started = l, CaptureRecording, c.now()
	c.rows, c.nextID, c.stopped, c.partial, c.bytes, c.page, c.problem, c.report = nil, 0, "", 0, 0, 0, "", nil
	c.file, c.rev, c.savedRev, c.busy, c.useData = "", 0, 0, "", false
	c.gen++
	c.live.KeepFull(true)
	c.scheduleTick()
	c.changed()
	return nil
}

func (c *Capture) scheduleTick() {
	c.stopTick = c.sched.After(captureTick, c.tick)
}

// tick tells the screen the time, and ends a recording whose time has passed.
func (c *Capture) tick() {
	if c.phase != CaptureRecording {
		return
	}
	if c.limits.ForSeconds > 0 && c.Elapsed() >= c.limits.ForSeconds {
		c.finish(StoppedTime)
		return
	}
	c.scheduleTick()
	c.changed()
}

// received keeps a message of the connection while recording.
func (c *Capture) received(m LiveMessage) {
	if c.phase != CaptureRecording {
		return
	}
	text := m.Text()
	if m.Binary {
		text = base64.StdEncoding.EncodeToString(m.Raw())
	}
	// A cut message with nothing whole behind it was listed before the recording asked for whole messages: sending the
	// start of it would send something that never was.
	if m.Cut && ((m.Binary && m.Raw() == nil) || (!m.Binary && len(text) <= len(m.Body))) {
		c.partial++
		return
	}
	c.nextID++
	c.rev++
	c.bytes += len(text)
	c.rows = append(c.rows, CapturedRow{ID: c.nextID, At: m.At, Type: m.Type, Body: text, Original: text, Binary: m.Binary, Origin: OriginRecorded, Include: true})
	switch {
	case len(c.rows) >= c.limits.Max:
		c.finish(StoppedCount)
	case c.bytes >= captureBytes:
		c.finish(StoppedFull)
	}
}

// followConnection ends the recording when the connection does. The connection tells the screens once for the messages
// of a burst, which is when the count of a recording moves, so the recording tells them then too.
func (c *Capture) followConnection() {
	switch state := c.live.State(); {
	case c.phase == CaptureRecording && state != LiveOpen:
		c.finish(StoppedEnded)
	case c.phase == CaptureRecording:
		c.changed()
	case state != c.seen:
		c.changed() // whether a recording can start depends on the connection being open
	}
	c.seen = c.live.State()
}

// Stop ends the recording; what was kept stays to be edited, saved and sent.
func (c *Capture) Stop() {
	if c.phase == CaptureRecording {
		c.finish(StoppedByYou)
	}
}

// finish ends the recording for a reason and writes the file the person asked for.
func (c *Capture) finish(reason string) {
	c.phase, c.stopped = CaptureRecorded, reason
	if c.stopTick != nil {
		c.stopTick()
		c.stopTick = nil
	}
	c.live.KeepFull(false)
	c.changed()
	if c.limits.File != "" && len(c.rows) > 0 {
		c.save(c.limits.File)
	}
}
