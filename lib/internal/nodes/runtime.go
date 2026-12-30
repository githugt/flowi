// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/ratelimit"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/template"
)

// Phase is when a node runs relative to its request.
type Phase int

// Phases. PhaseFlow is a node of a flow, with no request in reach.
const (
	PhaseFlow Phase = iota
	PhasePre
	PhasePost
)

// Masker hides secrets in text (vault.Masker, or the engine's live one).
type Masker interface{ String(s string) string }

// Status is a node or lane outcome. The values match engine.Status.
type Status string

// Statuses.
const (
	StatusPassed    Status = "passed"
	StatusFailed    Status = "failed"
	StatusError     Status = "error"
	StatusCancelled Status = "cancelled"
	StatusSkipped   Status = "skipped"
)

// Emitter receives what nodes report while running. Implementations must
// be safe for concurrent use: nodes in different lanes call it at once.
type Emitter interface {
	Log(node, message string)
	Warn(d diag.Diagnostic)
	Digest(node, format, text string)
}

// Outcome is what a node produced: Outputs become nodes.<id> (written
// once). An empty Status means failed when Diags has errors, else passed.
type Outcome struct {
	Outputs map[string]any
	Diags   diag.List
	Status  Status
	// Outcomes are the names of the outcomes a request ended with (success, failure, the ones its version
	// names); empty for a step that is not a request, whose outcome follows its status.
	Outcomes []string
	// Checks are what each assert line of a request said (passed, failed or error), in order.
	Checks []Check
}

// Check is what one assert line said about a response.
type Check struct {
	Line    string
	Verdict string // passed, failed or error; "unknown" from a check tried without a send
	Note    string // for a failed check what it saw; for an errored one why it could not be evaluated
}

// Runtime is what the engine does for nodes: everything that needs the
// scheduler, the network, the clock or the workspace. Nodes describe the
// work; they never start goroutines or open connections themselves.
type Runtime interface {
	// StepLabel names the step with this id as a message names a step (its name, then its id); the id when the flow
	// does not have it.
	StepLabel(id string) string
	// Lanes runs node lists (parallel branches, batch or run_till
	// iterations) under the run's concurrency and branch-error policies.
	// Results are in lane order.
	Lanes(ctx context.Context, lanes []Lane, o LaneOptions) []LaneResult
	Request(ctx context.Context, c RequestCall) Outcome
	Subflow(ctx context.Context, ref model.Ref, inputs map[string]any) Outcome
	HTTP(ctx context.Context, c HTTPCall) HTTPResult
	// Background sends c without waiting (webhook wait: false); failures
	// become FLW-RUN-016 warnings.
	Background(node string, c HTTPCall)
	Sleep(ctx context.Context, d time.Duration) error
	// CloseConnections ends the connections kept open under these names (a close step) and returns the names that
	// were not open. CloseAllConnections ends every one still open and returns how many there were.
	CloseConnections(names []string) (notOpen []string)
	CloseAllConnections() int
	// StopRun ends the run: running steps finish, no step that has not
	// started will (a stop node). Stopped reports it, for loops.
	StopRun()
	Stopped() bool
	// EndIteration ends the current turn of the nearest enclosing loop (a loop_control next): steps already running
	// finish, no step of the turn that has not started will, and the turn counts as passed. LeaveLoop does that and
	// also ends the loop: the lanes that have not started never do, those running finish (LaneResult.Left says the
	// lane left). Both report false outside a loop, and change nothing then. They are scoped to the turn, unlike
	// StopRun, which ends the whole run.
	EndIteration() bool
	LeaveLoop() bool
	// IterationEnded reports that the turn of the loop the calling node sits in has ended (or an outer turn
	// has): a loop inside it starts no more turns.
	IterationEnded() bool
	Now() time.Time
	RandomDuration(lo, hi time.Duration) time.Duration // seeded by the run
	// Report is the report so far of the whole run ("run") or of a
	// finished node, by id, as seen from the calling node.
	Report(of string) (report.Run, bool)
	// WriteFile writes under the run's data directory ("saved" or
	// "digests"). name is one or more "/"-separated segments, each a
	// plain file name; anything else wraps ErrFileName.
	WriteFile(dir, name string, data []byte, appendTo bool) (string, error)
	// CheckSchema checks what an earlier request step received against the
	// response schema kept for its request.
	CheckSchema(step string) SchemaCheck
	// Approve asks a person whether the run goes on (an approve node) and waits for the answer. The reason says why not
	// when the answer is no: declined, timed out, or nobody was there to ask.
	Approve(ctx context.Context, a Approval) (approved bool, reason string)
	// FuzzSubject prepares a request step for fuzzing: its body as it would be sent, and the request-body schema
	// kept for it. An error says why the request cannot be fuzzed (it has no JSON body).
	FuzzSubject(ctx context.Context, c RequestCall) (FuzzSubject, error)
	// Destinations lists the places the run's collection sends reports to (a report step names one).
	Destinations() []ResolvedDestination
	// RegisterCleanup records a call that removes something this run created; the run makes it when it ends (see
	// Cleanup.When). It reports false when the collection has no request with that path.
	RegisterCleanup(c Cleanup) bool
	// ResolveRequest finds a request of the run's collection by its path (or id), for a step that names one.
	ResolveRequest(path string) (model.Ref, bool)
	// ReadFile reads a file WriteFile wrote ("saved" or "digests"); nil data and no error when there is none yet.
	ReadFile(dir, name string) ([]byte, error)
}

// Cleanup is one thing a run asked to have removed. With is rendered when the step ran, so a loop registers one for
// each item.
type Cleanup struct {
	Step, Request, Label, When string
	With                       map[string]any
	Headers                    map[string]string
	// Secret says a value of With is a secret, or there are Headers: it can be sent while the run goes, but not read
	// back from a report.
	Secret bool
}

// ResolvedDestination is a destination with what the run alone can say about it: for a request kind, the request it
// sends, found among the collection's own. Found is false when no request has that path.
type ResolvedDestination struct {
	model.Destination
	Target model.Ref
	Found  bool
}

// FuzzSubject is a request ready to be sent with bad bodies.
type FuzzSubject struct {
	Body   any            // the good body, decoded JSON with numbers as json.Number
	Schema map[string]any // the stored request-body schema, nil when none is kept
}

// SchemaCheck is the result of checking a step's response against its kept
// schema. Found is false when no schema is kept (or the step has no response).
type SchemaCheck struct {
	Found      bool
	Request    string // the request as a message names it (its name and path)
	Status     int
	Violations []SchemaViolation
}

// SchemaViolation is one place a body does not match its schema.
type SchemaViolation struct {
	Path    string
	Message string
}

// ErrFileName is wrapped by Runtime.WriteFile when a name is not a plain
// file name (FLW-RUN-017).
var ErrFileName = errors.New("not a plain file name")

// Lane is one node list a container runs.
type Lane struct {
	Label    string // "[3]", "b1", "then"
	Nodes    []model.Node
	OwnVars  bool // writes stay in the lane (batch iterations)
	OwnNodes bool // nodes.<id> stay in the lane (batch, run_till)
	Item     any
	Index    int
	HasItem  bool // item and index are in scope
}

// LaneOptions say how lanes run.
type LaneOptions struct {
	Concurrency int    // lanes in flight; capped by the run-wide limit
	Wait        string // "all" (default), "any" or "first-success"
	LaneJars    bool   // give lanes their own cookie jars per http.cookies
	// Loop makes each lane one turn of a loop (batch, run_till): a loop_control inside ends its turn, or the loop.
	Loop bool
}

// LaneResult is one lane's outcome. Vars and Nodes are the lane's own
// layers (empty unless the lane had them). First marks the lane that
// settled a wait of any or first-success.
type LaneResult struct {
	Status Status
	Vars   map[string]any
	Nodes  map[string]any
	Diags  diag.List
	First  bool
	// Left: a loop_control inside the lane left the loop (LaneOptions.Loop).
	Left bool
}

// RequestCall is a saved request to run from a request node.
type RequestCall struct {
	Ref     model.Ref
	Version string
	Overlay string // a flowi overlay of the request's collection, "" for none
	// Open, Over and Close are the node's connection use (see model.RequestCall).
	Open, Over string
	// Listen: the opening step subscribes and returns without collecting (see model.RequestCall).
	Listen bool
	Close  bool
	Hooks  model.HookControl
	// Removal says the request removes something the run created: an error status fails it unless the request says
	// what it expects.
	Removal bool
	With    map[string]any
	Headers map[string]string
	// Outcomes are the step's own outcomes, in place of the version's (see model.RequestCall).
	Outcomes []model.Outcome
	// Body, when set, is sent in place of the request's own body (a fuzz case). A string is sent as text and
	// anything else as JSON.
	Body *any
}

// HTTPCall is an ad-hoc HTTP call (fetch, webhook, digest webhook). A
// string Body is sent as text; any other non-nil value as JSON.
type HTTPCall struct {
	Method, URL    string
	Headers, Query map[string]string
	Body           any
}

// HTTPResult is an ad-hoc call's response (nil when it failed).
type HTTPResult struct {
	Response *Response
	Status   Status
	Diags    diag.List
}

// State is what a node can read and change.
type State struct {
	Phase    Phase
	Path     string               // the node instance's path, e.g. users[2]/create
	Vars     *Vars                // vars.<name>
	Request  *MutableRequest      // overrides for the request; nil outside pre-hooks
	Response *Response            // nil before the response
	Cookies  []httpx.StoredCookie // the run's cookie jar, for extract from: cookie
	// Scope returns the template scope for the current state (vars,
	// request, response, env, secrets, …); it is rebuilt by the engine on
	// each call so nodes always see the latest values.
	Scope func() template.Scope
	// Exprs keeps compiled template expressions across node runs (nil: compile each time).
	Exprs  *template.Cache
	Emit   Emitter
	Masker Masker
	// Secret registers a value derived from a secret (a template result
	// that read secret.*), so it is masked wherever it appears later. Nil
	// means nothing is registered.
	Secret func(v any)
	// Keep remembers a value beyond the run (a set value's keep:) in the place scope names, and reports whether it did.
	// Nil means nothing is kept.
	Keep func(scope, name string, v any) bool
	// Runtime does what nodes cannot do alone; nil only in contexts
	// that need none of it.
	Runtime Runtime
}

// derived registers r's value as secret material when it read a secret.
func (s *State) derived(r template.Result) {
	if r.Tainted && s.Secret != nil {
		s.Secret(r.Value)
	}
}

// MutableRequest collects what pre-hook set nodes change. The engine
// applies it on top of the rendered request, so overrides win. Mu guards
// every field: set nodes in parallel hook branches write concurrently.
type MutableRequest struct {
	Mu        sync.Mutex
	Method    *string
	URL       *string
	Headers   map[string]string
	Query     map[string]string
	Body      *any           // replaces the whole body
	BodyPaths map[string]any // dot paths into a JSON body
	Cookies   map[string]string
}

// Response is the response as nodes see it.
type Response struct {
	Status int
	Header http.Header
	Body   any    // parsed JSON, or the text
	Text   string // the body as text (for regex extraction)
	Time   time.Duration
}

// Values is the response scope for templates: status, headers (by lower-
// case name), body, text, time, cookies (by name) and, when the server reports one, ratelimit.
func (r *Response) Values() map[string]any {
	headers := map[string]any{}
	for name, values := range r.Header {
		headers[strings.ToLower(name)] = strings.Join(values, ", ")
	}
	cookies := map[string]any{}
	for _, c := range r.cookies() {
		cookies[c.Name] = c.Value
	}
	out := map[string]any{"status": r.Status, "headers": headers, "body": r.Body, "text": r.Text, "time": r.Time, "cookies": cookies}
	if quota, found := ratelimit.Read(r.Header, time.Now()); found {
		out["ratelimit"] = quota.Values()
	}
	return out
}

func (r *Response) cookies() []*http.Cookie {
	return (&http.Response{Header: r.Header}).Cookies()
}

func (m *MutableRequest) setHeader(name, v string) {
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	m.Headers[name] = v
}
