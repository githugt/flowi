// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// refreshEvery coalesces run events into at most ~30 canvas updates a
// second (design §10.5).
const refreshEvery = time.Second / 30

// NodeDetail is what a run did at one node of the flow (all its instances
// for nodes inside batches or run_till bodies).
type NodeDetail struct {
	Node      string
	Status    string // the worst instance's status, or running
	Instances int
	Duration  time.Duration
	// Began and Ended bracket every instance of the step on the run's clock: the first start and the last finish. They
	// are zero for a step the run did not reach.
	Began, Ended time.Time
	Outputs      map[string]any // the last finished instance's, masked by the engine
	Diags        []string
	// Conformance is what the response check said about the step's responses, apart from Diags.
	Conformance []ConformanceFinding
	Record      *engine.Record // the last instance's request and response, for a request node
	// Tries is how many times the last instance ran (more than 1 only for a step with retries), and Outcomes the
	// names of the outcomes it ended with: which exit of the step the run took.
	Tries    int
	Outcomes []string
	// Reason says why the step was skipped on purpose (by the person, by the flow, or by its when); "" for a step that
	// ran or never started.
	Reason string
}

// FlowRun runs a flow from the canvas and tracks node statuses.
type FlowRun struct {
	b       FlowRunBackend
	w       *Worker
	doc     *FlowDoc
	running bool
	cancel  context.CancelFunc
	details map[string]*NodeDetail
	starts  map[string]time.Time         // an instance's start by its path, until it finishes
	began   time.Time                    // when the last run started, by the engine's clock; zero before a run
	hooks   map[string]map[string]string // request node → "phase:level:index" → how that hook went
	result  engine.RunResult
	ran     map[string]string // each step as it was when it last ran here (see Changed)
	vars    map[string]any    // the flow's variables when the last run ended (masked)
	// seed is a saved run a part run reads in place of this window's results, while RunPartEditedFrom starts one.
	seed        *flowi.RunDetail
	err         string
	hold        bool              // skipped steps keep what the last run gave them
	breaks      []string          // steps to pause before when debugging; not saved in the file
	conds       map[string]string // a breakpoint's condition by step: it pauses only when that is true
	dbg         *debugSession
	paused      string // the step a debug session waits before
	onStatus    []func(node, status string)
	onSettled   []func() // after a batch of events that changed a status
	statusMoved bool
	onChange    []func()
	onPrompt    []func(engine.AuthPrompted)
	log         *RunLog   // where a run's messages go; nil keeps them out of the log
	logNode     string    // the flow's tree node, so a log line can take the person to its step
	own         ownership // which steps are this flow's own, for the lines that can open one
	warnings    int       // the warnings of the last run
	// reported is what the last run warned about, as the engine said it, for the Problems panel; ignored says which
	// warnings the collection chose not to be told about (read when the run starts), and onWarnings hears the rest.
	reported   diag.List
	ignored    func(diag.Diagnostic) bool
	ignoreFor  func(flowi.FlowTarget) func(diag.Diagnostic) bool
	onWarnings []func(flowi.FlowTarget, diag.List)

	saved        *savedSeed // the flow's latest saved run, kept by LoadSavedSeed
	startPending bool       // a part run waits for the saved run to load
	savedGen     int        // counts forgetSavedSeed calls, so a load that began before one does not store its older result
}

// NewFlowRun returns the run view-model of doc.
func NewFlowRun(b FlowRunBackend, w *Worker, doc *FlowDoc) *FlowRun {
	return &FlowRun{b: b, w: w, doc: doc, details: map[string]*NodeDetail{}, hooks: map[string]map[string]string{}}
}

// LogTo makes a run write its messages to log (an Output step's text, a digest, a warning), each about a step of the flow
// that tree node names. Before: a flow run wrote nothing to the Run log, so an Output step printed nowhere.
func (r *FlowRun) LogTo(log *RunLog, node string) { r.log, r.logNode = log, node }

// IgnoreWith makes a run leave out the warnings that ignored (asked once, when the run starts, for the flow it runs)
// says the collection chose not to be told about: they reach neither the log, nor the count, nor the Problems panel.
func (r *FlowRun) IgnoreWith(ignored func(flowi.FlowTarget) func(diag.Diagnostic) bool) {
	r.ignoreFor = ignored
}

// OnWarnings registers f to run when a run ends, with what it warned about; an empty list says it warned about nothing.
func (r *FlowRun) OnWarnings(f func(flowi.FlowTarget, diag.List)) {
	r.onWarnings = append(r.onWarnings, f)
}

// Warnings is how many warnings the last run gave, counting those a passing step carried.
func (r *FlowRun) Warnings() int { return r.warnings }

// OnStatus registers f to run when a node's shown status changes.
func (r *FlowRun) OnStatus(f func(node, status string)) { r.onStatus = append(r.onStatus, f) }

// OnStatusSettled registers f to run once after each batch of engine events that changed at least one node's status.
//
// Before: a screen that redrew in OnStatus drew once per status, so a batch of 100 events sent 100 whole run views.
func (r *FlowRun) OnStatusSettled(f func()) { r.onSettled = append(r.onSettled, f) }

// OnChange registers f to run when the run starts, ends or fails.
func (r *FlowRun) OnChange(f func()) { r.onChange = append(r.onChange, f) }

func (r *FlowRun) changed() {
	for _, f := range r.onChange {
		f()
	}
}

// Doc is the flow being run.
func (r *FlowRun) Doc() *FlowDoc { return r.doc }

// Running reports a run in progress.
func (r *FlowRun) Running() bool { return r.running }

// Err is the last problem, or "".
func (r *FlowRun) Err() string { return r.err }

// Began is when the last run started, by the engine's clock; zero before a run. A step's Began and Ended count from it.
func (r *FlowRun) Began() time.Time { return r.began }

// Result is the last finished run's result.
func (r *FlowRun) Result() engine.RunResult { return r.result }

// Vars are the flow's variables as the last run ended, masked; nil before a run.
func (r *FlowRun) Vars() map[string]any { return r.vars }

// ClearResults forgets what the last run did at every node.
func (r *FlowRun) ClearResults() {
	for node := range r.details {
		r.setStatus(node, "")
	}
	clear(r.details)
	clear(r.hooks)
	r.vars = nil
	r.changed()
}

// HookKey names a hook of a request's chain for HookState: its phase (pre or
// post), its level (collection, folder, request or version) and its position
// in that level.
func HookKey(phase, level string, index int) string {
	return phase + ":" + level + ":" + strconv.Itoa(index)
}

// HookState is how a hook of request node went in the last run: passed, failed
// and so on, or "" when it did not run (yet).
func (r *FlowRun) HookState(node, key string) string { return r.hooks[node][key] }

// Detail is what the last run did at node.
func (r *FlowRun) Detail(node string) (NodeDetail, bool) {
	d, ok := r.details[node]
	if !ok {
		return NodeDetail{}, false
	}
	return *d, true
}

// Run runs the flow with env and inputs: the saved one, or the draft when it has unsaved edits (they are tried
// without being saved).
//
// A run that is not the debug session's own ends the session: Run pressed while paused used to start a whole run and
// then pause again at the next breakpoint, with the session's parts out of step with the results.
func (r *FlowRun) Run(env string, inputs map[string]string) {
	if r.held() != nil {
		return // the run is in progress, held by the debugger
	}
	r.dbg, r.paused = nil, ""
	r.start(env, inputs, nil, "", nil)
}

// RunPart runs the part of the flow that scope names around node. The steps
// left out keep their last results and feed the ones that run, so there must
// be a last run for a scope that depends on it. It reports false when node is
// not in the flow.
func (r *FlowRun) RunPart(env string, inputs map[string]string, node string, scope RunScope) bool {
	only, ok := PartialNodes(r.doc.Draft().Nodes, node, scope)
	if !ok || r.held() != nil {
		return false
	}
	r.dbg, r.paused = nil, "" // a part run by hand ends a debug session, as Run does
	r.start(env, inputs, only, engine.PurposeStep, nil)
	return true
}

// RunPartEdited is RunPart with some variables changed first: edits maps a variable's name to the text it holds for this
// run (read as JSON, else kept as text), laid over the variables the last run ended with. The steps left out are not
// run again, so the change reaches only the steps that run. The run is kept as a part of the flow, so a run made with
// an edit is never taken for a green run of the flow itself.
func (r *FlowRun) RunPartEdited(env string, inputs map[string]string, node string, scope RunScope, edits map[string]string) bool {
	only, ok := PartialNodes(r.doc.Draft().Nodes, node, scope)
	if !ok || r.held() != nil {
		return false
	}
	r.dbg, r.paused = nil, ""
	r.start(env, inputs, only, engine.PurposeStep, edits)
	return true
}

// start runs the flow, all of it when only is nil.
//
// purpose says why a part of it runs (engine.Purpose*): such a run is saved, but kept out of the flow's trend and
// "last passed". Before: a run of one step, and each segment of a debug session, were saved as runs of the flow.
//
// edits are variables a part run starts with a changed value (see RunPartEdited); a whole run has none.
func (r *FlowRun) start(env string, inputs map[string]string, only []string, purpose string, edits map[string]string) {
	// A part run reads the saved run for the steps this window has no result for; that is read off the UI goroutine
	// first. Before: it was read here, up to 50 reports from disk with the window frozen.
	if only != nil && r.saved == nil && !r.w.inline {
		if r.startPending {
			return // a click while the saved run loads: the first one starts it
		}
		r.startPending = true
		r.LoadSavedSeed(func() {
			r.startPending = false
			r.begin(env, inputs, only, purpose, edits)
		})
		return
	}
	r.begin(env, inputs, only, purpose, edits)
}

func (r *FlowRun) begin(env string, inputs map[string]string, only []string, purpose string, edits map[string]string) {
	opts := flowi.RunOptions{Env: env, Inputs: inputs, Only: only, Trigger: "app", Purpose: purpose}
	if r.doc.Dirty() {
		draft := r.doc.Draft() // try the edits without saving them
		opts.Draft = &draft
	}
	if r.dbg != nil {
		opts.Seed = r.dbg.seed
		if r.breaksInside() {
			opts.Before = r.dbg.gate.before
		}
	}
	r.applySkips(&opts) // before the results are cleared: a hold reads the last run's
	if only != nil {
		opts.Prior, opts.PriorVars = r.priorOutputsWith(opts.Prior, only), withEdits(r.priorVars(), edits)
		r.clearNodes(only)
	} else {
		r.ClearResults()
	}
	r.keepPrints(only)
	ctx, cancel := context.WithCancel(context.Background())
	r.running, r.cancel, r.err = true, cancel, ""
	r.warnings, r.reported, r.ignored = 0, nil, nil
	if r.ignoreFor != nil {
		r.ignored = r.ignoreFor(r.doc.Target())
	}
	r.began = time.Time{}
	clear(r.starts)
	r.changed()
	target, own := r.doc.Target(), ownNodes(r.doc.Draft())
	r.own = own
	if r.log != nil {
		r.log.Begin("run " + r.doc.SavedPath())
	}
	Run(r.w, func() runOutcome { return r.execute(ctx, target, opts, own) }, func(o runOutcome) {
		cancel()
		r.finish(o)
	})
}

// priorOutputsWith adds to held (the skipped steps' last values, nil for none)
// the last run's outputs of the top-level steps not in only.
func (r *FlowRun) priorOutputsWith(held map[string]map[string]any, only []string) map[string]map[string]any {
	prior := held
	if prior == nil {
		prior = map[string]map[string]any{}
	}
	var saved *savedSeed // read when a step has no result from this window, and then once
	for _, n := range r.doc.Draft().Nodes {
		if slices.Contains(only, n.ID) {
			continue
		}
		if r.seed != nil {
			if out, ok := r.seed.Outputs[n.ID]; ok && out != nil {
				prior[n.ID] = withoutMaskedMap(out)
				continue
			}
		}
		if d, ran := r.details[n.ID]; ran && d.Outputs != nil {
			prior[n.ID] = withoutMaskedMap(d.Outputs)
			continue
		}
		// The window has no result for it: the latest saved run of the flow gives one.
		// Before: a part run of a reopened flow had nothing to read, and failed halfway.
		if saved == nil {
			saved = r.savedSeed()
		}
		if out, ok := saved.detail.Outputs[n.ID]; ok && out != nil {
			prior[n.ID] = withoutMaskedMap(out)
		}
	}
	return prior
}

// clearNodes forgets what the last run did at the given top-level steps and
// at the steps inside them.
func (r *FlowRun) clearNodes(ids []string) {
	for _, id := range ids {
		for _, inner := range nodeIDsWithin(r.doc.Draft().Nodes, id) {
			if _, ok := r.details[inner]; ok {
				r.setStatus(inner, "")
				delete(r.details, inner)
			}
		}
	}
	r.changed()
}

// Cancel stops the run (the engine then waits its grace period).
func (r *FlowRun) Cancel() {
	if r.cancel != nil {
		r.cancel()
	}
}

type runOutcome struct {
	result engine.RunResult
	err    error
}

// execute runs off the UI goroutine; events are posted in batches.
func (r *FlowRun) execute(ctx context.Context, t flowi.FlowTarget, o flowi.RunOptions, own ownership) runOutcome {
	running, err := r.b.RunFlow(ctx, t, o)
	if err != nil {
		return runOutcome{err: err}
	}
	var mu sync.Mutex // guards batch
	var batch []engine.Event
	flush := func() {
		mu.Lock()
		events := batch
		batch = nil
		mu.Unlock()
		if len(events) > 0 {
			r.w.Post(func() { r.apply(events) })
		}
	}
	last := time.Now()
	for e := range running.Events() {
		if !own.concerns(e) {
			continue
		}
		mu.Lock()
		batch = append(batch, e)
		mu.Unlock()
		// Before: only the 33 ms timer flushed, and only when another event arrived. A NodeStarted that came right after a
		// flush waited until the step ended, so a slow request never showed "running". A start, and a sign-in prompt
		// (the step then waits for the person), go out at once.
		if time.Since(last) >= refreshEvery || startsOrWaits(e) {
			flush()
			last = time.Now()
		}
	}
	flush()
	return runOutcome{result: running.Wait()}
}

// startsOrWaits tells the events that must reach the screen at once: the run may now stay quiet for a long time.
func startsOrWaits(e engine.Event) bool {
	switch e.(type) {
	case engine.NodeStarted, engine.AuthPrompted, engine.StepHeld:
		return true
	}
	return false
}

func (r *FlowRun) finish(o runOutcome) {
	r.running, r.cancel = false, nil
	r.forgetSavedSeed()
	if o.err != nil {
		r.err = ErrorText(o.err)
	} else {
		r.result, r.vars = o.result, o.result.Report.Vars
		if len(o.result.Diags) > 0 {
			r.err = ErrorText(o.result.Diags.Err())
		}
	}
	r.logEnd(o)
	for _, f := range r.onWarnings {
		f(r.doc.Target(), r.reported)
	}
	r.debugAfter(o)
	r.changed()
}

// logEnd closes the run's section in the log with how it ended: "passed", "failed: …", and the warnings it gave.
func (r *FlowRun) logEnd(o runOutcome) {
	if r.log == nil {
		return
	}
	line := string(o.result.Status)
	switch {
	case o.err != nil:
		line = "error: " + ErrorText(o.err)
	case line == "":
		line = "finished"
	}
	if r.warnings > 0 {
		line += fmt.Sprintf(" · %d %s", r.warnings, map[bool]string{true: "warning", false: "warnings"}[r.warnings == 1])
	}
	r.log.Add(line)
}

// statusRank orders statuses; a node shows its worst instance.
func statusRank(s string) int {
	return slices.Index([]string{"", "skipped", "passed", "running", "cancelled", "failed", "error", "aborted"}, s)
}

// OnPrompt registers f to run when a step waits for the person to sign in.
func (r *FlowRun) OnPrompt(f func(engine.AuthPrompted)) { r.onPrompt = append(r.onPrompt, f) }

func (r *FlowRun) apply(events []engine.Event) {
	hooked := false
	r.statusMoved = false
	defer func() {
		if r.statusMoved {
			r.statusMoved = false
			for _, f := range r.onSettled {
				f()
			}
		}
		if hooked {
			r.changed() // the hook ticks on the cards are part of the view
		}
	}()
	for _, e := range events {
		if r.applyOne(e) {
			hooked = true
		}
	}
}

// applyOne folds one engine event into the run's state. It reports whether the event was a hook finishing.
func (r *FlowRun) applyOne(e engine.Event) (hooked bool) {
	switch ev := e.(type) {
	case engine.RunStarted:
		r.applyRunStarted(ev)
	case engine.NodeStarted:
		r.applyNodeStarted(ev)
	case engine.StepHeld:
		r.applyHeld(ev)
	case engine.AuthPrompted:
		for _, f := range r.onPrompt {
			f(ev)
		}
	case engine.Log:
		r.logLine(ev.Message, ev.Node)
	case engine.Digest:
		for line := range strings.SplitSeq(strings.TrimRight(ev.Text, "\n"), "\n") {
			r.logLine(line, ev.Node)
		}
	case engine.Warning:
		r.applyWarning(ev)
	case engine.HookFinished:
		r.applyHookFinished(ev)
		return true
	case engine.RecordCaptured:
		rec := ev.Record
		r.detail(ev.Node).Record = &rec
	case engine.NodeFinished:
		r.applyNodeFinished(ev)
	}
	return false
}

func (r *FlowRun) applyRunStarted(ev engine.RunStarted) {
	if r.began.IsZero() { // the first one is the run's; a nested run must not move the clock
		r.began = ev.At
	}
}

func (r *FlowRun) applyNodeStarted(ev engine.NodeStarted) {
	d := r.detail(ev.Node)
	if !ev.At.IsZero() {
		if r.starts == nil {
			r.starts = map[string]time.Time{}
		}
		r.starts[ev.Path] = ev.At
		if d.Began.IsZero() || ev.At.Before(d.Began) {
			d.Began = ev.At
		}
	}
	if d.Status == "" || d.Status == "passed" || d.Status == "skipped" {
		r.setStatus(ev.Node, "running")
	}
}

func (r *FlowRun) applyWarning(ev engine.Warning) {
	if r.ignored != nil && r.ignored(ev.Diag) {
		return
	}
	r.warnings++
	r.reported = append(r.reported, ev.Diag)
	if r.log != nil {
		r.log.Add("⚠ " + string(ev.Diag.Code) + ": " + diag.Text(ev.Diag))
	}
}

func (r *FlowRun) applyHookFinished(ev engine.HookFinished) {
	node := nodeOfPath(ev.Path)
	if r.hooks[node] == nil {
		r.hooks[node] = map[string]string{}
	}
	r.hooks[node][HookKey(ev.Phase, ev.Level, ev.Index)] = string(ev.Status)
}

func (r *FlowRun) applyNodeFinished(ev engine.NodeFinished) {
	d := r.detail(ev.Node)
	d.Instances++
	d.Duration += ev.Duration
	if at, ok := r.starts[ev.Path]; ok {
		delete(r.starts, ev.Path)
		if end := at.Add(ev.Duration); end.After(d.Ended) {
			d.Ended = end
		}
	}
	d.Outputs = ev.Outputs
	d.Tries, d.Outcomes, d.Reason = ev.Tries, ev.Outcomes, ev.Reason
	rest, conform := SplitConformance(ev.Diags)
	d.Diags = append(d.Diags, DiagLines(rest)...)
	d.Conformance = append(d.Conformance, conform...)
	status := string(ev.Status)
	if d.Status != "running" && statusRank(d.Status) > statusRank(status) {
		status = d.Status // an earlier instance did worse
	}
	r.setStatus(ev.Node, status)
}

// logLine writes a message of a step to the run log, with the step to open when it is clicked.
func (r *FlowRun) logLine(text, step string) {
	if r.log == nil {
		return
	}
	ref := LogRef{Step: step}
	if r.own.nodes[step] {
		ref.Flow = r.logNode // a step of a subflow is named in the line but cannot be opened from here
	}
	r.log.AddFor(text, ref)
}

func (r *FlowRun) detail(node string) *NodeDetail {
	d, ok := r.details[node]
	if !ok {
		d = &NodeDetail{Node: node}
		r.details[node] = d
	}
	return d
}

func (r *FlowRun) setStatus(node, status string) {
	if d, ok := r.details[node]; ok {
		d.Status = status
	}
	r.statusMoved = true
	for _, f := range r.onStatus {
		f(node, status)
	}
}

// DiagLines is one line of text per diagnostic: "CODE: message".
func DiagLines(l diag.List) []string {
	var out []string
	for _, d := range causesFirst(l) {
		text := diag.Text(d)
		// The check every new request is seeded with was never written by the person reading this, so say where it is.
		// Before: "assertion failed: …" on any 404, from a person who had written no assertion.
		if d.Code == diag.CodeRunAssertFailed && d.Args["node"] == "is-success" && d.Args["check"] == blueprint.StatusCheck {
			text += ". This is the request's default status check, under Hooks"
		}
		out = append(out, string(d.Code)+": "+text)
	}
	return out
}

// causesFirst puts a value that was not found in a response after the other problems: it follows from them, as a
// 404 has no token in it.
//
// Before: the first two of three problems were the missing values, and the failed status check came last.
func causesFirst(l diag.List) diag.List {
	follows := func(d diag.Diagnostic) int {
		if d.Code == diag.CodeRunExtractEmpty || d.Code == diag.CodeRunExtractNoResp {
			return 1
		}
		return 0
	}
	out := slices.Clone(l)
	slices.SortStableFunc(out, func(a, b diag.Diagnostic) int { return follows(a) - follows(b) })
	return out
}

// ownership knows which event paths are this flow's own nodes: not hook
// steps, and not nodes inside subflows.
type ownership struct {
	nodes    map[string]bool
	subflows map[string]bool
}

func ownNodes(f model.Flow) ownership {
	o := ownership{nodes: map[string]bool{}, subflows: map[string]bool{}}
	for n := range model.Walk(f.Nodes) {
		o.nodes[n.ID] = true
		if n.Type == "subflow" {
			o.subflows[n.ID] = true
		}
	}
	return o
}

// concerns reports whether an event is about one of the flow's own nodes.
// Paths look like "a", "p/b1/x", "users[2]/create", "x/pre:request:0/a"
// (a hook step) and "sub/a" (inside a subflow).
func (o ownership) concerns(e engine.Event) bool {
	var node, path string
	var depth int
	switch ev := e.(type) {
	case engine.NodeStarted:
		node, path, depth = ev.Node, ev.Path, ev.Depth
	case engine.NodeFinished:
		node, path, depth = ev.Node, ev.Path, ev.Depth
	case engine.StepHeld:
		return true // only the flow's own steps are held
	case engine.RecordCaptured:
		node, path, depth = ev.Node, ev.Path, ev.Depth
	case engine.HookFinished:
		node, path, depth = nodeOfPath(ev.Path), ev.Path, ev.Depth // path is the request node's own
	case engine.Log, engine.Digest, engine.Warning:
		return true // what a step says, or a run warns, is shown wherever in the run it came from (a subflow's too)
	case engine.RunStarted:
		return true // the clock the steps' start times count from
	case engine.AuthPrompted:
		return true // a person is waited for wherever in the flow (a hook flow's request too)
	default:
		return false
	}
	if depth > 0 || !o.nodes[node] {
		return false
	}
	segments := strings.Split(path, "/")
	for _, s := range segments[:len(segments)-1] {
		id, _, _ := strings.Cut(s, "[")
		if strings.Contains(s, ":") || o.subflows[id] {
			return false
		}
	}
	return true
}

// nodeOfPath is the node id at the end of an event path ("a", "users[2]/create").
func nodeOfPath(path string) string {
	last := path[strings.LastIndex(path, "/")+1:]
	id, _, _ := strings.Cut(last, "[")
	return id
}

// FlowRunBackend is what FlowRun uses of the workspace.
type FlowRunBackend interface {
	RunnerBackend
	SavedRunsBackend
}
