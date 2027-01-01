// SPDX-License-Identifier: AGPL-3.0-or-later

// Package uidev is a made-up workspace with a backend that answers without a network, a disk or a vault: what the
// UI-development server (cmd/uidev) serves the front end from.
//
// Before: the front end could be seen only through the full Go app over a real workspace, so a change to a screen
// needed a build, a workspace with the right requests in it, and a server to send them to. This backend is the fake
// the view-model tests already use (vmtest), seeded with a few requests, a flow with a failing step, a flow of 300
// steps and two environments, and with sends and runs that answer with canned results at a visible pace.
//
// Nothing here is saved: edits live in memory until the process ends.
package uidev

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Flow ids of the fixture, for the tests and for anyone looking for the 300-step flow.
const (
	FlowCheckout model.ID = "F-checkout"
	FlowSoak     model.ID = "F-soak"
	// FailingStep is the step of the checkout flow that fails.
	FailingStep = "pay"
	// SoakSteps is how many steps the long flow has.
	SoakSteps = 300
)

// Backend is the fake backend with canned sends and runs.
type Backend struct {
	*vmtest.Backend
	// Pace is the pause before each event of a run or a send; 0 means 120 ms for the checkout flow and 8 ms for the
	// long one. Tests set it to a nanosecond.
	Pace time.Duration

	ledger    []flowi.LedgerEntry // what the made-up runs left behind; CleanUp empties it as the library would
	sandbox   importSandbox       // the real importers' collection, see import.go
	notebooks notebookBox         // the real library's notebooks over the example collection, see notebooks.go

	varsMu sync.Mutex
	vars   []model.KeyValue // the collection variables the page edits; nothing is saved to disk

	connMu sync.Mutex
	conns  []model.Connection // the workspace's connections; nothing is saved to disk

	descMu  sync.Mutex
	removed map[string]bool // the made-up descriptions the page has removed; nothing is deleted from disk

	rulesMu sync.Mutex
	rules   map[string]string // the spec rule levels the screen has chosen, by rule; nothing is saved to disk

	why whyFailed // what the made-up servers of the Why it failed collection remember

	desk orderDesk // the made-up order desk behind "Create an order": an answer that differs from send to send
}

// specRules are the spec linter's rules as the page lists them: the real names, with their defaults.
func specRules() []flowi.SpecRule {
	return []flowi.SpecRule{
		{Name: "info-description", About: "The description says what the API is for.", Default: "warning"},
		{Name: "operation-description", About: "Every operation (or method, or channel operation) has a summary or a description.", Default: "warning"},
		{Name: "operation-id", About: "Every operation has an operationId (OpenAPI, Swagger, AsyncAPI 2).", Default: "warning"},
		{Name: "operation-tags", About: "Every operation has a tag.", Default: "note"},
		{Name: "operation-security", About: "Every operation has a security requirement, or says it is public with security: [].", Default: "warning"},
		{Name: "success-response", About: "Every operation documents a 2xx response.", Default: "warning"},
		{Name: "unused-component", About: "Every component is referred to somewhere.", Default: "warning"},
		{Name: "server-encrypted", About: "Servers are encrypted (https, wss, mqtts, amqps…); plain ones are for this machine only.", Default: "warning"},
		{Name: "path-case", About: "Path segments are lowercase.", Default: "off"},
	}
}

// SpecLintRules lists the rules with the levels chosen so far in this session.
func (b *Backend) SpecLintRules(model.ID) ([]flowi.SpecRule, error) {
	b.rulesMu.Lock()
	defer b.rulesMu.Unlock()
	out := specRules()
	for i, r := range out {
		out[i].Level = r.Default
		if l, ok := b.rules[r.Name]; ok {
			out[i].Level, out[i].Chosen = l, true
		}
	}
	return out, nil
}

// SetSpecLintRule keeps a choice in memory; "" forgets it.
func (b *Backend) SetSpecLintRule(_ model.ID, rule, level string) error {
	b.rulesMu.Lock()
	defer b.rulesMu.Unlock()
	if b.rules == nil {
		b.rules = map[string]string{}
	}
	if level == "" {
		delete(b.rules, rule)
	} else {
		b.rules[rule] = level
	}
	return nil
}

// New returns a backend over the fixture workspace.
func New() *Backend {
	b := &vmtest.Backend{Cols: append(append([]model.Collection{Collection()}, sidebarCollections()...), whyFailedCollection()), Name: "UI development"}
	b.DraftIDs = map[model.ID]bool{vmtest.ScratchID: true}
	// A flow authentication, so its form and "Try it" can be looked at: the sign-in flow and what trying it finds.
	b.Cols[0].Flows = append(b.Cols[0].Flows, model.Flow{Meta: model.Meta{ID: "01JUIDEVFLOWAUTH000000001", Name: "Sign in"}, Path: "auth/sign-in"})
	b.Cols[0].Auths = append(b.Cols[0].Auths, model.NamedAuth{Meta: model.Meta{ID: "01JUIDEVFLOWAUTH000000002", Name: "session", Description: "Signs in by running a flow"},
		Auth: model.Auth{Type: model.AuthFlow, Params: []model.KeyValue{{Key: "flow", Value: "auth/sign-in"}, {Key: "value", Value: "Bearer {{outputs.token}}"}, {Key: "expires", Value: "{{outputs.expires_in}}"}}}})
	// One whose secret has no value, and one that has not been tested, so each status can be looked at.
	b.Cols[0].Auths = append(b.Cols[0].Auths,
		model.NamedAuth{Meta: model.Meta{ID: "01JUIDEVKEYAUTH0000000003", Name: "partner-api"}, Auth: model.Auth{Type: model.AuthAPIKey, Params: []model.KeyValue{{Key: "name", Value: "X-Api-Key"}, {Key: "value", Value: "{{secret.api_key}}"}}}},
		model.NamedAuth{Meta: model.Meta{ID: "01JUIDEVOAUTHAUTH00000004", Name: "billing"}, Auth: model.Auth{Type: model.AuthOAuth2, Params: []model.KeyValue{{Key: "grant", Value: "client_credentials"}, {Key: "token_url", Value: "https://auth.example.com/token"}, {Key: "client_id", Value: "shop"}}}})
	b.FlowTrial = engine.FlowAuthTrial{OK: true, Proof: engine.ProofSignedIn, Took: 420 * time.Millisecond, Expires: time.Now().Add(59 * time.Minute), Detail: "signed in",
		Items: []engine.FlowAuthItem{{Where: "header", Name: "Authorization", Value: "Bearer ••••"}}}
	// Values that other requests keep (extract rows with a keep setting), so the address bar, the suggestions and the
	// Variables tab's saved values can be looked at.
	b.KeptList = []flowi.KeptName{{Name: "example_id", Scope: model.KeepCollection, Source: "orders/create-an-order.yaml"}}
	b.SavedList = []flowi.SavedValue{{Name: "example_id", Scope: model.KeepCollection, Value: "ex-7f3a"}, {Name: "page", Scope: model.KeepGlobal, Value: 3}}
	// A folder of its own for what the sidebar keeps (stars, recent), so a star can be tried without a notice that it
	// could not be saved. Gone with the temporary folder: nothing of the person's is touched.
	if dir, err := os.MkdirTemp("", "flowi-uidev-session-"); err == nil {
		b.Session = dir
	}
	b.Diags = sidebarProblems()
	// staging's secret holds a value; the payments secrets do not, so the sidebar's Environments show an issue to read.
	b.SecretList, b.Uses = madeUpSecrets()
	b.Values = map[string]any{"defaults.environment": "staging"}
	b.Check.Coverage = madeUpCoverage()
	b.FlowWritesOf = []flowi.FlowWrite{{Step: "create", Request: "orders/create", What: "POST"}, {Step: FailingStep, Request: "orders/pay", What: "POST"}}
	b.Check.Exports, b.Check.Exported = madeUpExports()
	b.EnvGroups = []string{"data jobs"} // a group made on its own, with no environment in it yet
	// Saved runs, newest first, so the Runs tab has a list to compare, step through and clear.
	started := time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
	b.RunDetails = map[string]flowi.RunDetail{}
	b.RunStepList = map[string]flowi.RunSteps{}
	for i, status := range []string{"passed", "passed", "failed"} {
		id := fmt.Sprintf("RUN%d", i+1)
		payCode := 200
		if status == "failed" {
			payCode = 500
		}
		ms := time.Millisecond
		b.RunStepList[id] = flowi.RunSteps{ID: id, Status: status, Steps: []flowi.RunStep{
			{ID: "login", Status: "passed", Instances: 1, Code: 200, Start: 0, End: 220 * ms},
			{ID: "create", Status: "passed", Instances: 1, Code: 201, Start: 230 * ms, End: 610 * ms},
			{ID: "wait", Status: "passed", Instances: 1, Start: 620 * ms, End: 1620 * ms},
			{ID: FailingStep, Status: status, Instances: 1, Code: payCode, Start: 1630 * ms, End: 1900 * ms},
		}}
		b.RunDetails[id] = madeUpRunDetail(id, status)
		b.RunList = append([]flowi.RunSummary{{ID: id, Env: "staging", Status: status, Started: started.Add(time.Duration(i) * time.Hour), Duration: 1500 * time.Millisecond,
			Nodes: []flowi.RunNodeSummary{{ID: "login", Type: "request", Status: "passed", Duration: 200 * time.Millisecond}, {ID: FailingStep, Type: "request", Status: status, Duration: 300 * time.Millisecond}}}}, b.RunList...)
	}
	madeUpExamples(b)
	madeUpSchedules(b) // four schedules in four states, for Home's "Needs you" and the Schedules rows
	b.Trash = madeUpTrash(time.Now())
	return &Backend{Backend: b, vars: madeUpVariables(), ledger: madeUpLedger()}
}

// madeUpSecrets is a few secrets across the environments, some with no value, and what reads them.
func madeUpSecrets() ([]flowi.SecretInfo, map[string][]flowi.SecretUse) {
	s := func(env, name string, set bool) flowi.SecretInfo {
		return flowi.SecretInfo{Environment: env, Name: name, Set: set}
	}
	use := func(kind, name string) flowi.SecretUse {
		return flowi.SecretUse{Kind: kind, Name: name, Collection: "C-demo"}
	}
	return []flowi.SecretInfo{
		s("local", "password", true), s("local", "api_key", true), s("local", "db_password", true),
		s("staging", "password", true), s("staging", "api_key", false), s("staging", "slack_hook", true),
		s("payments-staging", "password", false), s("payments-staging", "slack_hook", true), s("payments-staging", "db_password", true),
	}, map[string][]flowi.SecretUse{
		"password":    {use(flowi.UseRequest, "auth/login"), use(flowi.UseFlow, "checkout")},
		"api_key":     {use(flowi.UseAuth, "partner-api")},
		"slack_hook":  {use(flowi.UseAuth, "team-chat")},
		"db_password": {use(flowi.UseRequest, "Order totals")},
	}
}

// madeUpTrash is four deleted things, two from today and two older, one of them about to be deleted for good.
func madeUpTrash(now time.Time) []flowi.TrashedItem {
	item := func(id, kind, name, path string, days int) flowi.TrashedItem {
		return flowi.TrashedItem{ID: id, Kind: kind, Name: name, Path: path, Collection: "C-demo", CollectionName: "Demo shop", TrashedAt: now.AddDate(0, 0, -days)}
	}
	legacy := item("T3", flowi.TrashFolder, "legacy", "legacy", 18)
	legacy.Files = []string{"requests/legacy/_folder.yaml", "requests/legacy/a.yaml", "requests/legacy/b.yaml", "requests/legacy/c.yaml", "requests/legacy/d.yaml"}
	return []flowi.TrashedItem{
		item("T1", flowi.TrashRequest, "Create a refund", "orders/create-a-refund", 0),
		item("T2", flowi.TrashFlow, "nightly cleanup", "nightly-cleanup", 0),
		legacy,
		item("T4", flowi.TrashNotebook, "release notes", "release-notes", 27),
	}
}

// Collection is the fixture: a shop with a login, an order and a health request, two environments, a checkout flow
// whose last step fails and a flow of SoakSteps steps.
func Collection() model.Collection {
	get := func(id, path, name, method, url string, body *model.Body) model.Request {
		v := model.RequestVersion{Label: "1", Method: method, URL: url}
		if body != nil {
			v.Body = *body
		}
		return model.Request{Meta: model.Meta{ID: model.ID(id), Name: name}, Path: path, File: "/demo/requests/" + path + ".req.yaml", Versions: []model.RequestVersion{v}}
	}
	login := get("R-login", "auth/login", "Login", "POST", "{{env.base_url}}/login", &model.Body{JSON: `{"email": "ada@example.com", "password": "{{env.password}}"}`})
	login.Versions[0].Extract = []model.Extraction{{Name: "token", From: "body", Path: "$.token"}}
	login.Versions[0].Assert = []string{"status == 200"}
	orders := get("R-orders", "orders/list", "List orders", "GET", "{{env.base_url}}/orders?page={{page}}", nil)
	create := get("R-create", "orders/create", "Create an order", "POST", "{{env.base_url}}/orders", &model.Body{JSON: `{"sku": "A-100", "quantity": 2}`})
	// Hooks to look at: one from the folder (every order request runs it first) and one of its own, after the response.
	create.Hooks = model.Hooks{Post: []model.HookStep{{Inline: []model.Node{{ID: "note", Name: "Note the order id", Type: "log", Params: []model.Field{{Key: "value", Value: "{{order_id}}"}}}}}}}
	pay := get("R-pay", "orders/pay", "Pay for an order", "POST", "{{env.base_url}}/orders/{{order_id}}/pay", &model.Body{JSON: `{"card": "tok_visa"}`})
	health := get("R-health", "health", "Health", "GET", "{{env.base_url}}/health", nil)
	cancel := get("R-cancel", "orders/cancel", "Cancel an order", "DELETE", "{{env.base_url}}/orders/{{order_id}}", nil)

	// Development status and tags, so the sidebar, the editors and the search have something to show: a status of its
	// own, one a folder gives (orders/ is in development, Pay overrides it), a status of the collection's own
	// ("needs-design") and a status the collection does not have, which is a diagnostic.
	login.Status, login.Tags = "production", []string{"smoke", "auth"}
	create.Tags = []string{"smoke"}
	orders.Status = "blocked" // not one of the collection's statuses
	pay.Status, pay.Tags = "review", []string{"payments"}
	health.Status, health.Tags = "needs-design", []string{"smoke", "ops"}

	call := func(id, path string) *model.RequestCall {
		return &model.RequestCall{Request: model.Ref{ID: model.ID(id), Path: path}}
	}
	checkout := model.Flow{Meta: model.Meta{ID: FlowCheckout, Name: "Checkout"}, Path: "checkout", File: "/demo/flows/checkout.arazzo.yaml", Nodes: []model.Node{
		{ID: "login", Type: "request", Request: call("R-login", "auth/login")},
		{ID: "create", Type: "request", Request: call("R-create", "orders/create")},
		{ID: "wait", Type: "delay", Params: []model.Field{{Key: "duration", Value: "1s"}}},
		{ID: FailingStep, Type: "request", Request: call("R-pay", "orders/pay")},
		{ID: "done", Type: "log", Params: []model.Field{{Key: "value", Value: "order paid"}}},
		{ID: "tell", Name: "Page on-call", Type: "report", Params: []model.Field{{Key: "destination", Value: "on-call"}, {Key: "send_when", Value: "failed"}}},
	}}
	checkout.Status, checkout.Tags = "testing", []string{"smoke", "payments"}
	soak := model.Flow{Meta: model.Meta{ID: FlowSoak, Name: "Soak: 300 steps"}, Path: "soak", File: "/demo/flows/soak.arazzo.yaml"}
	for i := 0; i < SoakSteps; i++ {
		id := fmt.Sprintf("step%03d", i+1)
		if i%3 == 0 {
			soak.Nodes = append(soak.Nodes, model.Node{ID: id, Type: "request", Request: call("R-health", "health")})
		} else {
			soak.Nodes = append(soak.Nodes, model.Node{ID: id, Type: "log", Params: []model.Field{{Key: "value", Value: "step " + id}}})
		}
	}

	return model.Collection{
		Root: "/demo",
		// Hook blueprints to add from a request's Hooks section.
		Blueprints: []model.Blueprint{
			{Meta: model.Meta{ID: "B-log", Name: "Log the response"}, Path: "hooks/log-response", Phase: "post", Body: model.Flow{Nodes: []model.Node{{ID: "log", Name: "Log the response", Type: "log", Params: []model.Field{{Key: "value", Value: "{{response.status}}"}}}}}},
			{Meta: model.Meta{ID: "B-wait", Name: "Pause before sending"}, Path: "hooks/pause", Phase: "pre", Body: model.Flow{Nodes: []model.Node{{ID: "pause", Name: "Pause", Type: "delay", Params: []model.Field{{Key: "duration", Value: "300ms"}}}}}},
		},
		Manifest: model.Manifest{Meta: model.Meta{ID: "C-demo", Name: "Demo shop", Description: "The shop API: log in, order, pay."}, Variables: madeUpVariables(), Destinations: madeUpDestinations(), File: "/demo/flowi.yaml", Statuses: []model.Status{{Name: "needs-design", Color: "purple", Icon: "bookmark"}}},
		Folders:  []model.Folder{{Dir: "requests/orders", Status: "in-development", Tags: []string{"orders"}, File: "/demo/requests/orders/_folder.yaml", Hooks: model.Hooks{Pre: []model.HookStep{{Inline: []model.Node{{ID: "desk", Name: "Wait for the order desk", Type: "delay", Params: []model.Field{{Key: "duration", Value: "200ms"}}}}}}}}},
		Environments: []model.Environment{
			{Meta: model.Meta{Name: "staging"}, File: "/demo/environments/staging.yaml", Vars: []model.EnvVar{{Name: "base_url", Value: "https://staging.shop.example"}, {Name: "password", Secret: true}, {Name: "retries", Value: "3"}, {Name: "region", Value: "eu"}}},
			{Meta: model.Meta{Name: "local"}, File: "/demo/environments/local.yaml", Vars: []model.EnvVar{{Name: "base_url", Value: "http://localhost:8080"}, {Name: "retries", Value: "3", Kind: model.VarNumber}, {Name: "region", Value: "eu"}}},
			// A second set of environments, for the services that take payments: the group Compare and Manage environments sort by.
			{Meta: model.Meta{Name: "payments-staging"}, File: "/demo/environments/payments-staging.yaml", Groups: []string{"checkout", "payments"}, Colour: "blue", Vars: []model.EnvVar{{Name: "timeout", Value: "30", Kind: model.VarNumber}, {Name: "mode", Value: "fast"}, {Name: "api_key", Secret: true}}},
			{Meta: model.Meta{Name: "payments-prod"}, File: "/demo/environments/payments-prod.yaml", Groups: []string{"payments"}, Colour: "red", Protected: true, Extends: "payments-staging", Vars: []model.EnvVar{{Name: "timeout", Value: "30"}, {Name: "api_key", Secret: true}}},
		},
		Requests: []model.Request{login, orders, create, pay, health, cancel},
		Flows:    []model.Flow{checkout, soak},
	}
}

// VariableReads reads the made-up collections' templates the way the library does, so the Variables tab has names.
func (b *Backend) VariableReads(collection model.ID) ([]flowi.VariableRead, error) {
	for _, c := range b.Collections() {
		if c.Manifest.ID == collection {
			return flowi.VariableReadsOf(c), nil
		}
	}
	return nil, nil
}

// FlowSource writes a flow as the code view shows it, one block for each step, so the view has steps to put a note above
// (the fake's own text is only a count). It is not the real encoding: a step is its id, its type and the request it calls.
func (b *Backend) FlowSource(t flowi.FlowTarget, f model.Flow) (flowi.FlowText, error) {
	text, err := b.Backend.FlowSource(t, f)
	if err != nil {
		return text, err
	}
	var out strings.Builder
	out.WriteString("nodes:\n")
	for _, n := range f.Nodes {
		fmt.Fprintf(&out, "  - id: %s\n    type: %s\n", n.ID, n.Type)
		if n.Request != nil {
			fmt.Fprintf(&out, "    request:\n      id: %s\n      path: %s\n", n.Request.Request.ID, n.Request.Request.Path)
		}
	}
	text.Flow = out.String()
	return text, nil
}

// pace is the pause before each event of a run of the flow.
func (b *Backend) pace(flow model.ID) time.Duration {
	switch {
	case b.Pace != 0:
		return b.Pace
	case flow == FlowSoak:
		return 8 * time.Millisecond
	}
	return 120 * time.Millisecond
}

// Send answers with the canned response of the request: 200 with a body, 404 for the order that does not exist.
func (b *Backend) Send(_ context.Context, t flowi.RequestTarget, _ flowi.SendOptions) (vm.Sending, error) {
	rec, status := responseOf(t.Request)
	if t.Request == "R-create" {
		rec, status = b.desk.answer(rec)
		rec.Request = madeUpOrder(rec.Request)
		rec.Body.RawSize, rec.Body.Encoding = rec.Body.Size/3, "gzip" // it came compressed
	}
	rec.Version = "1"
	rec.At = time.Now()
	result := engine.SendResult{RunID: "ui-dev", Status: status, Record: &rec, Seed: 1}
	if isWhyFailed(t.Request) {
		rec, result.Status, result.Diags = b.whyFailedAnswer(t)
		result.Record = &rec
	}
	if t.Request == "M-gql" { // a GraphQL server answers 200 with the failure in the body: the step fails all the same
		result.Status = engine.StatusFailed
		result.Diags = diag.List{diag.New(diag.CodeRunGraphQLError, diag.Location{}, map[string]string{"request": "graphql/get-user", "count": "1 error(s)", "detail": `Cannot query field "broken" on type "Query".`})}
	}
	events := []engine.Event{engine.RequestSent{RequestID: string(t.Request), Method: rec.Request.Method, URL: rec.Request.URL, Attempt: 1}}
	for _, p := range []string{"dns", "connect", "tls", "waiting", "receiving"} { // what the transport reports while a real send runs
		events = append(events, engine.RequestPhase{RequestID: string(t.Request), Attempt: 1, Phase: p})
	}
	events = append(events,
		engine.ResponseReceived{RequestID: string(t.Request), Status: rec.Status, Duration: rec.Timings.Total, Attempt: 1},
	)
	return &pacedSend{events: events, result: result, pause: b.pace("")}, nil
}

// TestConnection answers every kind with a canned verdict, so each way the Test button's result looks can be seen: an
// HTTP request that is refused, a file that reads, and anything else connecting.
func (b *Backend) TestConnection(_ context.Context, _ flowi.RequestTarget, v model.RequestVersion, _ flowi.SendOptions) (engine.Probe, error) {
	took := 42 * time.Millisecond
	switch {
	case v.File != nil:
		return engine.Probe{Status: engine.ProbeOK, Target: v.File.Path, Took: took, Detail: "the file exists and reads as CSV: 1 table (people), 3 rows"}, nil
	case v.GRPC != nil:
		return engine.Probe{Status: engine.ProbeOK, Target: v.GRPC.Server, Took: took, Detail: "connected to the server"}, nil
	case v.Async != nil || v.Dataset != nil:
		return engine.Probe{Status: engine.ProbeOK, Target: "broker", Took: took, Detail: "connected and signed in"}, nil
	case strings.Contains(strings.ToLower(v.URL), "orders"):
		return engine.Probe{Status: engine.ProbeFailed, Target: v.URL, Took: took, Detail: "401 Unauthorized: check the authentication"}, nil
	}
	return engine.Probe{Status: engine.ProbeOK, Target: v.URL, Took: took, Detail: "200 OK"}, nil
}

// RunFlow plays the canned run of the flow: every step passes, except the checkout's FailingStep, and the steps
// after a failed one do not run.
func (b *Backend) RunFlow(_ context.Context, t flowi.FlowTarget, o flowi.RunOptions) (vm.Running, error) {
	var flow model.Flow
	for _, f := range b.Collections()[0].Flows {
		if f.ID == t.Flow {
			flow = f
		}
	}
	events, result := runOf(flow, o.Env)
	return &pacedRun{events: events, result: result, pause: b.pace(t.Flow)}, nil
}

// responseOf is the canned record of a request.
func responseOf(id model.ID) (engine.Record, engine.Status) {
	rec := engine.Record{
		RequestID: id, Status: 200, Proto: "HTTP/2.0",
		Request: engine.SentRequest{Method: "GET", URL: "https://staging.shop.example/health"},
		Header:  []engine.Header{{Name: "Content-Type", Value: "application/json"}, {Name: "X-Request-Id", Value: "9f2c1b"}},
		Body:    engine.Body{JSON: map[string]any{"ok": true}, ContentType: "application/json", Size: 12},
		Timings: engine.Timings{TTFB: 38 * time.Millisecond, Total: 52 * time.Millisecond},
	}
	switch id {
	case "M-gqlsub": // a subscription is a stream: the subscribe message and the events that came back
		at := time.Now()
		rec.Kind, rec.Proto, rec.Outcome = engine.KindAsync, model.ProtocolGraphQLWS, engine.OutcomeOK
		rec.Status = 0
		rec.Request = engine.SentRequest{Method: "GQL", URL: "https://staging.shop.example/graphql"}
		rec.Messages = []engine.RecordMessage{
			{Direction: "sent", At: at, Type: "subscribe", Body: engine.Body{Text: `{"query":"subscription Ticks { tick }","operationName":"Ticks"}`, Size: 58}},
			{Direction: "received", At: at, Type: "next", Body: engine.Body{Text: `{"data":{"tick":{"n":1}}}`, ContentType: "application/json", JSON: map[string]any{"data": map[string]any{"tick": map[string]any{"n": 1}}}, Size: 25}},
			{Direction: "received", At: at, Type: "next", Body: engine.Body{Text: `{"data":{"tick":{"n":2}}}`, ContentType: "application/json", JSON: map[string]any{"data": map[string]any{"tick": map[string]any{"n": 2}}}, Size: 25}},
			{Direction: "received", At: at, Type: "next", Body: engine.Body{Text: `{"data":{"tick":{"n":3}}}`, ContentType: "application/json", JSON: map[string]any{"data": map[string]any{"tick": map[string]any{"n": 3}}}, Size: 25}},
		}
		rec.Body = rec.Messages[1].Body
	case "M-gql":
		rec.Request = engine.SentRequest{Method: "POST", URL: "https://staging.shop.example/graphql"}
		rec.Body = engine.Body{JSON: map[string]any{"errors": []any{map[string]any{"message": `Cannot query field "broken" on type "Query".`}}}, ContentType: "application/graphql-response+json", Size: 80}
	case "R-login":
		rec.Request = engine.SentRequest{Method: "POST", URL: "https://staging.shop.example/login"}
		rec.Body = engine.Body{JSON: map[string]any{"token": "demo-token", "expires_in": 3600}, ContentType: "application/json", Size: 44}
		rec.Outputs = map[string]any{"token": "demo-token"} // what its extraction takes
	case "R-orders":
		rec.Request.URL = "https://staging.shop.example/orders"
		rec.Body = engine.Body{JSON: map[string]any{"items": []any{map[string]any{"id": "o-1", "total": 19.9}, map[string]any{"id": "o-2", "total": 4.5}}, "next": nil}, ContentType: "application/json", Size: 96}
	case "M-grpc": // a call over TLS that the server answers with a status
		rec.Status, rec.Kind, rec.Proto, rec.Outcome = 0, engine.KindGRPC, "grpc", engine.OutcomeOK
		rec.Request = engine.SentRequest{Method: model.ProtocolVerbGRPC, URL: "grpcs://orders.shop.example:443/example.ExampleService/GetExample"}
		rec.GRPCCode, rec.GRPCMessage = "OK", ""
		rec.Timings = engine.Timings{Connect: 31 * time.Millisecond, TLS: 22 * time.Millisecond, Total: 96 * time.Millisecond}
		rec.Network = madeUpNetwork()
		rec.Network.Wrote, rec.Network.TLS.ServerName = 0, "orders.shop.example"
		at := time.Now()
		rec.Messages = []engine.RecordMessage{
			{Direction: "sent", At: at, Body: engine.Body{Text: `{"id":"o-3"}`, Size: 12}},
			{Direction: "received", At: at.Add(40 * time.Millisecond), Body: engine.Body{Text: `{"id":"o-3","total":39.8}`, ContentType: "application/json", JSON: map[string]any{"id": "o-3", "total": 39.8}, Size: 25}},
		}
		rec.Body = rec.Messages[1].Body
	case "M-mqtt":
		at := time.Now()
		rec.Status, rec.Kind, rec.Proto, rec.Outcome = 0, engine.KindAsync, model.ProtocolMQTT, engine.OutcomeTimeout
		rec.Request = engine.SentRequest{Method: "MQTT", URL: "mqtt://broker:1883/sensors/temp"}
		rec.Timings = engine.Timings{Connect: 14 * time.Millisecond, Total: 5 * time.Second}
		rec.Network = &engine.Network{Remote: "198.51.100.5:1883", Local: "192.0.2.15:47212"}
		rec.Messages = []engine.RecordMessage{
			{Direction: "received", At: at, Body: engine.Body{Text: `{"c":21.4}`, Size: 10}},
			{Direction: "received", At: at.Add(2 * time.Second), Body: engine.Body{Text: `{"c":21.6}`, Size: 10}},
		}
		rec.Body = rec.Messages[0].Body
	case "M-pg":
		rec.Status, rec.Kind, rec.Proto, rec.Outcome = 0, engine.KindDataset, "postgres", engine.OutcomeOK
		rec.Request = engine.SentRequest{Method: "POSTGRES", URL: "postgres://app:••••••@db.example:5432/shop"}
		rec.Timings = engine.Timings{Total: 14 * time.Millisecond}
		rec.Network = madeUpNetwork()
		rec.Network.Remote, rec.Network.TLS.ALPN, rec.Network.TLS.ServerName = "198.51.100.9:5432", "", "db.example"
		rows := []any{map[string]any{"id": 1, "total": 120}, map[string]any{"id": 2, "total": 340}}
		rec.Body = engine.Body{JSON: map[string]any{"columns": []any{"id", "total"}, "rows": rows, "row_count": 2, "truncated": false}, Size: 90}
	case "R-create":
		rec.Network = madeUpNetwork()
		rec.Status = 201
		rec.Timings = engine.Timings{DNS: 9 * time.Millisecond, Connect: 18 * time.Millisecond, TLS: 34 * time.Millisecond, TTFB: 182 * time.Millisecond, Total: 197 * time.Millisecond}
		rec.Network.Wrote = 62 * time.Millisecond
		rec.Body.RawSize, rec.Body.Encoding = 24, "gzip"
		rec.Request = engine.SentRequest{Method: "POST", URL: "https://staging.shop.example/orders"}
		rec.Body = engine.Body{JSON: map[string]any{"id": "o-3", "total": 39.8}, ContentType: "application/json", Size: 30}
	case "R-pay":
		rec.Status = 402
		rec.Request = engine.SentRequest{Method: "POST", URL: "https://staging.shop.example/orders/o-3/pay"}
		rec.Body = engine.Body{JSON: map[string]any{"error": "card_declined", "message": "Your card was declined."}, ContentType: "application/json", Size: 64}
	}
	status := engine.StatusPassed
	if rec.Status >= 400 {
		status = engine.StatusFailed
	}
	return rec, status
}

// runOf is the events and the result of a run of flow: its steps in order, the failing one failed, the rest skipped.
func runOf(flow model.Flow, env string) ([]engine.Event, engine.RunResult) {
	// The id of the failed saved run: a run made here is kept as that run, so the run inspector can read it.
	const runID = "RUN3"
	at := time.Now()
	events := []engine.Event{engine.RunStarted{RunID: runID, Kind: "flow", FlowID: string(flow.ID), FlowPath: flow.Path, Env: env, At: at}}
	status := engine.StatusPassed
	for _, n := range flow.Nodes {
		if status != engine.StatusPassed {
			events = append(events, engine.NodeFinished{RunID: runID, Path: n.ID, Node: n.ID, Type: string(n.Type), Status: engine.StatusSkipped})
			continue
		}
		events = append(events, engine.NodeStarted{RunID: runID, Path: n.ID, Node: n.ID, Type: string(n.Type), At: at})
		done := engine.NodeFinished{RunID: runID, Path: n.ID, Node: n.ID, Type: string(n.Type), Status: engine.StatusPassed, Duration: 40 * time.Millisecond}
		if n.Request != nil {
			rec, st := responseOf(n.Request.Request.ID)
			rec.RunID, rec.At = runID, at
			events = append(events, engine.RecordCaptured{RunID: runID, Path: n.ID, Node: n.ID, Record: rec})
			done.Outputs = map[string]any{"status": rec.Status}
			if st != engine.StatusPassed {
				done.Status = engine.StatusFailed
			}
		}
		if done.Status == engine.StatusFailed {
			status = engine.StatusFailed
		}
		events = append(events, done)
	}
	events = append(events, engine.RunFinished{RunID: runID, Status: status, Duration: time.Since(at)})
	return events, engine.RunResult{RunID: runID, Status: status, Seed: 1}
}

// pacedRun replays events one at a time, so the canvas shows the steps going.
type pacedRun struct {
	events []engine.Event
	result engine.RunResult
	pause  time.Duration
}

func (r *pacedRun) Events() <-chan engine.Event { return paced(r.events, r.pause) }
func (r *pacedRun) Wait() engine.RunResult      { return r.result }

type pacedSend struct {
	events []engine.Event
	result engine.SendResult
	pause  time.Duration
}

func (s *pacedSend) Events() <-chan engine.Event { return paced(s.events, s.pause) }
func (s *pacedSend) Wait() engine.SendResult     { return s.result }

func paced(events []engine.Event, pause time.Duration) <-chan engine.Event {
	ch := make(chan engine.Event, 1)
	go func() {
		defer close(ch)
		for _, e := range events {
			time.Sleep(pause)
			ch <- e
		}
	}()
	return ch
}

// madeUpOrder gives the "Create an order" send the headers and the body a real one has, so the Request sent tab has a
// table to filter and a body to read: nine headers (the credential masked, as the engine masks it) and a JSON body.
func madeUpOrder(req engine.SentRequest) engine.SentRequest {
	req.Header = []engine.Header{
		{Name: "Accept", Value: "application/json"},
		{Name: "Accept-Encoding", Value: "gzip, br"},
		{Name: "Authorization", Value: "Bearer ••••••"},
		{Name: "Content-Length", Value: "92"},
		{Name: "Content-Type", Value: "application/json"},
		{Name: "Idempotency-Key", Value: "7f3c2a10-5b1e-4c55-9d0a-0f2c8f6a41de"},
		{Name: "User-Agent", Value: "Flowi/dev"},
		{Name: "X-Request-Id", Value: "req-0042"},
		{Name: "X-Tenant", Value: "demo-shop"},
	}
	text := "{\"items\":[{\"sku\":\"A-100\",\"qty\":2}],\"currency\":\"EUR\",\"note\":\"leave at the door\"}"
	req.Body = &engine.Body{Text: text, ContentType: "application/json", Size: int64(len(text))}
	return req
}

// madeUpNetwork is the connection a send over TLS to the demo host had: where the name led, what the handshake agreed on
// and the chain the server showed, so the Network tab has something to lay out.
func madeUpNetwork() *engine.Network {
	now := time.Now()
	return &engine.Network{
		Host: "staging.shop.example", Addrs: []string{"203.0.113.40", "203.0.113.41", "2001:db8::40"}, Remote: "203.0.113.40:443", Local: "192.0.2.15:51822",
		Wrote: 41 * time.Millisecond,
		TLS: &engine.TLSRecord{Version: "TLS 1.3", Cipher: "TLS_AES_128_GCM_SHA256", ALPN: "h2", ServerName: "staging.shop.example", Verified: true, Chain: []engine.CertRecord{
			{Subject: "CN=*.shop.example", Issuer: "C=US, O=Example Trust, CN=Example CA R3", NotBefore: now.AddDate(0, 0, -9), NotAfter: now.AddDate(0, 0, 81), Key: "EC P-256", Signature: "ECDSA-SHA384", Names: []string{"*.shop.example", "shop.example"}},
			{Subject: "C=US, O=Example Trust, CN=Example CA R3", Issuer: "C=US, O=Example Trust, CN=Example Root", NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(3, 0, 0), Key: "EC P-384", Signature: "ECDSA-SHA384"},
			{Subject: "C=US, O=Example Trust, CN=Example Root", Issuer: "C=US, O=Example Trust, CN=Example Root", NotBefore: now.AddDate(-6, 0, 0), NotAfter: now.AddDate(9, 0, 0), Key: "EC P-384", Signature: "ECDSA-SHA384"},
		}},
	}
}
