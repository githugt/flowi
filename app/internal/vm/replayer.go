// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/serve/replay"
)

// MaxReplayerEntries is how many calls the traffic view keeps.
const MaxReplayerEntries = 1000

// ReplayerState is where the replayer is in its life.
type ReplayerState int

// States.
const (
	ReplayerStopped ReplayerState = iota
	ReplayerStarting
	ReplayerRunning
	ReplayerStopping
)

// ReplayerForm is what the user chooses before starting.
type ReplayerForm struct {
	Addr     string // host:port; blank uses the serve.replay_addr setting
	Latency  string // a duration such as 250ms; blank uses the serve.latency setting
	Sequence bool
	CORS     bool
	// Strict answers a call that breaks the API description (unknown path or method, bad parameters, an invalid
	// body) with a 400 problem document. It cannot be combined with forwarding.
	Strict bool
	// Forward is what happens to a call no saved response can answer: "" answers it as not found, "pass" sends it to
	// a real API and relays the answer, "save" also saves the answer so the next such call is replayed.
	Forward string
	// ForwardTo is one API (base URL) that takes every forwarded call; blank sends a call to the API of the saved
	// request it matches.
	ForwardTo string
	// ForwardOnly is, without ForwardTo, the APIs (base URLs, comma separated) a call may be forwarded to; blank
	// allows the API of any saved request.
	ForwardOnly string
	// Env is the environment the saved requests' base URLs are worked out in (the selected one).
	Env string
	// RecordTo is the collection (name or id) that a forwarded call matching no saved request is saved in as a
	// new request (with Forward "save" and ForwardTo); blank is the Scratch draft.
	RecordTo string
	// RecordFolder is the folder of that collection new requests go in; blank is "recorded".
	RecordFolder string
	// RecordHAR is a file every call the replayer handles is also written to, in order, in any mode.
	RecordHAR string
	// Faults make a share of the replayed calls fail on purpose. Percent fields are 0 to 100; blank is none.
	FaultErrorPercent string
	FaultStatus       string // the status of an injected error; blank is 503
	FaultDropPercent  string
	FaultJitter       string // up to this much extra delay, as a duration such as 300ms
	FaultCutPercent   string // the share of calls whose body stops half way
	FaultBodyRate     string // bytes of body a second; blank sends it at once
}

// Replayer starts and stops the replayer of flowi serve inside the app and
// collects its traffic. Only the replayer runs here: triggers and
// schedules belong to `flowi serve`.
//
// State changes happen on the UI goroutine. Goroutine ownership: Start
// launches two goroutines, one forwarding the server's traffic to the UI
// and one waiting for the server to finish; both end when the server has
// stopped. Close waits for them.
type Replayer struct {
	b  ServingBackend
	w  *Worker
	wg tracker

	state    ReplayerState
	form     ReplayerForm
	addr     string
	err      string
	notes    []string
	entries  []replay.Entry
	seqBase  int // the last number given before this run: each run's log counts from 1, so its numbers are shifted
	lastSeq  int
	cancelMu sync.Mutex // Close reads cancel off the UI goroutine
	cancel   context.CancelFunc
	closed   atomic.Bool
	onChange []func()
}

// setCancel stores the func that stops the server, or nil; cancelFunc reads it from any goroutine.
func (r *Replayer) setCancel(c context.CancelFunc) {
	r.cancelMu.Lock()
	r.cancel = c
	r.cancelMu.Unlock()
}

func (r *Replayer) cancelFunc() context.CancelFunc {
	r.cancelMu.Lock()
	defer r.cancelMu.Unlock()
	return r.cancel
}

// NewReplayer returns a stopped replayer.
func NewReplayer(b ServingBackend, w *Worker) *Replayer { return &Replayer{b: b, w: w} }

// OnChange registers f to run (on the UI goroutine) after anything changes.
func (r *Replayer) OnChange(f func()) { r.onChange = append(r.onChange, f) }

func (r *Replayer) changed() {
	for _, f := range r.onChange {
		f()
	}
}

// State is the replayer's state.
func (r *Replayer) State() ReplayerState { return r.state }

// Addr is where the running replayer listens.
func (r *Replayer) Addr() string { return r.addr }

// Err is the last problem, or "".
func (r *Replayer) Err() string { return r.err }

// Notes say what is unusual about the running replayer.
func (r *Replayer) Notes() []string { return r.notes }

// Form is the form's current values.
func (r *Replayer) Form() ReplayerForm { return r.form }

// Entries are the calls so far, oldest first.
func (r *Replayer) Entries() []replay.Entry { return r.entries }

// Entry is the call with that number, if the list still holds it.
func (r *Replayer) Entry(seq int) (replay.Entry, bool) {
	i := slices.IndexFunc(r.entries, func(e replay.Entry) bool { return e.Seq == seq })
	if i < 0 {
		return replay.Entry{}, false
	}
	return r.entries[i], true
}

// Clear forgets the calls shown.
func (r *Replayer) Clear() {
	r.entries = nil
	r.changed()
}

// LoadDefaults fills the form from settings (the address to listen on).
func (r *Replayer) LoadDefaults() {
	Run(r.w, r.b.ServeDefaults, func(o flowi.ServeOptions) {
		if r.state != ReplayerStopped {
			return
		}
		r.form.Addr = o.ReplayAddr
		if o.Latency > 0 {
			r.form.Latency = o.Latency.String()
		}
		r.changed()
	})
}

// Start starts the replayer with the form's values. Starting twice, or
// while stopping, does nothing.
func (r *Replayer) Start(form ReplayerForm) {
	if r.state != ReplayerStopped || r.closed.Load() {
		return
	}
	r.form, r.err = form, ""
	latency, err := parseLatency(form.Latency)
	if err != nil {
		r.err = sentence(err.Error())
		r.changed()
		return
	}
	if err := checkForward(form); err != nil {
		r.err = sentence(err.Error())
		r.changed()
		return
	}
	faults, err := parseFaults(form)
	if err != nil {
		r.err = sentence(err.Error())
		r.changed()
		return
	}
	r.state = ReplayerStarting
	r.changed()
	ctx, cancel := context.WithCancel(context.Background())
	// Before: the cancel func was stored only once the server ran, so Close while it was starting could not stop it.
	r.setCancel(cancel)
	type started struct {
		srv Serving
		err error
	}
	r.wg.Add(1) // Close waits for the start to finish
	RunFail(r.w, func() started {
		defer r.wg.Done()
		o := r.b.ServeDefaults()
		if a := strings.TrimSpace(form.Addr); a != "" {
			o.ReplayAddr = a
		}
		if latency > 0 || strings.TrimSpace(form.Latency) != "" {
			o.Latency = latency
		}
		o.RecordFolder = strings.TrimSpace(form.RecordFolder)
		o.Sequence, o.CORS, o.Strict, o.RecordTo, o.NoTriggers, o.NoSchedules = form.Sequence, form.CORS, form.Strict, form.RecordTo, true, true
		o.RecordHAR, o.Faults = strings.TrimSpace(form.RecordHAR), faults
		o.Forward, o.ForwardTo, o.ForwardOnly, o.ForwardEnv = form.Forward, strings.TrimSpace(form.ForwardTo), splitList(form.ForwardOnly), form.Env
		o.CaptureCalls = true // the screen opens a call to show what it carried
		srv, err := r.b.Serve(ctx, o)
		if err == nil && r.closed.Load() {
			cancel()
			_ = srv.Wait()
			return started{err: errReplayerClosed}
		}
		return started{srv, err}
	}, func(s started) {
		if s.err != nil {
			cancel()
			r.setCancel(nil)
			r.state = ReplayerStopped
			if !errors.Is(s.err, errReplayerClosed) {
				r.err = ErrorText(s.err)
			}
			r.changed()
			return
		}
		r.running(ctx, cancel, s.srv)
	}, func(err error) {
		cancel()
		r.setCancel(nil)
		r.state, r.err = ReplayerStopped, ErrorText(err)
		r.changed()
	})
}

var errReplayerClosed = errors.New("the replayer was closed")

// checkForward refuses what forwarding cannot do, with a plainer message than the library's.
func checkForward(form ReplayerForm) error {
	if form.Strict && form.Forward != "" {
		return errors.New("strict mode refuses the calls the API description does not have, and forwarding sends them on: turn one of them off")
	}
	switch form.Forward {
	case "":
		if strings.TrimSpace(form.ForwardTo) != "" || strings.TrimSpace(form.ForwardOnly) != "" {
			return errors.New("an API to forward to is filled in, but forwarding is off: choose pass through or pass through and save")
		}
		return nil
	case "pass", "save":
	default:
		return fmt.Errorf("forwarding is pass or save, not %q", form.Forward)
	}
	if form.CORS {
		return errors.New("allowing browsers (CORS) together with forwarding would let any web page read the real API through your network")
	}
	check := func(label, raw string) error {
		if u, err := url.Parse(raw); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%s must start with http:// or https://, not %q", label, raw)
		}
		return nil
	}
	if to := strings.TrimSpace(form.ForwardTo); to != "" {
		return check("the API to forward everything to", to)
	}
	for _, only := range splitList(form.ForwardOnly) {
		if err := check("an API to forward to", only); err != nil {
			return err
		}
	}
	return nil
}

// splitList splits a comma separated list, without blanks.
func splitList(text string) []string {
	var out []string
	for _, part := range strings.Split(text, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func parseLatency(text string) (time.Duration, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("latency must be a duration such as 250ms or 2s, not %q", text)
	}
	return d, nil
}

func (r *Replayer) running(ctx context.Context, cancel context.CancelFunc, srv Serving) {
	// Before: a restarted server numbered its calls from 1 again, so old and new calls shared numbers and opening
	// one showed the other's headers and body.
	r.seqBase = r.lastSeq
	r.state, r.addr, r.notes = ReplayerRunning, srv.ReplayAddr(), srv.Notes()
	r.setCancel(cancel)
	r.changed()
	traffic := srv.Traffic().Subscribe(ctx)
	r.wg.Go(func() {
		for e := range traffic {
			r.w.Post(func() { r.add(e) })
		}
	})
	r.wg.Go(func() {
		err := srv.Wait()
		r.w.Post(func() { r.stopped(err) })
	})
	if r.closed.Load() {
		r.Stop() // closed while starting: the server just started is not wanted
	}
}

func (r *Replayer) add(e replay.Entry) {
	e.Seq += r.seqBase
	r.lastSeq = max(r.lastSeq, e.Seq)
	r.entries = append(r.entries, e)
	if over := len(r.entries) - MaxReplayerEntries; over > 0 {
		r.entries = r.entries[over:]
	}
	r.changed()
}

func (r *Replayer) stopped(err error) {
	r.state, r.addr, r.notes = ReplayerStopped, "", nil
	r.setCancel(nil)
	// A forced stop is not a failure of the replayer: its work was cut off
	// at the shutdown timeout, which is what that setting is for.
	if err != nil && !errors.Is(err, flowi.ErrShutdownTimeout) {
		r.err = ErrorText(err)
	}
	r.changed()
}

// Stop asks the running replayer to stop; calls in progress finish first.
func (r *Replayer) Stop() {
	cancel := r.cancelFunc()
	if r.state != ReplayerRunning || cancel == nil {
		return
	}
	r.state = ReplayerStopping
	cancel()
	r.changed()
}

// Close stops the replayer and waits for it; the app calls it on shutdown,
// off the UI goroutine.
func (r *Replayer) Close() {
	r.closed.Store(true)
	if c := r.cancelFunc(); c != nil {
		c()
	}
	r.wg.Wait()
}

// parseFaults reads the fault fields. A blank field is none; a field that is not a number in range is an error that
// names it, so the person sees which box to fix.
func parseFaults(form ReplayerForm) (replay.Faults, error) {
	var f replay.Faults
	var err error
	if f.ErrorRate, err = percent("error rate", form.FaultErrorPercent); err != nil {
		return f, err
	}
	if f.DropRate, err = percent("drop rate", form.FaultDropPercent); err != nil {
		return f, err
	}
	if f.CutRate, err = percent("cut rate", form.FaultCutPercent); err != nil {
		return f, err
	}
	if s := strings.TrimSpace(form.FaultBodyRate); s != "" {
		if f.BodyRate, err = strconv.Atoi(s); err != nil || f.BodyRate < 0 {
			return f, fmt.Errorf("the body speed must be a number of bytes a second such as 2000, not %q", s)
		}
	}
	if s := strings.TrimSpace(form.FaultStatus); s != "" {
		if f.ErrorStatus, err = strconv.Atoi(s); err != nil {
			return f, fmt.Errorf("the error status must be a number such as 503, not %q", s)
		}
	}
	if s := strings.TrimSpace(form.FaultJitter); s != "" {
		if f.Jitter, err = time.ParseDuration(s); err != nil || f.Jitter < 0 {
			return f, fmt.Errorf("the jitter must be a duration such as 300ms, not %q", s)
		}
	}
	return f, f.Validate()
}

// percent reads "20" as 0.2; blank is zero.
func percent(what, text string) (float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || v < 0 || v > 100 {
		return 0, fmt.Errorf("the %s must be a percent from 0 to 100, not %q", what, text)
	}
	return v / 100, nil
}
