// SPDX-License-Identifier: Apache-2.0

// Package trigger is the HTTP interface that starts flow runs:
//
//	POST /flows/<flow>/run[?collection=<c>][&wait=<duration>]
//	GET  /runs/<id>
//	GET  /healthz
//
// Every route but /healthz needs "Authorization: Bearer <token>". The
// token is checked before the path is looked at, so a caller without it
// learns nothing about which flows exist. A named token (see package tokens) may be limited to some flows and
// environments and to a time: a call outside its scope is answered 403, an expired token 401, and a limited token
// can read only the runs it started. An address that sends ten bad
// tokens in a minute is answered 429 until the minute ends; a request with
// the right token is never refused for it, since callers behind a proxy
// share one address.
//
// The endpoint speaks plain HTTP, so the token crosses the network in the
// clear: keep it on loopback, or put a TLS-terminating proxy in front.
package trigger

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/serve/runs"
	"github.com/githugt/flowi/lib/serve/tokens"
)

// ErrNoToken is returned by New when there is neither a token nor a token store: triggers without
// authentication are never offered.
var ErrNoToken = errors.New("triggers need a token")

// Authenticator looks a presented token up; *tokens.Store is one.
type Authenticator interface {
	Authenticate(secret string) (tokens.Token, tokens.Result)
	// Blocked says the single token of earlier releases, by its SHA-256, was turned off or replaced.
	Blocked(digest [sha256.Size]byte) bool
}

const (
	maxBody        = 1 << 20
	defaultMaxWait = 5 * time.Minute
	retryAfter     = "5"
	maxMessages    = 20
)

// Options configure the handler.
type Options struct {
	// Token is a token with full power and no expiry (the single token of earlier releases; "" for none). It makes
	// the calls whose Source is "trigger".
	Token string
	// Tokens are the named tokens, each with the scopes and expiry it was made with ("trigger:<name>" is the Source
	// of its runs). At least one of Token and Tokens is needed.
	Tokens  Authenticator
	Runs    *runs.Manager
	MaxWait time.Duration // longest ?wait= honoured (default 5m)
	// Called, when set, is told of each call that asked for a run with a token this server knows: what was started,
	// or why it was not.
	Called func(tokens.Call)
	Logger *slog.Logger
	Now    func() time.Time // for the failure window (default time.Now)
}

type handler struct {
	digest  [sha256.Size]byte // of the legacy token, so comparison time does not depend on its length
	legacy  bool              // there is one
	tokens  Authenticator
	runs    *runs.Manager
	maxWait time.Duration
	log     *slog.Logger
	denied  *failureLimiter
	called  func(tokens.Call)
	now     func() time.Time
}

// New returns the trigger handler.
func New(o Options) (http.Handler, error) {
	if o.Token == "" && o.Tokens == nil {
		return nil, ErrNoToken
	}
	if o.MaxWait <= 0 {
		o.MaxWait = defaultMaxWait
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &handler{digest: sha256.Sum256([]byte(o.Token)), legacy: o.Token != "", tokens: o.Tokens, runs: o.Runs, maxWait: o.MaxWait, log: o.Logger, denied: newFailureLimiter(o.Now), called: o.Called, now: o.Now}, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	who, why := h.authorise(r)
	if why != "" {
		// A valid token is never locked out: behind a proxy every caller shares one address, so a lockout that
		// also refused the right token would let anyone shut every caller out. The lockout only stops a
		// caller that keeps sending wrong ones.
		remote := remoteHost(r)
		if h.denied.locked(remote) {
			h.log.Warn("trigger call refused", "Event", "TriggerLockedOut", "Remote", r.RemoteAddr)
			w.Header().Set("Retry-After", strconv.Itoa(int(failureWindow/time.Second)))
			writeError(w, http.StatusTooManyRequests, "too many failed attempts; try again later")
			return
		}
		h.denied.recordFailure(remote)
		h.log.Warn("trigger call denied", "Event", "TriggerDenied", "Remote", r.RemoteAddr, "Method", r.Method, "Token", who.name())
		h.note(r, who, why)
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, why)
		return
	}
	if name, ok := notebookRoute(r.URL.Path); ok {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		h.startNotebook(w, r, name, who)
		return
	}
	switch flow, ok := flowRoute(r.URL.Path); {
	case ok && r.Method == http.MethodPost:
		h.start(w, r, flow, who)
	case ok:
		methodNotAllowed(w, http.MethodPost)
	case strings.HasPrefix(r.URL.Path, "/runs/") && r.Method == http.MethodGet:
		h.report(w, strings.TrimPrefix(r.URL.Path, "/runs/"), who)
	case strings.HasPrefix(r.URL.Path, "/runs/"):
		methodNotAllowed(w, http.MethodGet)
	default:
		writeError(w, http.StatusNotFound, "no such route")
	}
}

// caller is who a call was authorised as.
type caller struct {
	source string // the Source of the runs it starts: "trigger", or "trigger:<name>" for a named token
	scopes tokens.Scopes
}

// name is the token's name: "default" for the single token of earlier releases, "" when the caller is not known.
func (c caller) name() string {
	if c.source == "trigger" {
		return "default"
	}
	return strings.TrimPrefix(c.source, "trigger:")
}

// note records a call for a run that was refused, when the token is one this server knows.
func (h *handler) note(r *http.Request, who caller, why string) {
	if h.called == nil || who.source == "" || r.Method != http.MethodPost {
		return
	}
	call := tokens.Call{At: h.now(), Token: who.name(), Refused: why}
	if flow, ok := flowRoute(r.URL.Path); ok {
		call.Flow = flow
	} else if name, ok := notebookRoute(r.URL.Path); ok {
		call.Notebook = name
	} else {
		return
	}
	h.called(call)
}

// own says whether the caller may see the run with this source: a caller limited by scope sees only the runs it
// started, one without limits sees every run.
func (c caller) own(source string) bool { return c.scopes.Unrestricted() || source == c.source }

const (
	needToken    = "a bearer token is required"
	tokenExpired = "this token has expired; ask for a new one"
	tokenOff     = "this token is disabled"
)

// authorise tells who the bearer token is, or, when it is not accepted, what to say to the caller.
func (h *handler) authorise(r *http.Request) (caller, string) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return caller{}, needToken
	}
	got := sha256.Sum256([]byte(token))
	// Both are always tried, so the time taken does not say which kind of token was near.
	legacy := h.legacy && subtle.ConstantTimeCompare(got[:], h.digest[:]) == 1
	var named tokens.Token
	result := tokens.Unknown
	if h.tokens != nil {
		named, result = h.tokens.Authenticate(token)
	}
	switch {
	case legacy && h.tokens != nil && h.tokens.Blocked(got):
		return caller{source: "trigger"}, tokenOff
	case result == tokens.Disabled:
		return caller{source: "trigger:" + named.Name}, tokenOff
	case legacy:
		return caller{source: "trigger"}, ""
	case result == tokens.Valid:
		return caller{source: "trigger:" + named.Name, scopes: named.Scopes}, ""
	case result == tokens.Expired:
		return caller{source: "trigger:" + named.Name}, tokenExpired
	}
	return caller{}, needToken
}

// notebookRoute extracts <name> from /notebooks/<name>/run. A notebook in a folder holds a slash.
func notebookRoute(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, "/notebooks/")
	if !ok {
		return "", false
	}
	return strings.CutSuffix(rest, "/run")
}

// startNotebook runs a notebook. Its blocks may each name an environment of their own and send any request of the
// collection, which a token's flow and environment limits cannot be held to, so only a token without limits may.
func (h *handler) startNotebook(w http.ResponseWriter, r *http.Request, name string, who caller) {
	if name == "" {
		writeError(w, http.StatusNotFound, "no notebook named in the path")
		return
	}
	if !who.scopes.Unrestricted() {
		h.log.Warn("trigger call out of scope", "Event", "TriggerOutOfScope", "Token", who.source, "Notebook", name, "Remote", r.RemoteAddr)
		h.note(r, who, "limited tokens may not start notebooks")
		writeError(w, http.StatusForbidden, "this token is limited to certain flows or environments, so it may not start a notebook")
		return
	}
	b, err := readBody(w, r)
	if err != nil {
		writeBodyError(w, err)
		return
	}
	if len(b.Inputs) > 0 || b.PreferVersion != "" || b.Seed != 0 {
		writeError(w, http.StatusBadRequest, "a notebook takes only env")
		return
	}
	h.launch(w, r, runs.Request{Notebook: name, Collection: r.URL.Query().Get("collection"), Env: b.Env, Source: who.source}, name, who)
}

// flowRoute extracts <flow> from /flows/<flow>/run. A flow path may hold
// slashes (users/signup).
func flowRoute(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, "/flows/")
	if !ok {
		return "", false
	}
	flow, ok := strings.CutSuffix(rest, "/run")
	return flow, ok
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeError(w, http.StatusMethodNotAllowed, "use "+allow)
}

// body is the optional JSON body of a trigger call.
type body struct {
	Env           string         `json:"env"`
	Inputs        map[string]any `json:"inputs"`
	PreferVersion string         `json:"prefer_version"`
	Seed          uint64         `json:"seed"`
}

func (h *handler) start(w http.ResponseWriter, r *http.Request, flow string, who caller) {
	if flow == "" {
		writeError(w, http.StatusNotFound, "no flow named in the path")
		return
	}
	if !who.scopes.AllowsFlow(flow) {
		h.log.Warn("trigger call out of scope", "Event", "TriggerOutOfScope", "Token", who.source, "Flow", flow, "Remote", r.RemoteAddr)
		h.note(r, who, "not a flow this token may start")
		writeError(w, http.StatusForbidden, "this token may not start that flow")
		return
	}
	b, err := readBody(w, r)
	if err != nil {
		writeBodyError(w, err)
		return
	}
	if !who.scopes.AllowsEnv(b.Env) {
		h.log.Warn("trigger call out of scope", "Event", "TriggerOutOfScope", "Token", who.source, "Flow", flow, "Env", b.Env, "Remote", r.RemoteAddr)
		h.note(r, who, "not an environment this token may use")
		writeError(w, http.StatusForbidden, "this token may only use the environments: "+strings.Join(who.scopes.Envs, ", ")+"; name one in env")
		return
	}
	h.launch(w, r, runs.Request{
		Flow: flow, Collection: r.URL.Query().Get("collection"), Env: b.Env, PreferVersion: b.PreferVersion,
		Inputs: stringInputs(b.Inputs), Seed: b.Seed, Source: who.source,
	}, flow, who)
}

// launch starts the run a call asked for and answers it, waiting for the end when the call says to.
func (h *handler) launch(w http.ResponseWriter, r *http.Request, req runs.Request, what string, who caller) {
	wait, err := parseWait(r.URL.Query().Get("wait"), h.maxWait)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rec, err := h.runs.Start(req)
	if err != nil {
		h.refuse(w, what, err)
		return
	}
	if h.called != nil {
		h.called(tokens.Call{At: h.now(), Token: who.name(), Flow: req.Flow, Notebook: req.Notebook, Env: req.Env, RunID: rec.ID})
	}
	h.log.Info("trigger accepted", "Event", "TriggerAccepted", "RunID", rec.ID, "Flow", req.Flow, "Notebook", req.Notebook, "Token", who.source, "Remote", r.RemoteAddr)
	w.Header().Set("Location", "/runs/"+rec.ID)
	if wait > 0 {
		ctx, cancel := contextWithWait(r, wait)
		defer cancel()
		if done, ok := h.runs.Await(ctx, rec.ID); ok && done.Status != runs.StatusRunning {
			writeJSON(w, http.StatusOK, view(done))
			return
		}
	}
	writeJSON(w, http.StatusAccepted, view(rec))
}

// reportLookup bounds asking other instances about a run.
const reportLookup = 3 * time.Second

func (h *handler) report(w http.ResponseWriter, id string, who caller) {
	ctx, cancel := context.WithTimeout(context.Background(), reportLookup)
	defer cancel()
	rec, ok := h.runs.Find(ctx, id)
	if ok && !who.own(rec.Source) {
		ok = false // a limited token learns nothing of the runs of others
	}
	if !ok {
		writeError(w, http.StatusNotFound, "no such run (it may be too old to remember)")
		return
	}
	writeJSON(w, http.StatusOK, view(rec))
}

// refuse answers a start that did not happen. Only messages written for
// users are shown; anything else is logged and answered generically.
func (h *handler) refuse(w http.ResponseWriter, flow string, err error) {
	var se *runs.StartError
	switch {
	case errors.Is(err, runs.ErrBusy):
		w.Header().Set("Retry-After", retryAfter)
		writeError(w, http.StatusTooManyRequests, "too many runs in flight; try again shortly")
	case errors.Is(err, runs.ErrClosed):
		writeError(w, http.StatusServiceUnavailable, "the server is shutting down")
	case errors.As(err, &se) && se.Kind == runs.KindNotFound:
		writeError(w, http.StatusNotFound, se.Message)
	case errors.As(err, &se) && se.Kind == runs.KindAmbiguous:
		writeError(w, http.StatusConflict, se.Message)
	case errors.As(err, &se) && se.Kind == runs.KindInvalid:
		writeError(w, http.StatusBadRequest, se.Message)
	default:
		h.log.Error("trigger could not start a run", "Event", "TriggerFailed", "Flow", flow, "Error", err)
		writeError(w, http.StatusInternalServerError, "the run could not be started")
	}
}

type bodyError struct {
	status int
	msg    string
}

func (e *bodyError) Error() string { return e.msg }

func writeBodyError(w http.ResponseWriter, err error) {
	var be *bodyError
	if errors.As(err, &be) {
		writeError(w, be.status, be.msg)
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func readBody(w http.ResponseWriter, r *http.Request) (body, error) {
	var b body
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return b, nil // no body is fine
		case errors.As(err, &tooBig):
			return b, &bodyError{http.StatusRequestEntityTooLarge, fmt.Sprintf("the body is larger than %d bytes", maxBody)}
		}
		return b, &bodyError{http.StatusBadRequest, "the body is not valid: " + err.Error()}
	}
	if dec.More() {
		return b, &bodyError{http.StatusBadRequest, "the body has content after the JSON object"}
	}
	for name, v := range b.Inputs {
		if name == "" {
			return b, &bodyError{http.StatusBadRequest, "an input has an empty name"}
		}
		switch v.(type) {
		case string, float64, bool:
		default:
			return b, &bodyError{http.StatusBadRequest, fmt.Sprintf("input %q must be text, a number or true/false", name)}
		}
	}
	return b, nil
}

// stringInputs renders scalar JSON values as the text a template would hold.
func stringInputs(in map[string]any) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		switch x := v.(type) {
		case string:
			out[k] = x
		case float64:
			out[k] = strconv.FormatFloat(x, 'f', -1, 64)
		case bool:
			out[k] = strconv.FormatBool(x)
		}
	}
	return out
}

func parseWait(raw string, limit time.Duration) (time.Duration, error) {
	if raw == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("wait must be a positive duration such as 30s, got %q", raw)
	}
	return min(d, limit), nil
}
