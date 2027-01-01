// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// FileReplay sends the messages of a capture file that is already in the collection (yesterday's recording) with a
// message request, with the same choices, dry run, report and progress as a recording that was just made. The messages
// are those of the file as it is: to change them, open the file as data or record again.
//
// Everything runs on the UI goroutine; reading and sending run on the worker.
type FileReplay struct {
	b    StreamsBackend
	w    *Worker
	col  model.Collection
	file string
	env  func() string
	now  func() time.Time

	msgs     []flowi.CapturedMessage
	loaded   bool
	problem  string
	busy     string // "sending" or "checking"
	report   *SendReport
	cancel   context.CancelFunc
	progress sendProgress
	closed   bool

	onChange []func()
}

// NewFileReplay returns the replay of file (relative to the folder of col, a capture file) with the messages not read yet:
// call Load. env says the environment a send uses.
func NewFileReplay(b StreamsBackend, w *Worker, col model.Collection, file string, env func() string, now func() time.Time) *FileReplay {
	return &FileReplay{b: b, w: w, col: col, file: file, env: env, now: now}
}

// OnChange registers f to run when anything about the replay changes.
func (r *FileReplay) OnChange(f func()) { r.onChange = append(r.onChange, f) }

func (r *FileReplay) changed() {
	for _, f := range r.onChange {
		f()
	}
}

// File is the capture file, relative to the collection.
func (r *FileReplay) File() string { return r.file }

// Collection is the id of the collection that holds the file.
func (r *FileReplay) Collection() model.ID { return r.col.Manifest.ID }

// Count is how many messages the file holds, once it is read.
func (r *FileReplay) Count() int { return len(r.msgs) }

// Loaded says the file has been read, whether it worked or not.
func (r *FileReplay) Loaded() bool { return r.loaded }

// Problem is why the file could not be read, or a send could not start, "" for none.
func (r *FileReplay) Problem() string { return r.problem }

// Busy says what the worker is doing: "sending" or "checking" (a dry run); "" for nothing.
func (r *FileReplay) Busy() string { return r.busy }

// Report is how the last send, or dry run, went; nil when there is none.
func (r *FileReplay) Report() *SendReport { return r.report }

// Targets lists the message requests of the collection that send a message: any of them, the file belongs to no request.
func (r *FileReplay) Targets() []CaptureTarget { return sendTargets(r.col, "") }

// Progress is how many messages of the send under way have been dealt with, and how many there are; 0, 0 when no send
// is under way.
func (r *FileReplay) Progress() (done, total int) {
	if r.cancel == nil {
		return 0, 0
	}
	return r.progress.done, r.progress.total
}

// Load reads the messages of the file. What it found, or why it could not, arrives as a change.
func (r *FileReplay) Load() {
	collection, file := r.col.Manifest.ID, r.file
	type read struct {
		msgs []flowi.CapturedMessage
		err  error
	}
	Run(r.w, func() read {
		msgs, err := r.b.ReadMessages(collection, file)
		return read{msgs, err}
	}, func(got read) {
		if r.closed {
			return
		}
		r.loaded = true
		if got.err != nil {
			r.problem = "The file could not be read: " + ErrorText(got.err)
		} else {
			r.msgs = got.msgs
		}
		r.changed()
	})
}

// Send sends the first spec.First messages of the file (0: all), in order, one at a time, each with the request
// spec.To; with spec.Dry it lists what would be sent and sends nothing. It says why it cannot start; the outcome
// arrives as Report, and how far it has come as Progress.
func (r *FileReplay) Send(spec SendSpec) error {
	spec.To = strings.TrimSpace(spec.To)
	switch {
	case r.busy != "":
		return errors.New("a send is already under way")
	case len(r.msgs) == 0:
		return errors.New("the file holds no message to send")
	case spec.To == "":
		return errors.New("choose the request that sends the messages")
	}
	msgs := r.msgs
	if spec.First > 0 && spec.First < len(msgs) {
		msgs = msgs[:spec.First]
	}
	if spec.ToName == "" {
		spec.ToName = spec.To
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.busy, r.problem, r.report = "sending", "", nil
	if spec.Dry {
		r.busy = "checking"
	}
	r.progress.start(len(msgs))
	collection, env := r.col.Manifest.ID, r.env()
	r.changed()
	type outcome struct {
		got flowi.Replay
		err error
	}
	Run(r.w, func() outcome {
		got, err := r.b.PublishMessages(ctx, flowi.PublishOptions{
			Collection: collection, To: spec.To, Env: env, Messages: msgs, Dry: spec.Dry,
			OnProgress: func(done, total int) { r.w.Post(func() { r.advance(done, total) }) },
		})
		return outcome{got, err}
	}, func(o outcome) {
		cancel()
		if r.closed {
			return
		}
		r.cancel, r.busy = nil, ""
		r.report = sendReport(spec, msgs, o.got, o.err)
		r.changed()
	})
	return nil
}

func (r *FileReplay) advance(done, total int) {
	if !r.closed && r.cancel != nil && r.progress.advance(done, total, r.now()) {
		r.changed()
	}
}

// CancelSend stops a send that is under way after the message it is on.
func (r *FileReplay) CancelSend() {
	if r.cancel != nil {
		r.cancel()
	}
}

// DismissReport closes the report of a send.
func (r *FileReplay) DismissReport() {
	if r.report != nil {
		r.report = nil
		r.changed()
	}
}

// Close stops a send that is under way and ignores what the worker still has to say.
func (r *FileReplay) Close() {
	r.closed = true
	r.CancelSend()
}
