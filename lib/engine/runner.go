// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/githugt/flowi/lib/internal/secretcmd"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/template"
)

// runner is one run (a standalone send or a flow run): the state shared by
// every node, request and hook flow in it. Node goroutines share it, so
// what they change is guarded: mu guards saved, err and warnings; emitMu
// guards closed and serialises sends on events; rngMu guards rng; the
// secret tracker and generators lock themselves.
type runner struct {
	// listened is set when a receive with no timeout was ended by stopping the send: that is how it finishes, so a
	// standalone send that ends this way is not a cancelled one.
	listened atomic.Bool
	deps     Deps
	in       SendInput // standalone sends only
	kind     string    // "send" or "flow"
	env      string    // requested environment name ("" → defaults.environment)
	overlay  string    // run-level flowi overlay for request steps that name none
	prefer   string    // run version preference
	events   chan<- Event
	runID    string
	seed     uint64
	gen      template.GeneratorFunc
	secrets  *secretTracker
	jar      *httpx.Jar  // sends: the persistent jar; flows: the run's in-memory jar
	jarStore httpx.Store // sends: where the jar is kept; nil for flow runs (their jar is not saved)

	// skip and prior come from RunInput; they are set before any node starts
	// and only read afterwards.
	skip  map[string]bool
	prior map[string]map[string]any

	stop     atomic.Bool // a stop node ended the run: no list starts another node
	mu       sync.Mutex
	saved    []string
	captured []Record
	err      error
	warnings diag.List

	emitMu sync.Mutex
	closed bool // set when the run was aborted: later events are dropped
	// sealed is closed when the run's closing event starts, to free an emit that
	// is blocked on a full buffer while holding emitMu.
	sealed   chan struct{}
	sealOnce sync.Once
	// abortedSendWait bounds how long a closing event waits for room after the
	// run was aborted, since the consumer may be gone.
	abortedSendWait time.Duration

	rngMu sync.Mutex
	rng   *rand.Rand

	// ctx is the run's context, for work that outlives the node starting
	// it (background webhooks); bg counts that work.
	ctx context.Context
	bg  sync.WaitGroup

	inflight inflight       // top-level leaf nodes running, for RunAborted
	builder  *reportBuilder // flow runs: the report, fed by emit
	reportOf *report.Run    // see RunInput.ReportOf

	// rootVars are the flow's variables (the top-level layer), kept so the report can say what they ended as.
	rootVars *nodes.Vars
	// outputs are the flow's declared outputs as the run ended (see keepOutputs).
	outputs []report.OutputValue

	// registries are the Schema Registry clients of the run (see kafka_schema.go).
	registries registryCache

	// cleanups are the things the run registered for removal (cleanup steps), and rootFrame the frame their requests
	// are sent from. Both are guarded by mu.
	cleanups  []*cleanupEntry
	rootFrame *frame

	conns connections // connections kept open between steps, closed when the run ends
	// pool is the HTTP transports of a flow run, so its requests share connections (http.reuse_connections). Nil for
	// a send, which has one request and starts cold.
	pool *httpx.Pool

	limit    int     // run-wide concurrency limit (plan Decision 2)
	limits   *limits // in-flight HTTP cap and rate limits, for every attempt
	laneJars string  // http.cookies for lanes: isolated | shared | off
}

// newRunState is what every run starts with.
func newRunState(d Deps, seed uint64, events chan<- Event) *runner {
	if seed == 0 {
		seed = template.NewSeed()
	}
	limits, _ := newLimits(defaultRunLimit, "", nil, d.Clock, d.After) // no rates: cannot fail
	r := &runner{
		sealed: make(chan struct{}), abortedSendWait: 2 * time.Second,
		deps: d, events: events, runID: d.NewID(), seed: seed, limits: limits, ctx: context.Background(),
		gen:      lockedGenerator(template.NewGeneration(seed, d.Clock).Func()),
		secrets:  &secretTracker{vault: d.Vault, held: d.Held, environ: d.Environ, providers: secretcmd.NewResolver(d.SecretProviders, d.SecretRunner)},
		rng:      rand.New(rand.NewPCG(seed, seed^delaySeedSalt)), //nolint:gosec // delays need reproducibility, not unpredictability
		limit:    defaultRunLimit,
		laneJars: "isolated",
	}
	r.conns.onUncollected = r.warnUncollected
	if r.deps.FlowAuth == nil {
		r.deps.FlowAuth = NewFlowAuthCache()
	}
	if r.deps.Saved == nil {
		r.deps.Saved = NewSaved() // kept values reach later steps of this run, and end with it
	}
	return r
}

// warnUncollected says a connection closed with messages that no step ever collected: they arrived, were held, and
// were thrown away with the connection.
func (r *runner) warnUncollected(name string, count int) {
	messages := "messages"
	if count == 1 {
		messages = "message"
	}
	r.warn(diag.New(diag.CodeAsyncUncollected, diag.Location{}, map[string]string{"name": name, "count": itoa(count), "messages": messages}))
}

// defaultRunLimit is run.max_concurrency's default, for runs (sends) that
// resolve no flow settings.
const defaultRunLimit = 8

// applyLimits sets the run-wide limits from the flow and its settings:
// the flow's execution.max_concurrency wins over run.max_concurrency. A
// bad rate is FLW-FLOW-001 (validate reports it before a run).
func (r *runner) applyLimits(ex model.Execution, cfg config) diag.List {
	r.limit = cmpOrInt(ex.MaxConcurrency, cfg.maxConcurrency, defaultRunLimit)
	if cfg.cookies != "" {
		r.laneJars = cfg.cookies
	}
	limits, err := newLimits(r.limit, ex.RateLimit, ex.HostRateLimits, r.deps.Clock, r.deps.After)
	if err != nil {
		return diag.List{diag.New(diag.CodeFlowOption, diag.Location{}, map[string]string{"field": "execution.rate_limit", "detail": err.Error()})}
	}
	r.limits = limits
	return nil
}

func cmpOrInt(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}

// delaySeedSalt keeps the delay RNG's stream apart from the generators'.
const delaySeedSalt = 0x9e3779b97f4a7c15

func newRunner(d Deps, in SendInput, events chan<- Event) *runner {
	r := newRunState(d, in.Seed, events)
	r.in, r.kind, r.env, r.prefer = in, "send", in.Env, in.PreferVersion
	r.jarStore = httpx.FileStore{File: filepath.Join(d.DataDir(in.Collection.Manifest.ID), "cookies", "jar.json")}
	if d.CookieStore != nil {
		r.jarStore = d.CookieStore(in.Collection.Manifest.ID)
	}
	jar, err := httpx.LoadJarFrom(r.jarStore, d.Clock())
	if err != nil {
		r.err, jar = err, httpx.NewJar() // a damaged jar must not block sending; saving replaces it
	}
	r.jar = jar
	return r
}

// lockedGenerator serialises a generator: gofakeit's source is not safe
// for concurrent use, and nodes in different lanes generate at once.
func lockedGenerator(gen template.GeneratorFunc) template.GeneratorFunc {
	var mu sync.Mutex
	return func(name string, args []any) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		return gen(name, args)
	}
}

// nodeRunner is the runner for a node type (tests inject extra types).
func (r *runner) nodeRunner(t model.NodeType) (nodes.Runner, bool) {
	if r.deps.Nodes != nil {
		return r.deps.Nodes(t)
	}
	return nodes.Lookup(t)
}

// addCaptured keeps a masked record for the run's result.
func (r *runner) addCaptured(rec Record) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.captured = append(r.captured, rec)
}

// addSaved records files the run wrote; the first error is kept.
func (r *runner) addSaved(files []string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saved = append(r.saved, files...)
	if err != nil && r.err == nil {
		r.err = err
	}
}

func (r *runner) after(d time.Duration) <-chan time.Time {
	if r.deps.After != nil {
		return r.deps.After(d)
	}
	return time.After(d)
}

// run is the whole send: start, the request and its hooks, finish.
func (r *runner) run(ctx context.Context) SendResult {
	r.ctx = ctx
	start := r.deps.Clock()
	r.emit(RunStarted{RunID: r.runID, Kind: "send", Env: r.in.Env, Seed: r.seed, At: start})
	out := r.execute(ctx, sendCall(r.in))
	// Background webhooks started by hooks belong to the send: it waits
	// for them (they end with their call or with ctx) before its stream
	// closes, so none emits after the close.
	r.bg.Wait()
	if ctx.Err() != nil && !r.listened.Load() {
		out.status = StatusCancelled
		r.finalEmit(RunCancelled{RunID: r.runID})
		return r.result(out)
	}
	r.saveJar()
	r.finalEmit(RunFinished{RunID: r.runID, Status: out.status, Duration: r.deps.Clock().Sub(start)})
	return r.result(out)
}

func (r *runner) saveJar() {
	r.addSaved(nil, r.jar.SaveTo(r.jarStore))
}

// result masks the outcome for the caller.
func (r *runner) result(out outcome) SendResult {
	m := r.secrets.current()
	res := SendResult{RunID: r.runID, Seed: r.seed, Status: out.status, Saved: r.saved, Err: r.err,
		Diags: maskDiags(out.diags, m)}
	if out.record != nil {
		masked := out.record.Masked(m)
		res.Record = &masked
	}
	if out.vars != nil {
		res.Vars, _ = maskValue(out.vars, m).(map[string]any)
	}
	for _, c := range out.checks {
		c.Note = m.String(c.Note)
		res.Checks = append(res.Checks, c)
	}
	return res
}

// emit sends an event. Sends are serialised and stop once the run is
// closed (aborted), so stragglers never write to a closed stream.
func (r *runner) emit(ev Event) {
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	if r.closed {
		return
	}
	r.record(ev)
	select {
	case r.events <- ev:
	case <-r.sealed: // the run is closing: this late event is dropped
	}
}

func (r *runner) record(ev Event) {
	if r.deps.Observe != nil {
		r.deps.Observe(ev)
	}
	if r.builder != nil {
		r.builder.add(ev)
	}
}

// finalEmit sends one of the run's closing events (RunAborted,
// RunFinished) and closes the run to every other event.
//
// Before: an emit blocked on a full buffer held emitMu, so the closing event of
// an aborted run waited for the same lock and the run could hang for good.
// Closing seals the run first, which frees that emit, and once the run was
// aborted the closing events wait only abortedSendWait for room.
func (r *runner) finalEmit(ev Event) {
	r.seal()
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	_, isAbort := ev.(RunAborted)
	aborted := r.closed || isAbort
	r.closed = true
	r.record(ev)
	if !aborted {
		r.events <- ev
		return
	}
	t := time.NewTimer(r.abortedSendWait)
	defer t.Stop()
	select {
	case r.events <- ev:
	case <-t.C:
	}
}

func (r *runner) seal() {
	r.sealOnce.Do(func() {
		if r.sealed != nil {
			close(r.sealed)
		}
	})
}

func (r *runner) warn(d diag.Diagnostic) {
	masked := maskDiag(d, r.secrets)
	r.mu.Lock()
	r.warnings = append(r.warnings, masked)
	r.mu.Unlock()
	r.emit(Warning{RunID: r.runID, Diag: masked})
}

// call is one request to execute: the request being sent, or a request
// node inside a hook flow (depth > 0).
type call struct {
	collection model.Collection
	request    model.Request
	pinned     string
	flowPrefer string            // prefer_version of the hook flow calling it
	with       map[string]string // templates
	literal    map[string]string // values used as they are; one wins over with
	withValues map[string]any    // already rendered (request nodes in hook flows)
	hooks      model.HookControl
	save       string
	depth      int
	path       string                       // the request node's path; "" for a standalone send
	headers    map[string]string            // a request node's headers
	removal    bool                         // it removes something a run created (see model.RequestCall.Removal)
	jar        *httpx.Jar                   // the node's frame jar; nil → the run's
	noJar      bool                         // the node's lane has cookies off
	overlay    *Overlay                     // a standalone send's flowi overlay
	confirm    func([]RecordMessage) []bool // a standalone send's say in what its receive acknowledges
	// messageHeaders are added to the message a standalone send sends.
	messageHeaders []Header
	wrap           func(http.RoundTripper) http.RoundTripper // see SendInput.Wrap
	outcomes       []model.Outcome                           // the step's own, in place of the version's; none: the version's
	bodyOver       *any                                      // a fuzz case: sent in place of the request's own body
	conn           connUse                                   // a request node's use of a connection kept open
	// activeHooks are the hook steps this request is being sent from, at any depth: it does not run them again.
	activeHooks []string
}

// outcome is what executing one request produced.
type outcome struct {
	status Status
	record *Record
	vars   map[string]any
	diags  diag.List
	// outcomes are the outcomes of the request that held when it finished (see matchOutcomes).
	outcomes []string
	// checks are what each assert line said (see execution.checks).
	checks []CheckEval
}

func maskDiags(l diag.List, m interface{ String(string) string }) diag.List {
	out := make(diag.List, len(l))
	for i, d := range l {
		out[i] = maskDiag(d, m)
	}
	return out
}

func maskDiag(d diag.Diagnostic, m interface{ String(string) string }) diag.Diagnostic {
	if len(d.Args) == 0 {
		return d
	}
	args := make(map[string]string, len(d.Args))
	for k, v := range d.Args {
		args[k] = m.String(v)
	}
	d.Args = args
	return d
}

func elapsed(clock func() time.Time, since time.Time) time.Duration { return clock().Sub(since) }

// traceparentName is the W3C Trace Context request header.
const traceparentName = "traceparent"

// addTraceparent adds the trace context of the call made by node path,
// unless the request already names one (the user's header wins).
func (r *runner) addTraceparent(h http.Header, nodePath string) {
	if r.deps.Traceparent == nil || h.Get(traceparentName) != "" {
		return
	}
	if v := r.deps.Traceparent(r.runID, nodePath); v != "" {
		h.Set(traceparentName, v)
	}
}
