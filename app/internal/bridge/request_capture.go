// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"time"

	"github.com/githugt/flowi/app/internal/vm"
)

// The messages a live connection received can be recorded from its screen, edited, saved as a file of the collection
// and sent on with another message request. The recording is kept per open request, beside its connection.

// sendLinesShown is how many lines of a send the window is given; the rest are counted.
const sendLinesShown = 200

// CaptureMessageView is a message of a recording.
type CaptureMessageView struct {
	ID      int    `json:"id"`
	Number  int    `json:"number"` // its place in the list, from 1
	At      string `json:"at"`
	Type    string `json:"type"`
	Body    string `json:"body"`
	Include bool   `json:"include"`
	Origin  string `json:"origin"` // recorded, edited or added
	// Masked says the message carries the mask of a secret, so it is not sent unless it is changed.
	Masked bool `json:"masked"`
}

// CaptureTargetView is a message request that can take the messages of a recording.
type CaptureTargetView struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Note     string `json:"note"`
}

// CaptureLineView is one message of a send and what happened to it.
type CaptureLineView struct {
	Number int    `json:"number"`
	Body   string `json:"body"`
	Result string `json:"result"` // would, sent, skipped, failed or not
	Why    string `json:"why"`
}

// CaptureReportView is how a send, or a dry run, went.
type CaptureReportView struct {
	To      string            `json:"to"`
	Dry     bool              `json:"dry"`
	Lines   []CaptureLineView `json:"lines"`
	More    int               `json:"more"` // lines that were left out of Lines
	Sent    int               `json:"sent"`
	Skipped int               `json:"skipped"`
	Failed  int               `json:"failed"`
	Left    int               `json:"left"`
	Problem string            `json:"problem"`
}

// CaptureView is the recording of a request's connection: published as the "capture" event on every change, and
// returned by CaptureState. The messages and the destinations are listed once there is a recording to work on.
type CaptureView struct {
	Node  string `json:"node"`
	Phase string `json:"phase"` // idle, recording or recorded
	// CanRecord says the connection is open and nothing is recorded yet.
	CanRecord bool `json:"canRecord"`
	// Max, ForSeconds and File are what the recording was started with.
	Max           int    `json:"max"`
	ForSeconds    int    `json:"forSeconds"`
	SuggestedFile string `json:"suggestedFile"`
	Count         int    `json:"count"`
	Elapsed       int    `json:"elapsed"`
	Percent       int    `json:"percent"`
	Stopped       string `json:"stopped"` // count, time, ended or stopped
	StoppedText   string `json:"stoppedText"`
	NotText       int    `json:"notText"` // messages that were not text and so were not kept
	File          string `json:"file"`    // the file it was saved to
	Unsaved       bool   `json:"unsaved"` // changed since it was saved to File
	Problem       string `json:"problem"`
	Busy          string `json:"busy"` // saving, sending or checking
	Ticked        int    `json:"ticked"`
	Edited        int    `json:"edited"`
	Added         int    `json:"added"`
	Masked        int    `json:"masked"`
	Hold          int    `json:"hold"` // the most messages a recording keeps

	Messages []CaptureMessageView `json:"messages"`
	Targets  []CaptureTargetView  `json:"targets"`
	Report   *CaptureReportView   `json:"report"`
}

func captureViewOf(node, name string, c *vm.Capture) CaptureView {
	ticked, edited, added, masked := c.Counts()
	lim := c.Limits()
	v := CaptureView{
		Node: node, Phase: string(c.Phase()), CanRecord: c.Phase() == vm.CaptureIdle && c.Live().State() == vm.LiveOpen,
		Max: lim.Max, ForSeconds: lim.ForSeconds, SuggestedFile: vm.CaptureFileFor(name),
		Count: c.Count(), Elapsed: c.Elapsed(), Percent: c.Percent(), Stopped: c.Stopped(), StoppedText: c.StoppedText(), NotText: c.NotText(),
		File: c.File(), Unsaved: c.Unsaved(), Problem: c.Problem(), Busy: c.Busy(), Hold: vm.CaptureHold,
		Ticked: ticked, Edited: edited, Added: added, Masked: masked,
		Messages: []CaptureMessageView{}, Targets: []CaptureTargetView{},
	}
	if c.Phase() != vm.CaptureRecorded {
		return v
	}
	for i, r := range c.Rows() {
		v.Messages = append(v.Messages, CaptureMessageView{ID: r.ID, Number: i + 1, At: r.At.Format(time.TimeOnly), Type: r.Type, Body: r.Body, Include: r.Include, Origin: r.Origin, Masked: r.HoldsMask()})
	}
	for _, t := range c.Targets() {
		v.Targets = append(v.Targets, CaptureTargetView{Path: t.Path, Name: t.Name, Protocol: t.Protocol, Note: t.Note})
	}
	if rep := c.Report(); rep != nil {
		v.Report = captureReportView(rep)
	}
	return v
}

func captureReportView(rep *vm.SendReport) *CaptureReportView {
	v := &CaptureReportView{To: rep.To, Dry: rep.Dry, Lines: []CaptureLineView{}, Sent: rep.Sent, Skipped: rep.Skipped, Failed: rep.Failed, Left: rep.Left, Problem: rep.Problem}
	for i, l := range rep.Lines {
		if i == sendLinesShown {
			v.More = len(rep.Lines) - sendLinesShown
			break
		}
		v.Lines = append(v.Lines, CaptureLineView{Number: l.Number, Body: l.Body, Result: l.Result, Why: l.Why})
	}
	return v
}

// captureOf is the recording of the open request o, made on first use. It follows the connection of o: a request that
// was closed and opened again has a new connection and so a new recording.
func (s *RequestService) captureOf(node string, o *openRequest) *vm.Capture {
	if o.capture == nil {
		c := vm.NewCapture(s.app.backend, s.app.worker, o.live, o.req, s.app.workspace.SelectedEnv, s.app.scheduler, time.Now)
		c.OnChange(func() { s.app.emit("capture", captureViewOf(node, o.req.Draft().Name, c)) })
		o.capture = c
	}
	return o.capture
}

// withCapture runs f on the recording of the request of node, and says why when it is not open.
func (s *RequestService) withCapture(node string, f func(c *vm.Capture) error) error {
	err := errors.New("the request is not open")
	s.with(node, func(o *openRequest) { err = f(s.captureOf(node, o)) })
	return err
}

// CaptureState is the recording of the request now.
func (s *RequestService) CaptureState(node string) CaptureView {
	v := CaptureView{Node: node, Phase: string(vm.CaptureIdle), Messages: []CaptureMessageView{}, Targets: []CaptureTargetView{}, Hold: vm.CaptureHold}
	s.with(node, func(o *openRequest) { v = captureViewOf(node, o.req.Draft().Name, s.captureOf(node, o)) })
	return v
}

// CaptureStart starts keeping the messages the open connection receives, until most messages (0: as many as the list
// holds) or forSeconds seconds (0: no time limit) have passed, the connection ends or CaptureStop is called. A file,
// when given, is a CSV inside the collection that the messages are written to when the recording stops.
func (s *RequestService) CaptureStart(node string, most, forSeconds int, file string) error {
	return s.withCapture(node, func(c *vm.Capture) error {
		return c.Start(vm.CaptureLimits{Max: most, ForSeconds: forSeconds, File: file})
	})
}

// CaptureStop ends the recording; what was kept stays to be edited, saved and sent.
func (s *RequestService) CaptureStop(node string) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.Stop(); return nil })
}

// CaptureDiscard throws the recording away. A file it was saved to stays.
func (s *RequestService) CaptureDiscard(node string) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.Discard(); return nil })
}

// CaptureSetBody changes a message of the recording.
func (s *RequestService) CaptureSetBody(node string, id int, body string) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.SetBody(id, body); return nil })
}

// CaptureUndo puts a changed message back as it arrived.
func (s *RequestService) CaptureUndo(node string, id int) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.Undo(id); return nil })
}

// CaptureInclude ticks a message on or off: an unticked one is neither saved nor sent.
func (s *RequestService) CaptureInclude(node string, id int, on bool) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.SetInclude(id, on); return nil })
}

// CaptureRemove takes a message out of the recording.
func (s *RequestService) CaptureRemove(node string, id int) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.Remove(id); return nil })
}

// CaptureAdd adds a message of the person's own after the message with id after (0: at the end), sent as written.
func (s *RequestService) CaptureAdd(node string, after int, body string) error {
	return s.withCapture(node, func(c *vm.Capture) error { return c.Add(after, body) })
}

// CaptureSave writes the ticked messages as a CSV inside the collection (captures/orders.csv); it says why it cannot
// start, and whether the write worked arrives with the "capture" event.
func (s *RequestService) CaptureSave(node, file string) error {
	return s.withCapture(node, func(c *vm.Capture) error { return c.Save(file) })
}

// CaptureSend sends the ticked messages, in order and one at a time, each with the message request to (its path in
// the collection), which reads {{payload}}, {{key}}, {{type}} and {{seq}}. first sends only the first this many
// (0: all). With dry it lists what would be sent and sends nothing. How it went arrives with the "capture" event.
func (s *RequestService) CaptureSend(node, to string, first int, dry bool) error {
	return s.withCapture(node, func(c *vm.Capture) error {
		name := to
		for _, t := range c.Targets() {
			if t.Path == to {
				name = t.Name
			}
		}
		return c.Send(vm.SendSpec{To: to, ToName: name, First: first, Dry: dry})
	})
}

// CaptureCancelSend stops a send that is under way after the message it is on.
func (s *RequestService) CaptureCancelSend(node string) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.CancelSend(); return nil })
}

// CaptureDismiss closes the report of a send.
func (s *RequestService) CaptureDismiss(node string) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.DismissReport(); return nil })
}
