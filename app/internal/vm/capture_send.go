// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// CaptureTarget is a message request of the collection that can take the recorded messages, one at a time.
type CaptureTarget struct {
	Path     string
	Name     string
	Protocol string
	// Note says what is worth knowing before it is chosen, "" for nothing.
	Note string
	// Needs says what a message must be to be sent with it, "" for anything: a request that sends JSON takes only
	// messages that are JSON.
	Needs string
}

var readsPayload = regexp.MustCompile(`\{\{\s*payload\b`)

// sendTellEvery is how often the screen is told how far a send has come: a send of a thousand messages would otherwise
// tell it a thousand times.
const sendTellEvery = 100 * time.Millisecond

// sendProgress is how many of the messages of a send have been dealt with.
type sendProgress struct {
	done, total int
	told        time.Time
}

// start begins counting a send of total messages.
func (p *sendProgress) start(total int) { *p = sendProgress{total: total} }

// advance notes that done of total messages have been dealt with, and says whether the screen should be told now: the
// first time, then at most every sendTellEvery, and always at the end.
func (p *sendProgress) advance(done, total int, now time.Time) bool {
	p.done, p.total = done, total
	if done >= total || now.Sub(p.told) >= sendTellEvery {
		p.told = now
		return true
	}
	return false
}

// Targets lists the message requests of the collection that send a message, in the collection's order, other than the
// one that is being recorded: sending a recording to its own source would feed it back to itself.
func (c *Capture) Targets() []CaptureTarget {
	return sendTargets(c.req.Collection(), c.req.Target().Request)
}

// sendTargets lists the message requests of col that send a message, other than the one with the id skip.
func sendTargets(col model.Collection, skip model.ID) []CaptureTarget {
	var out []CaptureTarget
	for _, r := range col.Requests {
		if r.ID == skip {
			continue
		}
		v, ok := defaultVersion(r)
		if !ok || v.Async == nil || v.Async.Send == nil {
			continue
		}
		t := CaptureTarget{Path: r.Path, Name: r.Name, Protocol: v.Async.Protocol}
		if t.Name == "" {
			t.Name = r.Path
		}
		body := v.Async.Send.Body
		if !readsPayload.MatchString(body.Text) && !readsPayload.MatchString(body.JSON) {
			t.Note = "Its message does not read {{payload}}, so each message would send the same text."
		}
		if body.JSON != "" {
			t.Needs = "This request sends JSON, so a message must be valid JSON; the dry run says which are not."
		}
		out = append(out, t)
	}
	return out
}

func defaultVersion(r model.Request) (model.RequestVersion, bool) {
	for _, v := range r.Versions {
		if v.Label == r.Default {
			return v, true
		}
	}
	if len(r.Versions) > 0 {
		return r.Versions[0], true
	}
	return model.RequestVersion{}, false
}

// messages are the ticked rows, the first n of them when n is more than 0, numbered from 1 in the order they go.
func (c *Capture) messages(n int) []flowi.CapturedMessage {
	var out []flowi.CapturedMessage
	for _, r := range c.rows {
		if !r.Include || (n > 0 && len(out) >= n) {
			continue
		}
		out = append(out, flowi.CapturedMessage{Seq: len(out) + 1, At: r.At, Type: r.Type, Body: r.Body, Binary: r.Binary})
	}
	return out
}

// Save writes the ticked messages to a capture file inside the collection. A credential-named field is written as
// "(redacted)", as everywhere. It says why it cannot start; whether the write worked arrives with the next change.
func (c *Capture) Save(file string) error {
	clean, err := CaptureFile(file)
	if err != nil {
		return err
	}
	if !c.editable() {
		return errors.New("there is nothing recorded to save")
	}
	if len(c.messages(0)) == 0 {
		return errors.New("tick at least one message to save")
	}
	c.save(clean)
	return nil
}

func (c *Capture) save(file string) {
	msgs, rev, gen, collection := c.messages(0), c.rev, c.gen, c.req.Target().Collection
	c.busy, c.problem = "saving", ""
	c.changed()
	Run(c.w, func() error {
		_, err := c.b.SaveMessages(collection, file, msgs)
		return err
	}, func(err error) {
		if gen != c.gen {
			return
		}
		c.busy = ""
		if err != nil {
			c.problem = "The messages could not be saved: " + ErrorText(err)
			c.useData = false
		} else {
			c.file, c.savedRev = file, rev
		}
		c.changed()
	})
}

// Send sends the ticked messages, in order, one at a time, each with the request spec.To (which reads {{payload}},
// {{key}}, {{type}} and {{seq}}); with spec.Dry it lists what would be sent and sends nothing. It says why it cannot
// start; the outcome arrives as Report, and how far it has come as Progress.
func (c *Capture) Send(spec SendSpec) error {
	spec.To = strings.TrimSpace(spec.To)
	switch {
	case !c.editable():
		return errors.New("there is nothing recorded to send")
	case spec.To == "":
		return errors.New("choose the request that sends the messages")
	}
	msgs := c.messages(spec.First)
	if len(msgs) == 0 {
		return errors.New("tick at least one message to send")
	}
	if spec.ToName == "" {
		spec.ToName = spec.To
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.busy, c.problem, c.report = "sending", "", nil
	if spec.Dry {
		c.busy = "checking"
	}
	c.progress.start(len(msgs))
	gen, collection, env := c.gen, c.req.Target().Collection, c.env()
	c.changed()
	type outcome struct {
		got flowi.Replay
		err error
	}
	Run(c.w, func() outcome {
		got, err := c.b.PublishMessages(ctx, flowi.PublishOptions{
			Collection: collection, To: spec.To, Env: env, Messages: msgs, Dry: spec.Dry,
			OnProgress: func(done, total int) { c.w.Post(func() { c.advance(gen, done, total) }) },
		})
		return outcome{got, err}
	}, func(o outcome) {
		cancel()
		if gen != c.gen {
			return
		}
		c.cancel, c.busy = nil, ""
		c.report = sendReport(spec, msgs, o.got, o.err)
		c.changed()
	})
	return nil
}

// advance notes how far the send has come, and tells the screen now and then.
func (c *Capture) advance(gen, done, total int) {
	if gen == c.gen && c.cancel != nil && c.progress.advance(done, total, c.now()) {
		c.changed()
	}
}

// Progress is how many messages of the send under way have been dealt with, and how many there are; 0, 0 when no send
// is under way.
func (c *Capture) Progress() (done, total int) {
	if c.cancel == nil {
		return 0, 0
	}
	return c.progress.done, c.progress.total
}

// CancelSend stops a send that is under way after the message it is on.
func (c *Capture) CancelSend() {
	if c.cancel != nil {
		c.cancel()
	}
}

// DismissReport closes the report of a send.
func (c *Capture) DismissReport() {
	if c.report != nil {
		c.report = nil
		c.changed()
	}
}

// sendReport says what happened to each message: the library reports the ones it skipped, the ones not valid for the
// destination and the ones that failed, and the rest, in order, were sent up to where it stopped.
func sendReport(spec SendSpec, msgs []flowi.CapturedMessage, got flowi.Replay, err error) *SendReport {
	rep := &SendReport{To: spec.ToName, Dry: spec.Dry}
	failed, invalid := map[int]string{}, map[int]string{}
	for _, f := range got.Failed {
		failed[f.Seq] = f.Reason
	}
	for _, f := range got.Invalid {
		invalid[f.Seq] = f.Reason
	}
	reached := got.Sent + len(got.Failed) + len(got.Skipped) + len(got.Invalid)
	for i, m := range msgs {
		line := SendLine{Number: m.Seq, Body: m.Body}
		why, bad := failed[m.Seq]
		notValid, isInvalid := invalid[m.Seq]
		switch {
		case slices.Contains(got.Skipped, m.Seq):
			line.Result, line.Why = SendSkipped, "holds a masked secret"
			rep.Skipped++
		case isInvalid:
			line.Result, line.Why = SendInvalid, notValid
			rep.Invalid++
		case bad:
			line.Result, line.Why = SendFailed, why
			rep.Failed++
		case i >= reached:
			line.Result = SendNot
			rep.Left++
		case spec.Dry:
			line.Result = SendWould
			rep.Sent++
		default:
			line.Result = SendSent
			rep.Sent++
		}
		rep.Lines = append(rep.Lines, line)
	}
	switch {
	case errors.Is(err, context.Canceled):
		rep.Problem = "Stopped before every message was sent."
	case err != nil:
		rep.Problem = ErrorText(err)
	}
	return rep
}
