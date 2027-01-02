// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/lifecycle"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// execution is one request being executed, with its hooks.
type execution struct {
	r       *runner
	c       call
	version model.RequestVersion
	source  string
	cfg     config
	env     environment
	state   *nodes.State
	with    map[string]any
	memo    *genMemo
	record  *Record
	status  Status

	// mu guards checks, view and diags: nodes of a hook flow run in their own
	// goroutines (and in parallel inside parallel/batch hook nodes).
	mu   sync.Mutex
	view map[string]any // the request as hooks see it
	// async is what an async request's expressions see once it has run
	// (messages, count, outcome, body, headers); nil before and for HTTP.
	async map[string]any
	diags diag.List
	// checks are what each of the version's assert lines said, in order, for the checks that ran.
	checks []CheckEval
	// messageHooks run for each message a message request keeps (see sendAsync).
	messageHooks []HookRef
	// hooksCheckErrors says a post hook reads the answer's errors list itself, so a non-empty one is not a failure.
	hooksCheckErrors bool
	// traceID is the trace the request was sent in, when the version has trace: checks (see startTrace).
	traceID string
}

// execute runs one request: version and settings, pre-hooks, render, send,
// extract and assert, post-hooks, save (design §4.5 order).
func (r *runner) execute(ctx context.Context, c call) outcome {
	x, diags := r.prepare(c)
	if diags.HasErrors() {
		return outcome{status: StatusError, diags: diags}
	}
	chain, ok := x.hookChain()
	x.messageHooks = chain.Message
	x.hooksCheckErrors = chain.checksGraphQLErrors()
	if ok && x.runPhase(ctx, chain.Pre, nodes.PhasePre) {
		x.sendAndCheck(ctx, chain.Post)
	}
	out := x.outcome()
	// Before: a run stopped between two pre-hooks left the request reading "passed", though nothing was sent.
	if ctx.Err() != nil && out.record == nil && out.status != StatusFailed && out.status != StatusError {
		out.status = StatusCancelled
	}
	// After outcome() has let go of the lock: the scope takes it too.
	out.outcomes = matchOutcomes(x.outcomeList(), out.status, x.checkScope(true))
	return out
}

// sendAndCheck is everything after the pre-hooks: what the version's family does.
func (x *execution) sendAndCheck(ctx context.Context, post []HookRef) {
	if x.r.deps.Offline && !x.playable() {
		x.playBack(ctx, post)
		return
	}
	x.exchange().send(ctx, post)
}

// sendHTTP is sendAndCheck for an HTTP request.
func (x *execution) sendHTTP(ctx context.Context, post []HookRef) {
	b, ok := x.build()
	if !ok {
		return
	}
	resp, ok := x.send(ctx, b)
	if !ok {
		return
	}
	x.observe(b, resp)
	x.warnIfDeprecated()
	x.extractOutputs()
	x.checkExpect()
	x.checkRemoved()
	x.checkAssertions()
	x.checkTrace(ctx)
	x.checkGraphQLErrors(b.bodyText)
	x.checkConformance()
	x.runPhase(ctx, post, nodes.PhasePost)
	if ctx.Err() == nil {
		x.save()
		x.checkSchemas()
	}
}

// headerOf is the response headers of a record.
func headerOf(rec *Record) http.Header {
	header := http.Header{}
	for _, h := range rec.Header {
		header.Add(h.Name, h.Value)
	}
	return header
}

// warnIfDeprecated adds a warning when the response announces its own end (Deprecation, Sunset): the send is not
// failed, since the endpoint works today.
func (x *execution) warnIfDeprecated() {
	if x.record == nil {
		return
	}
	notice, found := lifecycle.Read(headerOf(x.record))
	if !found {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.diags = append(x.diags, diag.New(diag.CodeRunDeprecated, diag.Location{}, map[string]string{
		"request": x.c.request.Label(), "notice": notice.Describe(x.r.deps.Clock()),
	}))
}

// checkSchemas checks the response (and the request body) against the stored
// schemas, then learns from them. What it finds is added to the send's
// diagnostics without changing its status: a schema mismatch never stops a send.
func (x *execution) checkSchemas() {
	// A flowi overlay is often a deliberately odd request (a bad token, a
	// delay), so its responses must not teach the schema what is normal.
	if x.r.deps.Schemas == nil || !x.cfg.schemas || x.record == nil || x.c.overlay != nil {
		return
	}
	notes := x.r.deps.Schemas.Check(x.c.collection, x.c.request, x.version.Label, *x.record)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.diags = append(x.diags, notes...)
}

// prepare resolves what the request runs with: version, settings,
// environment and with values.
func (r *runner) prepare(c call) (*execution, diag.List) {
	v, source, diags := resolveVersion(c, r.prefer)
	if diags.HasErrors() {
		return nil, diags
	}
	v, overlayNotes := laidOver(c, v)
	cfg := newConfig(r.deps.Lookup.Settings(c.collection.Manifest.ID, folderOf(c.request), v.Settings))
	conns := r.connections(c.collection)
	inherited := v.Auth == nil && cfg.defaultAuth != ""
	if name := connectionAuth(conns, v); v.Auth == nil && name != "" {
		v.Auth, inherited = &model.Auth{Use: name}, true // the service's own, unless the request has its own
	} else if inherited {
		v.Auth = &model.Auth{Use: cfg.defaultAuth} // inherited from the collection or a folder, unless the request has its own
	}
	v, diags = withNamedAuth(c.collection, v)
	if diags.HasErrors() {
		return nil, diags
	}
	if inherited {
		var note *diag.Diagnostic
		if v, note = withoutUnusableDefault(v); note != nil {
			overlayNotes = append(overlayNotes, *note)
		}
	}
	env, diags := selectEnvironment(c.collection, r.env, cfg.defaultEnv)
	if diags.HasErrors() {
		return nil, diags
	}
	x := &execution{r: r, c: c, version: v, source: source, cfg: cfg, env: env, status: StatusPassed,
		memo: newGenMemo(r.gen), diags: overlayNotes}
	x.state = &nodes.State{Exprs: r.deps.Exprs, Vars: nodes.NewVars(nil), Request: &nodes.MutableRequest{}, Emit: emitter{x}, Masker: r.secrets,
		Scope: func() template.Scope { return x.scope(false) }, Secret: r.secrets.derived}
	with, diags := x.renderWith()
	x.with = with
	return x, diags
}

// renderWith renders the send's --with templates (top level) or takes a
// hook flow's already-rendered values.
func (x *execution) renderWith() (map[string]any, diag.List) {
	if x.c.withValues != nil {
		return x.c.withValues, nil
	}
	out := map[string]any{}
	var diags diag.List
	for k, src := range x.c.with {
		tpl, err := x.r.deps.Exprs.Parse(src)
		if err == nil {
			var r template.Result
			r, err = tpl.Eval(x.scope(false))
			out[k] = r.Value
			if r.Tainted {
				x.r.secrets.derived(r.Value)
			}
		}
		if err != nil {
			diags = append(diags, templateFailure("with value "+k+" of "+x.c.request.Path, err)...)
		}
	}
	for k, v := range x.c.literal {
		out[k] = v
	}
	return out, diags
}

// hookChain is the hooks this execution runs. Requests inside hook flows
// (depth > 0) run their own hooks only with hooks.nested, and no deeper
// than hooks.max_depth. A request never runs the hook it is being sent from (or one above it), so a hook that sends a
// request of its own collection cannot recurse.
func (x *execution) hookChain() (HookChain, bool) {
	chain := ChainFor(x.c.collection, x.c.request, x.version).Filter(x.c.hooks).suited(x.version)
	if x.version.Expect != "" {
		chain = chain.withoutStatusHook()
	}
	if x.c.depth == 0 {
		return chain, true
	}
	if !x.cfg.nested {
		return HookChain{}, true
	}
	chain = chain.without(x.c.activeHooks)
	if x.c.depth > x.cfg.maxDepth {
		x.fail(StatusFailed, diag.List{diag.New(diag.CodeRunHookDepth, diag.Location{}, map[string]string{"max": itoa(x.cfg.maxDepth)})})
		return HookChain{}, false
	}
	return chain, true
}

// scope is what templates in this execution can read.
func (x *execution) scope(lenient bool) template.Scope {
	// vars and var are the same catch-all view of every variable the request can read (not env, which keeps its
	// own namespace): see variableView.
	view := x.variableView()
	values := map[string]any{
		"env": x.env.values, "secret": x.r.secrets.namespace(x.c.collection.Manifest.ID, x.env),
		"with": x.with, "vars": view, "inputs": map[string]any{}, "nodes": map[string]any{},
		"var": view, "collection_var": collectionVariables(x.c.collection, x.env.values), "saved": x.savedValues(),
	}
	if view := x.currentView(); view != nil {
		values["request"] = view
	}
	maps.Copy(values, x.asyncValues())
	if resp := x.state.Response; resp != nil {
		values["response"], values["status"] = resp.Values(), resp.Status
	}
	return template.Scope{Values: values, Bare: []string{"with", "vars", "inputs", "env", "var", "saved"}, Gen: x.r.gen, Lenient: lenient, Cache: x.r.deps.Exprs}
}

// checkScope is scope plus body and headers of the response as plain names, as the help for
// checks says ("body.data.id != empty"). Before: only response.body and response.headers resolved, so the check the
// editor's own "from the last response" chips wrote (body.name == "x") failed with "undefined body.name".
// Request kinds that have a body of their own (a message, a row set) keep theirs.
func (x *execution) checkScope(lenient bool) template.Scope {
	s := x.scope(lenient)
	if resp := x.state.Response; resp != nil {
		s.Values = withResponseRoots(s.Values, resp.Values())
	}
	return s
}

// withResponseRoots adds body and headers of a response to values, unless the request kind already reads its own.
func withResponseRoots(values, response map[string]any) map[string]any {
	for _, name := range []string{"body", "headers"} {
		if _, own := values[name]; !own {
			values[name] = response[name]
		}
	}
	return values
}

// savedValues are the values earlier sends and runs kept (keep:) that this request can read: global, the collection's
// and its own.
func (x *execution) savedValues() map[string]any {
	return x.r.deps.Saved.View(x.c.collection.Manifest.ID, x.c.request.ID)
}

// variableView is the catch-all behind vars.<name> and var.<name>: the request's declared defaults (an
// environment variable of the same name already replaced them), then the values earlier sends kept, then the
// variables steps have set, then the with: values. A later one wins, the order a bare {{name}} reads them in. env is not part of it.
// Before: var. held only the declared defaults and vars. only what steps had set, two names a letter apart for
// layers a template could not tell apart, and neither saw a with: value.
func (x *execution) variableView() map[string]any {
	out := x.requestVariables()
	maps.Copy(out, x.savedValues())
	maps.Copy(out, x.state.Vars.Snapshot())
	maps.Copy(out, x.with)
	return out
}

// collectionVariables are the collection's own values, each replaced by the
// environment's variable of the same name when the environment has one.
func collectionVariables(c model.Collection, env map[string]any) map[string]any {
	out := make(map[string]any, len(c.Manifest.Variables))
	for _, kv := range c.Manifest.Variables {
		out[kv.Key] = kv.Value
		if v, ok := env[kv.Key]; ok {
			out[kv.Key] = v
		}
	}
	return out
}

// requestVariables are the version's variables as defaults: an environment
// variable of the same name wins, so one request runs against any
// environment and still has values when the environment lacks them.
func (x *execution) requestVariables() map[string]any {
	out := map[string]any{}
	for _, kv := range x.version.Variables {
		out[kv.Key] = kv.Value
		if v, ok := x.env.values[kv.Key]; ok {
			out[kv.Key] = v
		}
	}
	return out
}

// build renders the request strictly, after the pre-hooks, and applies
// their overrides. Missing secrets are reported together.
func (x *execution) build() (built, bool) {
	b, diags := x.render(false)
	diags = append(diags, x.r.secrets.problems(x.env, b.missingSecrets)...)
	if diags.HasErrors() {
		x.fail(StatusError, diags)
		return built{}, false
	}
	return b, true
}

func (x *execution) render(lenient bool) (built, diag.List) {
	b, diags := build(buildInput{
		version: x.version, scope: x.scope(lenient), empty: x.cfg.empty, label: x.c.request.Path,
		root: x.c.collection.Root, secretVars: x.env.secrets, envValues: x.env.values, missingSecret: x.r.secrets.isMissing(x.env.name), memo: x.memo,
		secret: x.r.secrets.derived, defaults: x.r.defaultHeaders(x.cfg),
	})
	applyNodeHeaders(&b, x.c.headers)
	diags = append(diags, applyOverrides(&b, x.state.Request)...)
	if x.c.bodyOver != nil {
		diags = append(diags, applyBody(&b, &nodes.MutableRequest{Body: x.c.bodyOver})...)
	}
	return b, diags
}

func (x *execution) currentView() map[string]any {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.view
}

func (x *execution) setView(v map[string]any) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.view = v
}

// jar is the cookie jar this request uses: its frame's (a flow lane may
// have its own, or none), else the run's.
func (x *execution) jar() *httpx.Jar {
	if x.c.noJar {
		return nil
	}
	if x.c.jar != nil {
		return x.c.jar
	}
	return x.r.jar
}

// requestView is the request as pre-hooks read it: a lenient render, so
// fields that use values not set yet are empty instead of errors.
func (x *execution) requestView() map[string]any {
	return x.exchange().view()
}

func viewOf(b built) map[string]any {
	headers := map[string]any{}
	for name := range b.request.Header {
		headers[name] = b.request.Header.Get(name)
	}
	view := map[string]any{"method": b.request.Method, "url": b.request.URL, "headers": headers, "body": b.bodyText}
	if parsed, ok := parsedJSON(b.bodyText); ok {
		view["json"] = parsed // request.body stays the text, as pre-hooks have always read it; request.json.content is the parsed form
	}
	return view
}

// parsedJSON is text as a template reads a JSON value (see scopeValue), for a JSON object or array; ok is false for
// anything else. Before: a check could read the response body field by field but only search the request's as text,
// so request.body.content == "v2" was undefined.
func parsedJSON(text string) (any, bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return nil, false
	}
	return scopeValue(v), true
}

// send sends the built request. ok is false when nothing usable came back
// (transport failure, or cancellation).
func (x *execution) send(ctx context.Context, b built) (*httpx.Response, bool) {
	x.startTrace(b.request.Header)
	x.r.addTraceparent(b.request.Header, x.c.path)
	// Before authenticate: it fetches OAuth 2 tokens, posting the client secret to the token URL.
	if !x.checkAuthFetchDestination(b.auth) {
		return nil, false
	}
	signer, ok := x.authenticate(ctx, &b)
	if !ok {
		return nil, false
	}
	if !x.checkHTTPSecretDestination(b) {
		return nil, false
	}
	opts, ok := x.clientOptionsFor(b)
	if !ok {
		return nil, false
	}
	opts.CheckRedirect = x.redirectGuard(b)
	opts.Wrap = x.c.wrap
	client, err := httpx.NewClient(opts)
	if err != nil {
		x.fail(StatusError, diag.List{diag.New(diag.CodeHTTPFailed, diag.Location{}, map[string]string{"detail": err.Error()})})
		return nil, false
	}
	defer client.Close()
	attempts, err := client.Do(ctx, b.request)
	if err == nil {
		attempts, err = x.answerChallenge(ctx, client, signer, &b, attempts)
	}
	if err != nil {
		// The context ended (the run was cancelled or the node timed out):
		// nothing usable came back, so this request did not pass.
		x.fail(StatusCancelled, nil)
		return nil, false
	}
	x.record = x.newRecord(b, attempts)
	last := attempts[len(attempts)-1]
	if last.Err != nil {
		x.fail(StatusError, diag.List{transportDiag(last.Err)})
		return nil, false
	}
	return last.Response, true
}

func transportDiag(err error) diag.Diagnostic {
	var te *httpx.TimeoutError
	if errors.As(err, &te) {
		return diag.New(diag.CodeHTTPTimeout, diag.Location{}, map[string]string{"timeout": te.After.String()})
	}
	return diag.New(diag.CodeHTTPFailed, diag.Location{}, map[string]string{"detail": httpHint(err.Error())})
}

func (x *execution) newRecord(b built, attempts []httpx.Attempt) *Record {
	rec := &Record{
		ID: x.r.deps.NewID(), RunID: x.r.runID, CollectionID: x.c.collection.Manifest.ID, RequestID: x.c.request.ID,
		RequestPath: x.c.request.Path, Version: x.version.Label, VersionSource: x.source, At: x.r.deps.Clock(),
		Request: b.sent, Attempts: attemptRecords(attempts), Overlay: x.c.overlayName(),
	}
	if last := attempts[len(attempts)-1]; last.Response != nil {
		fillResponse(rec, last.Response)
	}
	return rec
}

// observe makes the response visible to extraction, assertions and
// post-hooks; the request can no longer be changed.
func (x *execution) observe(b built, resp *httpx.Response) {
	var body any = x.record.Body.Text
	if x.record.Body.Parsed() != nil {
		body = x.record.Body.Scoped()
	}
	x.state.Response = &nodes.Response{Status: resp.Status, Header: resp.Header, Body: body, Text: string(resp.Body), Time: resp.Timings.Total}
	x.state.Request = nil
	if jar := x.jar(); jar != nil {
		x.state.Cookies = jar.All()
	}
	x.setView(viewOf(b))
}

// extractOutputs runs the version's extract: block.
func (x *execution) extractOutputs() {
	for _, e := range x.version.Extract {
		v, err := nodes.Extract(e, x.state.Response, x.state.Cookies)
		if err != nil {
			x.fail(StatusFailed, diag.List{diag.New(diag.CodeRunExtractEmpty, diag.Location{}, map[string]string{"name": e.Name, "detail": err.Error()})})
			continue
		}
		if x.record.Outputs == nil {
			x.record.Outputs = map[string]any{}
		}
		x.record.Outputs[e.Name] = v
		if e.Keep != "" && nodes.HoldsSecret(x.r.secrets.current(), v) {
			x.fail(StatusFailed, diag.List{diag.New(diag.CodeRunExtractEmpty, diag.Location{}, map[string]string{"name": e.Name, "detail": "not kept: the value holds a secret, and saved values are stored in the clear"})})
		} else if e.Keep != "" {
			x.r.deps.Saved.Keep(e.Keep, x.c.collection.Manifest.ID, x.c.request.ID, e.Name, v)
		}
	}
}

// extractedValues is a copy of what the version's extract: block took from the response, nil before it ran or when
// it took nothing. A copy, so a hook that changes it cannot change the record.
func (x *execution) extractedValues() map[string]any {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.record == nil || len(x.record.Outputs) == 0 {
		return nil
	}
	return maps.Clone(x.record.Outputs)
}

func (x *execution) recordCheck(c CheckEval) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.checks = append(x.checks, c)
}

// checkAssertions runs the version's assert: list, and keeps what each check said: the engine used to say only
// which failed, so a request with six passing checks could not say "6/6".
func (x *execution) checkAssertions() {
	for _, check := range x.version.Assert {
		ok, _, err := template.Check(check, x.checkScope(false))
		if err != nil {
			x.recordCheck(CheckEval{Line: check, Verdict: CheckError, Note: err.Error()})
			x.fail(StatusFailed, templateFailure("assert "+check+" of "+x.c.request.Path, err))
			continue
		}
		if !ok {
			saw := nodes.Saw(check, x.checkScope(false))
			x.recordCheck(CheckEval{Line: check, Verdict: CheckFailed, Note: saw})
			x.fail(StatusFailed, nodes.Failed("assert", check, saw, false, emitter{x}))
			continue
		}
		x.recordCheck(CheckEval{Line: check, Verdict: CheckPassed})
	}
}

func (x *execution) save() {
	if !names.AllValid(string(x.c.collection.Manifest.ID), string(x.c.request.ID), x.version.Label) {
		x.r.addSaved(nil, fmt.Errorf("not saving the response of %s: its id or version label is not a plain name", x.c.request.Path))
		return
	}
	if x.record != nil {
		x.record.Env = x.env.name
	}
	files, err := saveRecord(x.record, x.saveDir(), x.savePolicy(), x.r.secrets.current())
	x.r.addSaved(files, err)
	if pinned, err := autoPin(x.record, x.c.request.File, x.cfg.pin, x.r.secrets.current()); err != nil {
		x.r.addSaved(nil, err)
	} else if pinned != "" {
		x.r.addSaved([]string{pinned}, nil)
	}
}

func (x *execution) savePolicy() string {
	if x.c.save != "" {
		return x.c.save
	}
	return x.cfg.save
}

// fail records diagnostics and lowers the status (cancelled > error >
// failed > passed).
func (x *execution) fail(s Status, diags diag.List) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.diags = append(x.diags, diags...)
	if rank(s) > rank(x.status) {
		x.status = s
	}
}

func rank(s Status) int {
	ranks := map[Status]int{StatusPassed: 0, StatusSkipped: 0, StatusFailed: 1, StatusError: 2, StatusCancelled: 3}
	return ranks[s]
}

func (x *execution) outcome() outcome {
	x.mu.Lock()
	defer x.mu.Unlock()
	return outcome{status: x.status, record: x.record, vars: x.state.Vars.Snapshot(), diags: x.diags, checks: slices.Clone(x.checks)}
}

// emitter adapts node output to run events.
type emitter struct{ x *execution }

func (e emitter) Log(node, message string) {
	e.x.r.emit(Log{RunID: e.x.r.runID, Node: node, Message: e.x.r.secrets.String(message)})
}

func (e emitter) Digest(node, format, text string) {
	e.x.r.emit(Digest{RunID: e.x.r.runID, Node: node, Format: format, Text: e.x.r.secrets.String(text)})
}

func (e emitter) Warn(d diag.Diagnostic) {
	e.x.mu.Lock()
	e.x.diags = append(e.x.diags, d)
	e.x.mu.Unlock()
	e.x.r.warn(d)
}

// templateFailure maps a template error to diagnostics for field.
func templateFailure(field string, err error) diag.List {
	b := builder{in: buildInput{label: ""}}
	b.templateErrorField(field, err)
	return b.diags
}
