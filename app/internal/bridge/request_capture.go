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
	Body    string `json:"body"` // the text, or base64 when Binary
	Binary  bool   `json:"binary"`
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
	// Needs says what a message must be to be sent with it ("" for anything): JSON, for a request that sends JSON.
	Needs string `json:"needs"`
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
	Invalid int               `json:"invalid"` // not sent: not valid for what the destination sends
	Failed  int               `json:"failed"`
	Left    int               `json:"left"`
	Problem string            `json:"problem"`
}

// CaptureDataView is the choice of the data file request that reads a saved recording: it is open while the view has one.
type CaptureDataView struct {
	File string `json:"file"` // the saved file, relative to the collection
	// Name is what a new request is called unless another name is typed.
	Name     string              `json:"name"`
	Requests []CaptureTargetView `json:"requests"` // the data file requests that read a CSV and could read it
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
	Partial       int    `json:"partial"` // messages too long to keep whole, which arrived as the recording began
	File          string `json:"file"`    // the file it was saved to
	Unsaved       bool   `json:"unsaved"` // changed since it was saved to File
	Problem       string `json:"problem"`
	Busy          string `json:"busy"` // saving, sending or checking
	Ticked        int    `json:"ticked"`
	Edited        int    `json:"edited"`
	Added         int    `json:"added"`
	Masked        int    `json:"masked"`
	Hold          int    `json:"hold"` // the most messages a recording keeps
	// SentDone and SentOf are how many messages of the send under way have been dealt with, and how many there are.
	SentDone int `json:"sentDone"`
	SentOf   int `json:"sentOf"`
	// Page is the page of the messages that Messages holds, from 0, and Pages how many there are.
	Page  int `json:"page"`
	Pages int `json:"pages"`

	Messages []CaptureMessageView `json:"messages"`
	Targets  []CaptureTargetView  `json:"targets"`
	Report   *CaptureReportView   `json:"report"`
	Data     *CaptureDataView     `json:"data"`
}

func captureViewOf(node, name string, c *vm.Capture) CaptureView {
	ticked, edited, added, masked := c.Counts()
	lim := c.Limits()
	v := CaptureView{
		Node: node, Phase: string(c.Phase()), CanRecord: c.Phase() == vm.CaptureIdle && c.Live().State() == vm.LiveOpen,
		Max: lim.Max, ForSeconds: lim.ForSeconds, SuggestedFile: vm.CaptureFileFor(name),
		Count: c.Count(), Elapsed: c.Elapsed(), Percent: c.Percent(), Stopped: c.Stopped(), StoppedText: c.StoppedText(), Partial: c.Partial(),
		File: c.File(), Unsaved: c.Unsaved(), Problem: c.Problem(), Busy: c.Busy(), Hold: vm.CaptureHold,
		Ticked: ticked, Edited: edited, Added: added, Masked: masked,
		Messages: []CaptureMessageView{}, Targets: []CaptureTargetView{},
	}
	v.SentDone, v.SentOf = c.Progress()
	if c.Phase() != vm.CaptureRecorded {
		return v
	}
	rows, before := c.PageRows()
	v.Page, v.Pages = c.Page(), c.Pages()
	for i, r := range rows {
		v.Messages = append(v.Messages, CaptureMessageView{ID: r.ID, Number: before + i + 1, At: r.At.Format(time.TimeOnly), Type: r.Type, Body: r.Body, Binary: r.Binary, Include: r.Include, Origin: r.Origin, Masked: r.HoldsMask()})
	}
	v.Targets = captureTargetViews(c.Targets())
	if rep := c.Report(); rep != nil {
		v.Report = captureReportView(rep)
	}
	if c.UseData() {
		v.Data = &CaptureDataView{File: c.File(), Name: vm.DataRequestFor(c.File()), Requests: captureTargetViews(c.DataTargets())}
	}
	return v
}

func captureTargetViews(targets []vm.CaptureTarget) []CaptureTargetView {
	out := []CaptureTargetView{}
	for _, t := range targets {
		out = append(out, CaptureTargetView{Path: t.Path, Name: t.Name, Protocol: t.Protocol, Note: t.Note, Needs: t.Needs})
	}
	return out
}

func captureReportView(rep *vm.SendReport) *CaptureReportView {
	v := &CaptureReportView{To: rep.To, Dry: rep.Dry, Lines: []CaptureLineView{}, Sent: rep.Sent, Skipped: rep.Skipped, Invalid: rep.Invalid, Failed: rep.Failed, Left: rep.Left, Problem: rep.Problem}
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

// CapturePage shows another page of the recording's messages, from 0.
func (s *RequestService) CapturePage(node string, page int) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.SetPage(page); return nil })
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

// CaptureUseAsData saves the recording as a file of the collection when it is not saved (or changed since), then opens
// the choice of the data file request that reads it: the "capture" event says when, with the view's data. It says why
// it cannot start.
func (s *RequestService) CaptureUseAsData(node string) error {
	return s.withCapture(node, func(c *vm.Capture) error { return c.UseAsData() })
}

// CaptureUseData points a data file request at the saved recording and opens it. request is the path of one the
// collection has, or "" to make a new one called name (blank: named after the file). It says why it cannot.
func (s *RequestService) CaptureUseData(node, request, name string) error {
	return s.withCapture(node, func(c *vm.Capture) error {
		if !c.UseData() {
			return errors.New("there is no saved recording to use as data")
		}
		s.app.workspace.UseFileAsData(c.Collection(), c.File(), request, name, func(opened string) {
			c.CloseData()
			s.app.emit("open", opened)
		}, func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
		return nil
	})
}

// CaptureCloseData closes the choice of the data file request, leaving the saved file as it is.
func (s *RequestService) CaptureCloseData(node string) {
	_ = s.withCapture(node, func(c *vm.Capture) error { c.CloseData(); return nil })
}
