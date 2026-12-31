// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/authx"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// A flow authentication (model.AuthFlow) signs a request in by running one of the collection's flows (a login, a token
// refresh) and putting what the flow returns on the request: a header, a cookie. The result is kept, so the next sends use
// it without running the flow, until it expires or the server refuses it (the statuses of recover_on, 401 unless said
// otherwise): then the flow runs again and the request is sent once more.
//
// Many requests that need the sign-in at the same moment (a run with parallel branches) share one run of the flow: the
// others wait for it and use its result.

const (
	flowAuthDefaultHeader = "Authorization"
	// flowAuthMargin is how long before it runs out a result stops being used, so a request is not sent with a result that
	// expires on the way. A result that is valid for less than ten times this is retired after a tenth of its life.
	flowAuthMargin = 30 * time.Second
)

// FlowAuthCache keeps what flow authentications produced, in memory, between sends. The workspace holds one for as long as
// it is open; a send with none (Deps.FlowAuth nil) runs the flow each time.
type FlowAuthCache struct {
	mu      sync.Mutex
	entries map[string]*flowAuthEntry
}

// NewFlowAuthCache returns an empty cache.
func NewFlowAuthCache() *FlowAuthCache { return &FlowAuthCache{entries: map[string]*flowAuthEntry{}} }

// flowAuthEntry is one authentication's result. Its mutex is held while the flow runs, so that one run serves everyone who
// waits.
type flowAuthEntry struct {
	mu   sync.Mutex
	cred *flowCredential
	gen  int // counts the runs; a send that was refused says which result it used
}

// flowCredential is what the flow produced, ready to be put on a request.
type flowCredential struct {
	items   []authx.Applied
	outputs map[string]string // what the flow returned, for the next run (a refresh flow reads it as its inputs)
	expires time.Time         // zero: until the server refuses it
}

func (c *FlowAuthCache) entry(key string) *flowAuthEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		e = &flowAuthEntry{}
		c.entries[key] = e
	}
	return e
}

// flowFetch runs the flow (or its refresh) and returns the new result. previous is the result being replaced, nil for the
// first.
type flowFetch func(ctx context.Context, previous *flowCredential) (*flowCredential, error)

// use returns the result to send with: the kept one while it is good, else a new one. fetched says this call ran the flow.
func (e *flowAuthEntry) use(ctx context.Context, now time.Time, fetch flowFetch) (cred *flowCredential, gen int, fetched bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cred != nil && (e.cred.expires.IsZero() || now.Before(e.cred.expires)) {
		return e.cred, e.gen, false, nil
	}
	next, err := fetch(ctx, e.cred)
	if err != nil {
		return nil, e.gen, false, err
	}
	e.cred, e.gen = next, e.gen+1
	return next, e.gen, true, nil
}

// recover replaces the result the refused send used (generation used). When another send already did, there is nothing to
// run: that one's result is the new one.
func (e *flowAuthEntry) recover(ctx context.Context, used int, fetch flowFetch) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.gen != used {
		return nil
	}
	next, err := fetch(ctx, e.cred)
	if err != nil {
		return err
	}
	e.cred, e.gen = next, e.gen+1
	return nil
}

// flowAuthSpec is the parameters of a flow authentication.
type flowAuthSpec struct {
	flow, refresh         string
	header, value, cookie string // templates; they read {{outputs.name}}, what the flow returned
	expires               string // a duration (50m), or a template that gives one or a number of seconds ({{outputs.expires_in}})
	recoverOn             []int
}

func parseFlowAuth(a model.Auth) (flowAuthSpec, error) {
	p := map[string]string{}
	for _, kv := range a.Params {
		p[kv.Key] = strings.TrimSpace(kv.Value)
	}
	s := flowAuthSpec{flow: p["flow"], refresh: p["refresh"], header: p["header"], value: p["value"], cookie: p["cookie"], expires: p["expires"]}
	if s.flow == "" {
		return s, errors.New("flow auth needs the flow to run (the parameter flow)")
	}
	if s.value == "" && s.cookie == "" {
		return s, errors.New("flow auth needs value (what to send, for example Bearer {{outputs.token}}) or cookie (for example session={{outputs.session}})")
	}
	if s.header == "" {
		s.header = flowAuthDefaultHeader
	}
	list := p["recover_on"]
	if list == "" {
		list = "401"
	}
	for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		n, err := strconv.Atoi(f)
		if err != nil || n < 100 || n > 599 {
			return s, fmt.Errorf("flow auth: recover_on is a list of statuses (401, 419), not %q", f)
		}
		s.recoverOn = append(s.recoverOn, n)
	}
	return s, nil
}

// flowSigner is the Signer of a flow authentication. It also recovers: see Recover.
type flowSigner struct {
	x     *execution
	spec  flowAuthSpec
	key   string
	entry *flowAuthEntry
	gen   int  // the result this send used
	fresh bool // ...which this send just made, so a refusal of it is not a stale result
}

// flowAuthActive marks a context that is running the flow of the authentication with this key, so a request of that very
// flow that names the authentication is refused and not left waiting for itself.
type flowAuthActive string

// newFlowSigner builds the signer for the flow authentication a, or says why it cannot be built.
func (x *execution) newFlowSigner(a model.Auth) (*flowSigner, error) {
	spec, err := parseFlowAuth(a)
	if err != nil {
		return nil, err
	}
	key := flowAuthKey(x.c.collection.Manifest.ID, x.env.name, a)
	return &flowSigner{x: x, spec: spec, key: key, entry: x.r.deps.FlowAuth.entry(key)}, nil
}

// flowAuthKey names a result: the same authentication in another environment, or with other parameters, is another one.
func flowAuthKey(collection model.ID, env string, a model.Auth) string {
	params := make([]string, 0, len(a.Params))
	for _, kv := range a.Params {
		params = append(params, url.QueryEscape(kv.Key)+"="+url.QueryEscape(kv.Value))
	}
	slices.Sort(params)
	return string(collection) + "\x00" + env + "\x00" + strings.Join(params, "&")
}

// Apply puts the kept result on the request, running the flow first when there is none or it has run out.
func (s *flowSigner) Apply(ctx context.Context, r *httpx.Request) ([]authx.Applied, error) {
	if ctx.Value(flowAuthActive(s.key)) != nil {
		return nil, errors.New("the flow that signs in sends a request that uses the authentication it signs in for: give that request another authentication")
	}
	cred, gen, fetched, err := s.entry.use(ctx, s.x.r.deps.Clock(), s.fetch)
	if err != nil {
		return nil, err
	}
	s.gen = gen
	s.fresh = s.fresh || fetched
	for _, it := range cred.items {
		if err := putApplied(r, it); err != nil {
			return nil, err
		}
	}
	return cred.items, nil
}

func putApplied(r *httpx.Request, it authx.Applied) error {
	switch it.Where {
	case "query":
		u, err := url.Parse(r.URL)
		if err != nil {
			return fmt.Errorf("adding %s to %q: %w", it.Name, r.URL, err)
		}
		q := u.Query()
		q.Set(it.Name, it.Value)
		u.RawQuery = q.Encode()
		r.URL = u.String()
	case "cookie":
		r.Header.Set("Cookie", it.Name+"="+it.Value)
	default:
		r.Header.Set(it.Name, it.Value)
	}
	return nil
}

// Recover is asked after a send was answered: it reports whether the answer is one the authentication recovers from (a
// status of recover_on) and the sign-in has been renewed, so that the request should go out again. A result made for this
// very send is not renewed: the server refused a sign-in that was just made, and running the flow again would only repeat
// it.
func (s *flowSigner) Recover(ctx context.Context, resp *httpx.Response) (bool, error) {
	if resp == nil || !slices.Contains(s.spec.recoverOn, resp.Status) || s.fresh {
		return false, nil
	}
	if err := s.entry.recover(ctx, s.gen, s.fetch); err != nil {
		return false, err
	}
	s.x.diags = append(s.x.diags, diag.New(diag.CodeAuthFlowRetried, diag.Location{}, map[string]string{"status": strconv.Itoa(resp.Status), "flow": s.spec.flow}))
	return true, nil
}

// fetch makes a new result: through the refresh flow when there is one and a result to refresh, and when that fails (or
// there is none) through the flow itself.
func (s *flowSigner) fetch(ctx context.Context, previous *flowCredential) (*flowCredential, error) {
	ctx = context.WithValue(ctx, flowAuthActive(s.key), true)
	if s.spec.refresh != "" && previous != nil {
		if cred, err := s.run(ctx, s.spec.refresh, previous); err == nil {
			return cred, nil
		} else if ctx.Err() != nil {
			return nil, err
		}
	}
	return s.run(ctx, s.spec.flow, previous)
}

// run runs the named flow and turns what it returned into a result. previous (when there is one) is read by the flow as
// its inputs of the same names, so a refresh flow can take the refresh token from the last sign-in, and what the flow does
// not return again stays as it was.
func (s *flowSigner) run(ctx context.Context, name string, previous *flowCredential) (*flowCredential, error) {
	fl, ok := findFlow(s.x.c.collection, name)
	if !ok {
		return nil, fmt.Errorf("the flow %q of the authentication is not a flow of this collection", name)
	}
	inputs := map[string]string{}
	if previous != nil {
		for _, in := range fl.Inputs {
			if v, ok := previous.outputs[in.Name]; ok {
				inputs[in.Name] = v
			}
		}
	}
	outputs, res := s.x.r.runAuthFlow(ctx, s.x.c.collection, fl, inputs)
	if res.Status != StatusPassed {
		detail := string(res.Status)
		if err := res.Diags.Err(); err != nil {
			detail = err.Error()
		}
		return nil, fmt.Errorf("the flow %s did not pass (%s)", name, s.x.r.secrets.String(detail))
	}
	if previous != nil {
		merged := maps.Clone(previous.outputs)
		maps.Copy(merged, outputs)
		outputs = merged
	}
	return s.credentialFrom(outputs)
}

func findFlow(c model.Collection, name string) (model.Flow, bool) {
	for _, f := range c.Flows {
		if f.Path == name || f.Name == name {
			return f, true
		}
	}
	return model.Flow{}, false
}

// credentialFrom renders the templates of the authentication over what the flow returned.
func (s *flowSigner) credentialFrom(outputs map[string]string) (*flowCredential, error) {
	scope := s.x.scope(false)
	values := maps.Clone(scope.Values)
	shown := make(map[string]any, len(outputs))
	for k, v := range outputs {
		shown[k] = v
	}
	values["outputs"] = shown
	scope.Values = values
	cred := &flowCredential{outputs: outputs}
	add := func(where, name, text string) error {
		if text == "" {
			return nil
		}
		v, err := s.x.r.evalTemplate(text, scope)
		if err != nil {
			return fmt.Errorf("flow auth: %s: %w", where, err)
		}
		cred.items = append(cred.items, authx.Applied{Where: where, Name: name, Value: fmt.Sprint(v), Secret: true})
		return nil
	}
	if err := add("header", s.spec.header, s.spec.value); err != nil {
		return nil, err
	}
	if s.spec.cookie != "" {
		name, text, _ := strings.Cut(s.spec.cookie, "=")
		if err := add("cookie", strings.TrimSpace(name), text); err != nil {
			return nil, err
		}
	}
	var err error
	if cred.expires, err = s.expiry(scope); err != nil {
		return nil, err
	}
	return cred, nil
}

// expiry is when the result stops being used: the parameter expires (a duration such as 50m, or seconds, read from the
// flow's outputs if it is a template) from now, less a margin. Zero when none is given.
func (s *flowSigner) expiry(scope template.Scope) (time.Time, error) {
	if s.spec.expires == "" {
		return time.Time{}, nil
	}
	v, err := s.x.r.evalTemplate(s.spec.expires, scope)
	if err != nil {
		return time.Time{}, fmt.Errorf("flow auth: expires: %w", err)
	}
	text := strings.TrimSpace(fmt.Sprint(v))
	life, err := time.ParseDuration(text)
	if err != nil {
		secs, ferr := strconv.ParseFloat(text, 64)
		if ferr != nil {
			return time.Time{}, fmt.Errorf("flow auth: expires is a duration (50m) or a number of seconds, not %q", text)
		}
		life = time.Duration(secs * float64(time.Second))
	}
	margin := min(flowAuthMargin, life/10)
	return s.x.r.deps.Clock().Add(life - margin), nil
}

// runAuthFlow runs fl for a flow authentication and returns what it returned, as text and as it is (a token is not masked
// here: it is about to be put on a request, and the send masks it wherever it shows). The run is kept apart from the flow's
// own runs (PurposeAuth) and is not announced to whoever lists runs.
func (r *runner) runAuthFlow(ctx context.Context, c model.Collection, fl model.Flow, inputs map[string]string) (map[string]string, RunResult) {
	d := r.deps
	d.OnRun = nil
	in := RunInput{Collection: c, Flow: fl, Env: r.env, Inputs: inputs, Purpose: PurposeAuth}
	events := make(chan Event, eventBuffer)
	go func() {
		for range events { // nobody watches a sign-in's steps; the channel must still be drained
		}
	}()
	fr := newFlowRunner(d, in, events)
	res := fr.runFlow(ctx, in)
	close(events)
	fr.mu.Lock()
	kept := fr.outputs
	fr.mu.Unlock()
	out := make(map[string]string, len(kept))
	for _, o := range kept {
		out[o.Name] = fmt.Sprint(o.Value)
	}
	return out, res
}

// What a trial that came out OK has shown (FlowAuthTrial.Proof).
const (
	ProofSignedIn = "signed-in" // a server gave the credential: the flow ran, or a token endpoint issued a token
	ProofBuilt    = "built"     // worked out here from what is saved; no server was asked
	ProofSendOnly = "send-only" // nothing to show before a send: a certificate, or the answer to a server's challenge
)

// FlowAuthTrial is what an authentication produced when it was tried (TryAuth, TryFlowAuth).
type FlowAuthTrial struct {
	OK bool
	// Proof says what an OK trial has shown (ProofSignedIn, ProofBuilt or ProofSendOnly); "" when it is not OK.
	Proof string
	// Items are what it would put on a request, each value masked.
	Items []FlowAuthItem
	// Expires is when the result would stop being used; zero when it is used until the server refuses it.
	Expires time.Time
	// Detail says what happened in a sentence: the sign-in's result, or why there is none.
	Detail string
	Took   time.Duration
}

// FlowAuthItem is one thing a flow authentication puts on a request.
type FlowAuthItem struct {
	Where string // header, cookie or query
	Name  string
	Value string // masked
}

// TryFlowAuth runs the flow of authentication a (an auth block of type flow, of collection c) in environment env and says
// what it would put on a request, without sending any. The result is not kept. It is what the Authentications form's
// "Try it" shows.
func TryFlowAuth(ctx context.Context, d Deps, c model.Collection, a model.Auth, env string) FlowAuthTrial {
	start := d.Clock()
	r := newRunState(d, 0, nil)
	r.closed = true // a trial is not a send: nothing listens to its events
	r.env = env
	probe := model.Request{Path: "(trial)", Default: "1", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "http://localhost/", Auth: &a}}}
	x, diags := r.prepare(call{collection: c, request: probe})
	if diags.HasErrors() {
		return FlowAuthTrial{Detail: errText(diags), Took: elapsed(d.Clock, start)}
	}
	signer, err := x.newFlowSigner(a)
	if err != nil {
		return FlowAuthTrial{Detail: err.Error(), Took: elapsed(d.Clock, start)}
	}
	cred, err := signer.fetch(ctx, nil)
	if err != nil {
		return FlowAuthTrial{Detail: x.r.secrets.String(err.Error()), Took: elapsed(d.Clock, start)}
	}
	t := FlowAuthTrial{OK: true, Proof: ProofSignedIn, Expires: cred.expires, Took: elapsed(d.Clock, start)}
	for _, it := range cred.items {
		x.r.secrets.derived(it.Value)
		t.Items = append(t.Items, FlowAuthItem{Where: it.Where, Name: it.Name, Value: x.r.secrets.String(it.Value)})
	}
	t.Detail = "signed in"
	return t
}

func errText(l diag.List) string {
	if err := l.Err(); err != nil {
		return err.Error()
	}
	return ""
}
