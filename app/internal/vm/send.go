// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Hook modes, as `flowi send --no-hooks / --skip`.
const (
	HooksAll      = "all"
	HooksNone     = "none"
	HooksSkipPre  = "skip-pre"
	HooksSkipPost = "skip-post"
)

// SendOptions are the send controls of the request screen (design §12
// parity with flowi send). The environment comes from the workspace's
// selection and the version from the request screen.
type SendOptions struct {
	PreferVersion string
	With          []model.KeyValue
	Hooks         string // HooksAll (default), HooksNone, HooksSkipPre, HooksSkipPost
	Seed          string // empty: random
	Save          string // empty: the responses.save setting; none | last | per-status
	// Then, when set, runs on the UI goroutine after a send that started is over; passed says whether it passed.
	Then func(passed bool)
}

// Exchange is one finished send.
type Exchange struct {
	ID      int
	At      time.Time
	Title   string // "auth/login v1 · 200 · passed"
	Target  flowi.RequestTarget
	Version string
	Result  engine.SendResult
	// Checks are the request's checks (its assert lines) as they were when it was sent: the ones the result
	// judged. One added or edited since has not been tried. Nil for an exchange that was not sent by this
	// window (a saved response, a restored history): which checks it judged is not known.
	Checks []string
	// Extracts are the names of the request's extractions as they were when it was sent: the ones the result
	// tried to take from the response. Nil when not known, as for Checks.
	Extracts []string
	// Kept says where a response that was not sent just now came from ("saved earlier", "saved paid"); "" otherwise.
	Kept string
	// Key names the exchange's file in the stored history (see SessionStore.AppendExchange); "" when it is not stored.
	Key string
}

// Send sends requests and keeps the latest exchange.
type Send struct {
	b         SendBackend
	w         *Worker
	ws        *Workspace
	log       *RunLog
	history   *History
	flights   map[flowi.RequestTarget]*flight // the sends in progress: one per request, any number of requests at once
	last      *Exchange
	shown     map[flowi.RequestTarget]*Exchange // the response each request shows: its latest send, or the one saved on disk
	trace     *Trace                            // the events of the latest send started
	traceFor  flowi.RequestTarget               // the request trace belongs to
	loadedFor flowi.RequestTarget               // whose saved response has just been read; set only while that is announced
	err       string                            // the latest send problem, of any request
	errFor    flowi.RequestTarget               // the request err belongs to
	errs      map[flowi.RequestTarget]string    // the problem each request shows
	refused   map[flowi.RequestTarget]bool      // the problem is of a send that produced no exchange: the response shown is an older one
	onChange  []func()
	onResult  []func(flowi.RequestTarget, diag.List)
	onPrompt  []func(engine.AuthPrompted)
}

// flight is one send in progress: how to stop it, and what its events said so far.
type flight struct {
	cancel context.CancelFunc
	trace  *Trace
}

// NewSend returns the send view-model. Sends use ws's selected
// environment, log their events to log and add results to history.
func NewSend(b SendBackend, w *Worker, ws *Workspace, log *RunLog, history *History) *Send {
	return &Send{b: b, w: w, ws: ws, log: log, history: history, shown: map[flowi.RequestTarget]*Exchange{}, flights: map[flowi.RequestTarget]*flight{}, errs: map[flowi.RequestTarget]string{}, refused: map[flowi.RequestTarget]bool{}}
}

// OnChange registers f to run after a send starts or ends.
func (s *Send) OnChange(f func()) { s.onChange = append(s.onChange, f) }

// OnResult registers f to run with the diagnostics of every finished send
// (empty when it passed): the Problems panel lists them.
func (s *Send) OnResult(f func(flowi.RequestTarget, diag.List)) { s.onResult = append(s.onResult, f) }

// OnPrompt registers f to run when a request waits for the person to sign in
// (an OAuth 2.0 grant that needs a browser, or a device code). It runs on the
// UI goroutine, from a send or a flow run.
func (s *Send) OnPrompt(f func(engine.AuthPrompted)) { s.onPrompt = append(s.onPrompt, f) }

// Prompted tells the listeners a request waits for the person.
func (s *Send) Prompted(p engine.AuthPrompted) {
	for _, f := range s.onPrompt {
		f(p)
	}
}

func (s *Send) changed() {
	for _, f := range s.onChange {
		f()
	}
}

// Running reports a send in progress (of any request).
func (s *Send) Running() bool { return len(s.flights) > 0 }

// RunningFor reports a send in progress of request t: the other tabs
// show their own state, not this one's.
func (s *Send) RunningFor(t flowi.RequestTarget) bool { return s.flights[t] != nil }

// Involved lists the requests whose view depends on the send state now: the ones sending, the one the trace and the
// one the problem belong to, and one whose saved response has just been read. A request not listed looks the same
// whatever the send does.
func (s *Send) Involved() []flowi.RequestTarget {
	var out []flowi.RequestTarget
	add := func(t flowi.RequestTarget) {
		if t != (flowi.RequestTarget{}) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	for t := range s.flights {
		add(t)
	}
	add(s.traceFor)
	add(s.errFor)
	add(s.loadedFor)
	return out
}

// Err is the latest send problem, of any request, or "".
func (s *Send) Err() string { return s.err }

// ErrFor is the send problem request t shows, or "".
func (s *Send) ErrFor(t flowi.RequestTarget) string { return s.errs[t] }

// RefusedFor reports that the problem request t shows is of a send that produced no response of its own (it was
// refused before going out, or the backend failed): the response on screen is then an older one. A problem that came
// with its exchange (a transport failure, a hook that failed) is about the response on screen.
func (s *Send) RefusedFor(t flowi.RequestTarget) bool { return s.errs[t] != "" && s.refused[t] }

// setErr makes msg the problem request t shows.
func (s *Send) setErr(t flowi.RequestTarget, msg string) {
	s.err, s.errFor = msg, t
	delete(s.refused, t)
	if msg == "" {
		delete(s.errs, t)
		return
	}
	s.errs[t] = msg
}

// Last is the latest finished exchange.
func (s *Send) Last() (Exchange, bool) {
	if s.last == nil {
		return Exchange{}, false
	}
	return *s.last, true
}

// LastFor is the response request t shows: its latest send in this session,
// or, until it is sent, the one saved on disk (see LoadSaved).
func (s *Send) LastFor(t flowi.RequestTarget) (Exchange, bool) {
	if ex, ok := s.shown[t]; ok {
		return *ex, true
	}
	return Exchange{}, false
}

// LoadSaved shows the response the last send of req's selected version saved,
// so a restarted app does not claim nothing was sent. A response sent this
// session is not replaced. It is not added to the history or the run log.
func (s *Send) LoadSaved(req *Request) {
	Run(s.w, s.ReadSaved(req), func(show func()) { show() })
}

// ReadSaved is LoadSaved in its parts, for a caller that must have the response before it goes on: call it on the UI
// goroutine, call what it returns off it, and call what that returns on the UI goroutine.
func (s *Send) ReadSaved(req *Request) (read func() (show func())) {
	t, version := req.Target(), engine.ResponseKey(req.SelectedLabel(), req.OverlayName()) // read here: read must not touch req
	return func() func() {
		rec, ok := s.b.LastResponse(t, version)
		return func() { s.showSaved(t, rec, ok) }
	}
}

func (s *Send) showSaved(t flowi.RequestTarget, rec engine.Record, ok bool) {
	if _, sent := s.shown[t]; sent || !ok {
		return
	}
	ex := Exchange{At: rec.At, Target: t, Version: rec.Version, Title: fmt.Sprintf("%s %s · %d · saved", rec.RequestPath, versionTitle(rec.Version, rec.Overlay), rec.Status),
		Result: engine.SendResult{Status: engine.StatusPassed, Record: &rec}, Kept: "saved earlier"}
	s.shown[t] = &ex
	// The request is already on screen. Before: nothing named it here, so its tab was not told and went on saying
	// "Not sent".
	s.loadedFor = t
	s.changed()
	s.loadedFor = flowi.RequestTarget{}
}

// Send stores req's edit (or saves it, when the changes do not fit the
// edit slot), then sends its selected version.
func (s *Send) Send(req *Request, o SendOptions) {
	// A second send of the same request (Enter in the address bar while it ran) does nothing: it replaced the way to
	// cancel the first, which could then no longer be stopped, and a POST could go out twice. Sends of different requests
	// run side by side: before, a request that waited for messages kept every other tab from sending, so the request
	// that makes the event it waits for could not be sent, and nothing could be tried while a slow one ran.
	if s.RunningFor(req.Target()) {
		return
	}
	opts, err := s.options(req, o)
	if err != nil {
		s.setErr(req.Target(), err.Error())
		s.refused[req.Target()] = true
		s.changed()
		return
	}
	s.setErr(req.Target(), "")
	trace := newTraceFor(req)
	overlay := req.OverlayName()
	checks := slices.Clone(req.Current().Assert) // what this send will judge, whatever is typed while it runs
	extracts := ExtractNames(req.Current().Extract)
	req.PrepareSend(func(useEdit bool) {
		opts.UseEdit = useEdit
		// A stored edit already shows the overlay (the working copy is the effective request), so it is
		// only named, for the response's folder; otherwise the saved version is sent with the overlay applied.
		if useEdit {
			opts.OverlayLabel = overlay
		} else {
			opts.Overlay = overlay
		}
		s.start(req.Target(), opts, trace, checks, extracts, o.Then)
	})
}

func (s *Send) options(req *Request, o SendOptions) (flowi.SendOptions, error) {
	opts := flowi.SendOptions{Env: s.ws.SelectedEnv(), Version: req.SelectedLabel(), PreferVersion: o.PreferVersion,
		Save: o.Save, Hooks: HookControlOf(o.Hooks), With: map[string]string{}}
	for _, kv := range o.With {
		if kv.Key != "" {
			opts.With[kv.Key] = kv.Value
		}
	}
	if o.Seed != "" {
		seed, err := strconv.ParseUint(o.Seed, 10, 64)
		if err != nil {
			return flowi.SendOptions{}, fmt.Errorf("seed %q is not a whole number", o.Seed)
		}
		opts.Seed = seed
	}
	return opts, nil
}

// HookControlOf turns a hooks mode (HooksAll, HooksNone, …) into a node's
// hook control.
func HookControlOf(mode string) model.HookControl {
	switch mode {
	case HooksNone:
		return model.HookControl{Mode: "none"}
	case HooksSkipPre:
		return model.HookControl{Mode: "all", Skip: []string{"pre"}}
	case HooksSkipPost:
		return model.HookControl{Mode: "all", Skip: []string{"post"}}
	}
	return model.HookControl{Mode: "all"}
}

// start runs the send on the worker: events go to the run log as they
// arrive, the result to history.
func (s *Send) start(t flowi.RequestTarget, opts flowi.SendOptions, trace *Trace, checks, extracts []string, then func(passed bool)) {
	ctx, cancel := context.WithCancel(context.Background())
	s.flights[t] = &flight{cancel: cancel, trace: trace}
	s.trace, s.traceFor = trace, t
	s.changed()
	s.log.Begin(fmt.Sprintf("send %s", opts.Version))
	Run(s.w, func() sendOutcome { return s.run(ctx, t, opts, trace) }, func(o sendOutcome) {
		cancel()
		s.finish(t, opts, checks, extracts, trace, o)
		if then != nil {
			then(o.err == nil && o.result.Status == engine.StatusPassed)
		}
	})
}

type sendOutcome struct {
	result engine.SendResult
	err    error
}

// run blocks until the send ends; it runs off the UI goroutine.
func (s *Send) run(ctx context.Context, t flowi.RequestTarget, opts flowi.SendOptions, trace *Trace) sendOutcome {
	sending, err := s.b.Send(ctx, t, opts)
	if err != nil {
		return sendOutcome{err: err}
	}
	for e := range sending.Events() {
		if line := EventLine(e); line != "" {
			s.w.Post(func() { s.log.Add(line) })
		}
		if p, ok := e.(engine.AuthPrompted); ok {
			s.w.Post(func() { s.Prompted(p) })
		}
		s.w.Post(func() { trace.Apply(e); s.changed() })
	}
	return sendOutcome{result: sending.Wait()}
}

// TraceFor is what the events of the latest send of t said about each step of
// its pipeline, or nil if t was not the latest request sent.
func (s *Send) TraceFor(t flowi.RequestTarget) *Trace {
	if f := s.flights[t]; f != nil {
		return f.trace
	}
	if s.trace == nil || s.traceFor != t {
		return nil
	}
	return s.trace
}

func (s *Send) finish(t flowi.RequestTarget, opts flowi.SendOptions, checks, extracts []string, trace *Trace, o sendOutcome) {
	delete(s.flights, t)
	trace.Finish()
	if o.err != nil {
		msg := ErrorText(o.err)
		s.setErr(t, msg)
		s.refused[t] = true
		s.log.Add("✗ " + msg)
		s.changed()
		return
	}
	// The history says which environment each send was in; a record only carried it once its response was saved.
	if rec := o.result.Record; rec != nil && rec.Env == "" {
		rec.Env = opts.Env
	}
	ex := s.history.Add(t, opts.Version, o.result, checks, extracts...)
	s.last = &ex
	s.shown[t] = &ex
	if len(o.result.Diags) > 0 {
		s.setErr(t, diagsText(o.result.Diags))
	}
	for _, f := range s.onResult {
		f(t, o.result.Diags)
	}
	s.changed()
}

// AddRecord adds the record of a connection kept open, which ended, to the history and shows it as request t's
// response, as a send's result would be.
func (s *Send) AddRecord(t flowi.RequestTarget, version string, rec *engine.Record) {
	ex := s.history.Add(t, version, engine.SendResult{Status: engine.StatusPassed, Record: rec}, nil)
	s.last = &ex
	s.shown[t] = &ex
	s.changed()
}

// Cancel stops every running send.
func (s *Send) Cancel() {
	for _, f := range s.flights {
		f.cancel()
	}
}

// CancelFor stops the running send of request t, and no other.
func (s *Send) CancelFor(t flowi.RequestTarget) {
	if f := s.flights[t]; f != nil {
		f.cancel()
	}
}

// Pin saves rec (a response shown in the viewer) as a pinned example
// named name (empty: the status code); done gets the file written.
func (s *Send) Pin(rec engine.Record, name string, done func(file string, err error)) {
	type pinned struct {
		file string
		err  error
	}
	Run(s.w, func() pinned {
		f, err := s.b.PinExample(rec, name)
		return pinned{f, err}
	}, func(p pinned) { done(p.file, p.err) })
}

// EventLine renders an engine event for the run log, like the CLI's plain
// output; "" means the event gets no line. Events are already masked by
// the engine.
func EventLine(e engine.Event) string {
	switch ev := e.(type) {
	case engine.RequestSent:
		return fmt.Sprintf("%s→ %s %s", indent(ev.Depth), ev.Method, ev.URL)
	case engine.ResponseReceived:
		if ev.Error != "" {
			return fmt.Sprintf("%s← ✗ %s (%s)", indent(ev.Depth), ev.Error, ev.Duration.Round(time.Millisecond))
		}
		if ev.Outcome != "" {
			return fmt.Sprintf("%s← %s (%s)", indent(ev.Depth), ev.Outcome, ev.Duration.Round(time.Millisecond))
		}
		return fmt.Sprintf("%s← %d (%s)", indent(ev.Depth), ev.Status, ev.Duration.Round(time.Millisecond))
	case engine.RequestPhase:
		return "" // the send line shows it; the log would fill with a line per stage
	case engine.MessageReceived:
		return fmt.Sprintf("%s← message %d", indent(ev.Depth), ev.Seq)
	case engine.HookStarted:
		return fmt.Sprintf("%s%s hook %s · %s …", indent(ev.Depth), ev.Phase, ev.Level, ev.Step)
	case engine.HookFinished:
		return fmt.Sprintf("%s%s hook %s · %s %s", indent(ev.Depth), ev.Phase, ev.Level, ev.Step, ev.Status)
	case engine.NodeStarted:
		return "" // the finish line says enough
	case engine.NodeFinished:
		return fmt.Sprintf("%s· %s (%s) %s", indent(ev.Depth), ev.Node, ev.Type, ev.Status)
	case engine.Log:
		return "log: " + ev.Message
	case engine.Warning:
		return "⚠ " + ErrorText(diag.List{ev.Diag}.Err())
	case engine.AuthPrompted:
		return "waiting for you: " + promptLine(ev)
	case engine.RunCancelled:
		return "cancelled"
	case engine.RunFinished:
		return fmt.Sprintf("%s (%s)", ev.Status, ev.Duration.Round(time.Millisecond))
	}
	return e.EventName()
}

func indent(depth int) string {
	out := ""
	for range depth {
		out += "  "
	}
	return out
}

// RunLog is the run log panel: lines of every send this session.
type RunLog struct {
	lines    []string
	at       []time.Time // when each line was added; zero for a line restored from an earlier session
	refs     []LogRef    // the flow step each line is about, if any; the same length as lines
	total    int         // how many lines were ever added: the newest line is number total-1, so a line keeps its number when older ones drop
	epoch    int         // counts the times the lines were replaced (cleared, restored), so a reader knows what it holds is stale
	onChange []func()
}

// LogRef says which step of which flow a log line is about, so the panel can take the person there.
type LogRef struct {
	Flow string // the flow's tree node
	Step string // the step's id in that flow
}

// maxLogLines bounds the run log; older lines are dropped.
const maxLogLines = 5000

// NewRunLog returns an empty run log.
func NewRunLog() *RunLog { return &RunLog{} }

// OnChange registers f to run after lines are added.
func (l *RunLog) OnChange(f func()) { l.onChange = append(l.onChange, f) }

// Begin starts a new section.
func (l *RunLog) Begin(title string) { l.Add("── " + time.Now().Format("15:04:05") + " " + title) }

// Add appends a line.
func (l *RunLog) Add(line string) { l.AddFor(line, LogRef{}) }

// AddFor appends a line about a step of a flow.
func (l *RunLog) AddFor(line string, ref LogRef) {
	l.lines = append(l.lines, line)
	l.at = append(l.at, time.Now())
	l.refs = append(l.refs, ref)
	l.total++
	if over := len(l.lines) - maxLogLines; over > 0 {
		l.lines, l.at, l.refs = l.lines[over:], l.at[over:], l.refs[over:]
	}
	for _, f := range l.onChange {
		f()
	}
}

// Clear empties the log.
func (l *RunLog) Clear() {
	l.lines, l.at, l.refs = nil, nil, nil
	l.epoch++
	for _, f := range l.onChange {
		f()
	}
}

// Lines are the log's lines, oldest first.
func (l *RunLog) Lines() []string { return l.lines }

// Seq is the number of lines ever added: the next line gets this number. A reader that holds the lines up to Seq asks
// SectionsSince for what came after.
func (l *RunLog) Seq() int { return l.total }

// Epoch changes when the lines were replaced rather than added to (Clear, Restore): what a reader holds is then stale
// and it must read the whole log again.
func (l *RunLog) Epoch() int { return l.epoch }

// SectionsSince groups the lines numbered from onwards, as Sections does. A group with no Title carries on the
// section the reader already holds. ok is false when older lines than the log still has are asked for.
func (l *RunLog) SectionsSince(from int) (out []LogSection, ok bool) {
	first := l.total - len(l.lines)
	if from < first || from > l.total {
		return nil, false
	}
	return l.sectionsFrom(from - first), true
}

// LogSection is the lines of one send, under its "── time title" line.
type LogSection struct {
	Title   string // "" for lines before the first send
	Lines   []string
	Entries []LogEntry // the same lines, split into columns
}

// LogEntry is a log line as the run log panel's columns show it.
type LogEntry struct {
	At      time.Time // zero when the line came from an earlier session
	Level   string    // INFO, WARN or ERROR
	Step    string    // Request, Response, the step a flow's message came from, or "-"
	Message string
	Tone    Tone
	Ref     LogRef // the step the line is about; empty for most lines
}

// entryOf splits a line into its columns.
func entryOf(line string, at time.Time) LogEntry {
	e := LogEntry{At: at, Message: line, Tone: LineTone(line), Level: "INFO", Step: "-"}
	switch text := strings.TrimSpace(line); {
	case e.Tone == ToneServerError:
		e.Level = "ERROR"
	case e.Tone == ToneClientError && strings.HasPrefix(text, "⚠"):
		e.Level = "WARN"
	}
	switch text := strings.TrimSpace(line); {
	case strings.HasPrefix(text, "→"):
		e.Step = "Request"
	case strings.HasPrefix(text, "←"):
		e.Step = "Response"
	}
	return e
}

const sectionMark = "── "

// Sections groups the lines by send, oldest first.
func (l *RunLog) Sections() []LogSection { return l.sectionsFrom(0) }

// sectionsFrom groups the lines from index start on.
func (l *RunLog) sectionsFrom(start int) []LogSection {
	var out []LogSection
	for i := start; i < len(l.lines); i++ {
		line := l.lines[i]
		if strings.HasPrefix(line, sectionMark) {
			out = append(out, LogSection{Title: line})
			continue
		}
		if len(out) == 0 {
			out = append(out, LogSection{})
		}
		last := &out[len(out)-1]
		last.Lines = append(last.Lines, line)
		e := entryOf(line, l.at[i])
		if ref := l.refs[i]; ref.Step != "" {
			e.Ref, e.Step = ref, ref.Step
		}
		last.Entries = append(last.Entries, e)
	}
	return out
}

// LineTone is the colour class of a log line: requests pending, responses
// by status, failures red, cancellations gray.
func LineTone(line string) Tone {
	text := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(text, "→"):
		return TonePending
	case strings.HasPrefix(text, "← ✗"), strings.HasPrefix(text, "✗"):
		return ToneServerError
	case strings.HasPrefix(text, "←"):
		var status int
		if _, err := fmt.Sscanf(strings.TrimPrefix(text, "←"), "%d", &status); err == nil {
			return ToneOfStatus(status)
		}
	case strings.HasPrefix(text, "⚠"):
		return ToneClientError
	case text == "cancelled":
		return ToneCancelled
	case strings.HasPrefix(text, "passed"):
		return ToneSuccess
	case strings.HasPrefix(text, "failed"), strings.HasPrefix(text, "error"):
		return ToneServerError
	}
	return ToneNone
}

// The history holds whole responses in memory, so it is bounded.
// Before: every response of the session was kept, and the app's memory grew with each send.
const (
	maxHistoryBytes = 50 << 20 // what the responses may take, about
	maxHistoryItems = 500      // and how many, however small
	keptPerRequest  = 2        // not dropped for the budget: the response on screen and the one its changes are marked against
	keptCeiling     = 2        // ...but they count: past this many times the budget they go too, oldest first
)

// History is this session's recent exchanges, newest first.
type History struct {
	items    []Exchange
	nextID   int
	selected int
	onChange []func()
	onAdd    []func()
	onStore  []func(Exchange) // an exchange was added: it is to be stored
	onDrop   []func([]string) // exchanges were forgotten on purpose (not trimmed): the keys of their stored files
	onClear  func()           // the whole history was forgotten
}

// NewHistory returns an empty history.
func NewHistory() *History { return &History{} }

// OnChange registers f to run after an exchange is added or opened.
func (h *History) OnChange(f func()) { h.onChange = append(h.onChange, f) }

// OnAdd registers f to run after an exchange is added (not when one is
// only opened).
func (h *History) OnAdd(f func()) { h.onAdd = append(h.onAdd, f) }

// OnStore registers f to run with each exchange that is added, for the code that keeps it between sessions.
func (h *History) OnStore(f func(Exchange)) { h.onStore = append(h.onStore, f) }

// OnForget registers f to run with the stored keys of exchanges the person removed, and cleared to run when the whole
// history was cleared: the stored copies go too, not at the next send.
func (h *History) OnForget(f func(keys []string), cleared func()) {
	h.onDrop = append(h.onDrop, f)
	if cleared != nil {
		prev := h.onClear
		h.onClear = func() {
			if prev != nil {
				prev()
			}
			cleared()
		}
	}
}

func (h *History) changed() {
	for _, f := range h.onChange {
		f()
	}
}

// Add records an exchange and selects it.
func (h *History) Add(t flowi.RequestTarget, version string, r engine.SendResult, checks []string, extracts ...string) Exchange {
	h.nextID++
	title := fmt.Sprintf("v%s · %s", version, r.Status)
	if r.Record != nil {
		title = fmt.Sprintf("%s %s · %d · %s", historyName(r.Record), versionTitle(version, r.Record.Overlay), r.Record.Status, r.Status)
	}
	ex := Exchange{ID: h.nextID, At: time.Now(), Title: title, Target: t, Version: version, Result: r, Checks: checks, Extracts: extracts}
	ex.Key = exchangeKey(ex.At, ex.ID)
	h.items = append([]Exchange{ex}, h.items...)
	h.selected = ex.ID
	h.trim()
	h.changed()
	for _, f := range h.onAdd {
		f()
	}
	for _, f := range h.onStore {
		f(ex)
	}
	return ex
}

// trim drops the oldest exchanges once the newer ones fill the history, keeping the newest few of every request.
//
// Those newest few count in the budget too, up to keptCeiling times it (a few huge responses are kept whole). Before:
// they were never dropped, so a history of many requests, two exchanges each, grew past any limit. Now, past the
// ceiling, the one each request keeps
// for its changes to be marked against goes first, oldest first, and then the oldest exchanges that remain; the
// newest exchange of all stays.
func (h *History) trim() {
	size, count := 0, 0
	of := map[flowi.RequestTarget]int{}
	h.items = slices.DeleteFunc(h.items, func(ex Exchange) bool { // called once each, newest first
		size += exchangeBytes(ex)
		count++
		of[ex.Target]++
		return of[ex.Target] > keptPerRequest && (size > maxHistoryBytes || count > maxHistoryItems)
	})
	if size <= keptCeiling*maxHistoryBytes && count <= keptCeiling*maxHistoryItems {
		return
	}
	h.trimKept(size, count)
}

// trimKept drops exchanges that trim protects, until the history is inside its budget again.
func (h *History) trimKept(size, count int) {
	rank := map[flowi.RequestTarget]int{}
	var second, first []int // positions of the older and the newest kept exchange of each request; newest first
	for i, ex := range h.items {
		rank[ex.Target]++
		switch {
		case i == 0: // the exchange just added is on screen
		case rank[ex.Target] == 1:
			first = append(first, i)
		default:
			second = append(second, i)
		}
	}
	gone := map[int]bool{}
	for _, order := range [][]int{second, first} {
		for k := len(order) - 1; k >= 0 && (size > keptCeiling*maxHistoryBytes || count > keptCeiling*maxHistoryItems); k-- { // oldest first
			i := order[k]
			size -= exchangeBytes(h.items[i])
			count--
			gone[i] = true
		}
	}
	i := -1
	h.items = slices.DeleteFunc(h.items, func(Exchange) bool { i++; return gone[i] })
}

// exchangeBytes estimates the memory an exchange holds.
func exchangeBytes(ex Exchange) int {
	n := 4 << 10 // the record's headers, timings and the rest
	r := ex.Result.Record
	if r == nil {
		return n
	}
	n += heldBytes(r.Body)
	if r.Request.Body != nil {
		n += heldBytes(*r.Request.Body)
	}
	for _, m := range r.Messages {
		n += 256 + heldBytes(m.Body)
	}
	return n
}

// heldBytes is a body's content, and for JSON its parsed form too, which takes about three times the text again.
func heldBytes(b engine.Body) int {
	n := len(b.Text) + len(b.Base64)
	if b.Parsed() != nil {
		n += 3 * len(b.Text)
	}
	return n
}

// Clear forgets every exchange of the session.
func (h *History) Clear() {
	h.items, h.selected = nil, 0
	if h.onClear != nil {
		h.onClear()
	}
	h.changed()
}

// Remove forgets one exchange; one that is not there changes nothing.
func (h *History) Remove(id int) {
	var keys []string
	before := len(h.items)
	h.items = slices.DeleteFunc(h.items, func(ex Exchange) bool {
		if ex.ID != id {
			return false
		}
		if ex.Key != "" {
			keys = append(keys, ex.Key)
		}
		return true
	})
	if len(h.items) == before {
		return
	}
	if len(keys) > 0 {
		for _, f := range h.onDrop {
			f(keys)
		}
	}
	if h.selected == id {
		h.selected = 0
	}
	h.changed()
}

// Items are the exchanges, newest first.
func (h *History) Items() []Exchange { return h.items }

// Open selects an exchange to show.
func (h *History) Open(id int) {
	h.selected = id
	h.changed()
}

// Selected is the exchange to show.
func (h *History) Selected() Exchange {
	for _, ex := range h.items {
		if ex.ID == h.selected {
			return ex
		}
	}
	return Exchange{}
}

// historyName names a request in the history: its path, or for an untitled
// draft (whose name says nothing) what was sent.
func historyName(rec *engine.Record) string {
	if !strings.HasPrefix(rec.RequestPath, "untitled") || rec.Request.URL == "" {
		return rec.RequestPath
	}
	url := strings.TrimPrefix(strings.TrimPrefix(rec.Request.URL, "https://"), "http://")
	return strings.TrimSpace(rec.Request.Method + " " + url)
}

// versionTitle is "v2", or "v2 + vip" for a send with the flowi overlay vip.
func versionTitle(version, overlay string) string {
	if overlay == "" {
		return "v" + version
	}
	return "v" + version + " + " + overlay
}

// promptLine says what a waiting request asks of the person.
func promptLine(p engine.AuthPrompted) string {
	if p.Kind == "device" {
		return "open " + p.URL + " and enter the code " + p.Code
	}
	return "open " + p.URL + " to sign in"
}

// SendBackend is what Send uses of the workspace.
type SendBackend interface {
	ProtocolsBackend
	RequestsBackend
	ResponsesBackend
}
