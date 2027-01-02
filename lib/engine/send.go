// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"net/http"
	"time"

	"github.com/githugt/flowi/lib/internal/secretcmd"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/authx"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/template"
	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/vault"
)

// Lookup gives the engine the loaded collections. The facade implements
// it over the workspace.
type Lookup interface {
	Collection(id model.ID) (model.Collection, bool)
	// Request and Flow resolve a reference made from collection from
	// (cross-collection references name their collection).
	Request(ref model.Ref, from model.ID) (model.Collection, model.Request, bool)
	Flow(ref model.Ref, from model.ID) (model.Collection, model.Flow, bool)
	// Settings resolves every layer for a request version in folder
	// (collection-relative, e.g. "requests/auth"), including the user,
	// workspace, environment-variable and flag layers.
	Settings(collection model.ID, folder string, version model.Settings) settings.Resolved
}

// SendInput is one standalone send.
type SendInput struct {
	Collection    model.Collection
	Request       model.Request
	Env           string // environment name; "" → defaults.environment; still "" → no environment
	PinnedVersion string
	PreferVersion string
	With          map[string]string // templates, rendered once against env and generators
	// Literal are values for bare names that are used exactly as they are, never read as templates: a message being
	// sent on may hold {{ }}, or bytes that are not text. One wins over With.
	Literal map[string]string
	Hooks   model.HookControl
	Seed    uint64 // 0 → a random seed, reported in the result
	Save    string // "" → the responses.save setting

	// Overlay, when set, is laid over the resolved version before anything is
	// rendered or sent. What does not fit is reported as warnings.
	Overlay *Overlay

	// Confirm, when set, is for a request that receives messages from a source that holds them (a queue, a consumer
	// group): it is asked once, when the receive has ended, which of the messages kept to acknowledge, one for one and
	// in order, masked as their events are. The others stay on the source (see transport.Receive.Confirm).
	Confirm func(kept []RecordMessage) []bool

	// MessageHeaders are added, as they are, to the message a message request sends; one whose name the request sets
	// itself is left out.
	MessageHeaders []Header

	// Wrap, when set, is put around the transport of the request's own HTTP call (not of its hooks): it sees each
	// request as it goes on the wire, credentials and all, so what it keeps must be masked by whoever set it.
	Wrap func(http.RoundTripper) http.RoundTripper
}

// Overlay is a flowi overlay chosen for a send: its name and the operations
// that apply to the request (shared part first).
type Overlay struct {
	Name string
	Ops  []model.OverlayOp
}

// sendCall is the call a standalone send makes.
func sendCall(in SendInput) call {
	return call{collection: in.Collection, request: in.Request, pinned: in.PinnedVersion, with: in.With, literal: in.Literal, hooks: in.Hooks, save: in.Save, overlay: in.Overlay, confirm: in.Confirm, messageHeaders: in.MessageHeaders, wrap: in.Wrap}
}

// SchemaChecker validates a response against the schemas stored for its
// request and learns from it (the facade implements it). Its diagnostics are
// notes on the send: they never change its status.
type SchemaChecker interface {
	Check(c model.Collection, r model.Request, version string, rec Record) diag.List
}

// SchemaMatcher is a SchemaChecker that can also check one body against the
// response schema kept for a request, for a flow's schema check. found is
// false when no schema is kept for that status.
type SchemaMatcher interface {
	Match(c model.Collection, r model.Request, version string, status int, body any) (violations []SchemaViolation, found bool)
}

// SchemaViolation is one place a body does not match its schema.
type SchemaViolation struct {
	Path    string
	Message string
}

// Deps are the engine's collaborators.
type Deps struct {
	// OnSend and OnRun, when set, are called with the result of a send or a flow run just before it is reported as
	// ended, so whatever they write is there by the time Wait returns.
	OnSend  func(SendResult)
	OnRun   func(RunResult)
	Lookup  Lookup
	Schemas SchemaChecker // nil: bodies are not checked or learned
	// ValidateResponses, when set (off, warn or error), is what this run does about responses that stray from their
	// OpenAPI description, in place of the validate_responses setting. "" leaves it to the setting.
	ValidateResponses string
	// Transports runs async requests, by protocol (nil → every protocol this
	// build speaks); tests pass fakes.
	Transports transport.Registry
	// GRPC makes gRPC calls (nil → the real client, grpcx.Run); tests pass fakes.
	GRPC GRPCRunner
	// Dataset runs dataset queries (nil → the real stores, dataset.Default); tests pass fakes.
	Dataset DatasetRunner
	Vault   *vault.Vault
	// Held gives a secret value its owner keeps in memory only, for an environment and a secret name (nil: none). It
	// is used when the vault has no value, and is masked as any secret is.
	Held func(env, name string) (string, bool)
	// Exprs keeps the compiled expressions of templates between sends and runs (nil: each is compiled every time). The
	// owner of the Deps makes one with template.NewCache and keeps it as long as the Deps.
	Exprs *template.Cache
	// SecretProviders are the entries of the personal setting secrets.providers, which a secret declared with a
	// provider and a reference is read through (nil: none defined). SecretRunner runs a provider's command (nil → a
	// real command, without a shell); tests pass a fake.
	SecretProviders []string
	SecretRunner    secretcmd.Runner
	// CookieStore returns where a collection's cookie jar is kept between sends (nil: a file in DataDir).
	CookieStore func(collection model.ID) httpx.Store
	Environ     []string // for the proxy fallback (HTTP_PROXY, …)
	DataDir     func(collection model.ID) string
	Clock       func() time.Time
	NewID       func() string // ULIDs for runs and records
	// After waits like time.After (nil → time.After); tests pass a
	// controllable clock so delays and grace periods need no sleeping.
	After func(time.Duration) <-chan time.Time
	// Nodes returns a node type's runner (nil → nodes.Lookup); tests add
	// recording or blocking node types.
	Nodes func(model.NodeType) (nodes.Runner, bool)
	// Approve answers an approve step: whether the run goes on. It blocks until a person has answered, the step's
	// timeout has passed or ctx is done. nil: nobody is there to ask, so every approve step is declined and says so.
	Approve func(ctx context.Context, a Approval) (approved bool, reason string)
	// Observe, when set, receives every event of every run as it is
	// emitted, in order, on the emitting goroutine under the run's emit
	// lock. It must return quickly and must not call back into the run.
	Observe func(Event)
	// Phases, when true, makes every HTTP attempt emit RequestPhase events as it goes through DNS, connect, TLS,
	// waiting and receiving. Off by default: it adds events to a run's stream, which the command line and its reports
	// do not want.
	Phases bool
	// UserAgent is the User-Agent requests send unless a setting or the
	// request names one ("" → "Flowi").
	UserAgent string
	// Traceparent, when set, returns the W3C traceparent header value for
	// the call made by node path ("" for a standalone send) of run runID.
	// It is added to outgoing requests that do not carry one already.
	Traceparent func(runID, path string) string
	// AuthTokens keeps OAuth 2.0 tokens between sends (nil: every send asks
	// the token endpoint again).
	AuthTokens *authx.TokenCache
	// FlowAuth keeps what flow authentications produced between sends (nil: each run of the engine has its own, so a flow
	// that signs in runs again for every send).
	FlowAuth *FlowAuthCache
	// Connections returns the workspace's named services (nil: only the collection's are known): see model.Connection.
	Connections func() []model.Connection
	// Saved keeps the values extract and set steps keep beyond a send or run (nil: a run keeps them only for its own
	// steps, so a flow can use them but nothing outlives it).
	Saved *Saved
	// Transport, when set, sends every HTTP attempt instead of the network (nil: the real one). A run played
	// back from a recording uses it.
	Transport http.RoundTripper
	// Offline is set for a replay: nothing is connected to. HTTP goes through Transport, a token request too; a message
	// request, a GraphQL subscription, a gRPC call and a query of a database or data file are answered by Playback, and
	// fail without one; nobody is asked to sign in and no tracing backend is asked.
	Offline bool
	// Playback answers, when Offline, the calls Transport cannot.
	Playback Playback
	// Before, when set, is called before each step of the flow being run that is about to start, and the step starts
	// when it returns: a debugger holds it there. It must return when ctx ends, and may be called from several steps
	// at once. While it is set the time limits of loops and branches are not applied.
	Before func(ctx context.Context, at StepPoint) StepChange
	// SendPool, when set, supplies the transports of standalone sends (a flow run has its own pool), so sends to the
	// same host reuse a connection. The workspace owns it and resets it when settings change; the
	// http.fresh_connections setting leaves it unused. Nil: every send starts cold.
	SendPool *httpx.Pool
}

// Observers combines observers into one for Deps.Observe, calling each in
// order; nil entries are skipped. It returns nil when there is none, so a
// run with no observer pays nothing per event.
func Observers(fns ...func(Event)) func(Event) {
	var live []func(Event)
	for _, f := range fns {
		if f != nil {
			live = append(live, f)
		}
	}
	switch len(live) {
	case 0:
		return nil
	case 1:
		return live[0]
	}
	return func(ev Event) {
		for _, f := range live {
			f(ev)
		}
	}
}

// SendResult is a finished send. Everything in it is masked.
type SendResult struct {
	RunID  string
	Seed   uint64
	Status Status
	Record *Record        // nil when nothing was sent
	Vars   map[string]any // variables set by hooks
	Diags  diag.List
	Saved  []string // files written (saved responses)
	// Checks are what each of the request's assert lines said (passed, failed or error), in order. A check the send
	// never reached (it failed before the response, a pre-hook stopped it) is not here.
	Checks []CheckEval
	// Err is a system failure that did not stop the send (saving a
	// response or the cookie jar failed).
	Err error
}

const eventBuffer = 64

// Send is a send in progress.
//
// Goroutine ownership: StartSend starts one goroutine that runs the send.
// It closes Events after the last event (RunFinished or RunCancelled) and
// then completes Wait. Events must be read: a full buffer blocks the run.
type Send struct {
	events chan Event
	done   chan struct{}
	result SendResult
}

// StartSend starts sending in.Request. Cancelling ctx aborts the request in
// flight; nothing is saved then.
func StartSend(ctx context.Context, d Deps, in SendInput) *Send {
	s := &Send{events: make(chan Event, eventBuffer), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		defer close(s.events)
		s.result = newRunner(d, in, s.events).run(ctx)
		if d.OnSend != nil {
			d.OnSend(s.result)
		}
	}()
	return s
}

// Events streams the send's events; it is closed when the send ends.
func (s *Send) Events() <-chan Event { return s.events }

// Wait blocks until the send has ended and returns its result.
func (s *Send) Wait() SendResult {
	<-s.done
	return s.result
}
