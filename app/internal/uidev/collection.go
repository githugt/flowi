// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/schemainfer"
)

// What the collection page has to show beyond the shop's requests: variables to edit, kept descriptions with findings
// (an OpenAPI one, an AsyncAPI one and a .proto), who reads each operation, and a drift check that moves. All of it is
// made up and lives in memory, so the page can be looked at and its edits tried without a workspace.

// madeUpVariables are the collection variables the page starts with.
func madeUpVariables() []model.KeyValue {
	return []model.KeyValue{
		{Key: "base_url", Value: "https://shop.example", Description: "where the API lives"},
		{Key: "region", Value: "eu"},
		{Key: "retries", Value: "3", Description: "how many times a flaky call is retried"},
	}
}

// CollectionVariables are the variables the page edits, kept in memory.
func (b *Backend) CollectionVariables(model.ID) ([]model.KeyValue, error) {
	b.varsMu.Lock()
	defer b.varsMu.Unlock()
	return slices.Clone(b.vars), nil
}

// SetCollectionVariables replaces them, and the collection's manifest with them, so the page reads what was typed.
func (b *Backend) SetCollectionVariables(id model.ID, rows []model.KeyValue, _ flowi.SaveOptions) error {
	b.varsMu.Lock()
	b.vars = slices.Clone(rows)
	b.varsMu.Unlock()
	b.Mu.Lock()
	defer b.Mu.Unlock()
	for i := range b.Cols {
		if b.Cols[i].Manifest.ID == id {
			b.Cols[i].Manifest.Variables = slices.Clone(rows)
		}
	}
	return nil
}

// madeUpDescriptions are the descriptions the made-up collection kept, with how many requests each makes: the
// AsyncAPI one is left over from an import whose requests are gone, so the page has an orphan to show.
func madeUpDescriptions() []string {
	return []string{"descriptions/shop.openapi.yaml", "descriptions/orders.asyncapi.yaml", "protos/shop.proto"}
}

// DescriptionFiles are the descriptions the made-up collection kept, less the ones removed from the page.
func (b *Backend) DescriptionFiles(model.ID) []string {
	b.descMu.Lock()
	defer b.descMu.Unlock()
	var out []string
	for _, f := range madeUpDescriptions() {
		if !b.removed[f] {
			out = append(out, f)
		}
	}
	return out
}

// DescriptionRequests are the requests each made-up description makes.
func (b *Backend) DescriptionRequests(model.ID) map[string]int {
	return map[string]int{"descriptions/shop.openapi.yaml": 4, "descriptions/orders.asyncapi.yaml": 0}
}

// RemoveDescription takes a made-up description off the page, and out of what can be saved.
func (b *Backend) RemoveDescription(_ model.ID, file string) error {
	if !slices.Contains(madeUpDescriptions(), file) {
		return errors.New("the collection keeps no description with that file")
	}
	b.descMu.Lock()
	defer b.descMu.Unlock()
	if b.removed == nil {
		b.removed = map[string]bool{}
	}
	b.removed[file] = true
	return nil
}

// specFinding is a finding of the made-up descriptions: the rule it comes from, where, and what it says.
type specFinding struct {
	rule string
	code diag.Code
	file string
	path string
	line int
	args map[string]string
}

func madeUpFindings() []specFinding {
	api := "/demo/descriptions/shop.openapi.yaml"
	return []specFinding{
		{"info-description", diag.CodeSpecInfo, api, "$.info", 2, map[string]string{"spec": "shop"}},
		{"operation-description", diag.CodeSpecSummary, api, "$.paths./health.get", 14, map[string]string{"spec": "shop", "where": "GET /health"}},
		{"operation-tags", diag.CodeSpecTags, api, "$.paths./orders.post", 23, map[string]string{"spec": "shop", "where": "POST /orders"}},
		{"unused-component", diag.CodeSpecUnused, api, "$.components.schemas.Legacy", 61, map[string]string{"spec": "shop", "component": "schemas/Legacy"}},
		{"server-encrypted", diag.CodeSpecPlaintext, api, "$.servers[1]", 8, map[string]string{"spec": "shop", "server": "http://api.shop.example"}},
		{"operation-description", diag.CodeSpecSummary, "/demo/descriptions/orders.asyncapi.yaml", "$.channels.'orders/created'.publish", 9, map[string]string{"spec": "orders", "where": "PUBLISH orders/created"}},
		{"operation-description", diag.CodeSpecSummary, "/demo/protos/shop.proto", "", 8, map[string]string{"spec": "shop.proto", "where": "Orders.Cancel"}},
	}
}

// Validate is the fixture's problems with the made-up description findings added, at the levels the Rules editor chose.
// A note is no problem, so it is left out here, as in the real workspace.
func (b *Backend) Validate() diag.List {
	return b.WithoutIgnored(append(slices.Clone(b.Backend.Validate()), b.specFindings(false)...))
}

// LintSpecs is the made-up findings at the levels the Rules editor chose, notes included.
func (b *Backend) LintSpecs(model.ID) (diag.List, error) {
	return b.WithoutIgnored(b.specFindings(true)), nil
}

// specFindings turns the made-up findings into diagnostics at the level chosen for each rule, or its default.
func (b *Backend) specFindings(withNotes bool) diag.List {
	b.rulesMu.Lock()
	defer b.rulesMu.Unlock()
	defaults := map[string]string{}
	for _, r := range specRules() {
		defaults[r.Name] = r.Default
	}
	var out diag.List
	for _, f := range madeUpFindings() {
		level := defaults[f.rule]
		if l, ok := b.rules[f.rule]; ok {
			level = l
		}
		if level == "off" || (level == "note" && !withNotes) {
			continue
		}
		d := diag.New(f.code, diag.Location{File: f.file, Path: f.path, Pos: diag.Position{Line: f.line}}, f.args)
		switch level {
		case "error":
			d.Severity = diag.SeverityError
		case "note":
			d.Severity = diag.SeverityNote
		}
		out = append(out, d)
	}
	return out
}

// CollectionImpact is who reads each operation: login is read by two steps that fit; creating an order is read by the
// payment step, which wants a field the response no longer has; the order list is read by something it cannot judge.
func (b *Backend) CollectionImpact(model.ID) ([]analysis.Report, error) {
	report := func(request, source string, consumers ...analysis.Consumer) analysis.Report {
		rep := analysis.Report{CollectionID: "C-demo", Request: request, Versions: []analysis.VersionUsage{{Version: "1", Contract: analysis.ContractInfo{Source: source}, Consumers: consumers}}}
		for _, c := range consumers {
			if c.Status == analysis.Broken {
				rep.Status = analysis.Broken
			}
		}
		return rep
	}
	node := func(flow, id string, status analysis.Status, reads ...analysis.Read) analysis.Consumer {
		return analysis.Consumer{Kind: analysis.KindNode, Flow: flow, Node: id, Status: status, Reads: reads}
	}
	return []analysis.Report{
		report("auth/login", analysis.SourceExample, node("checkout", "create", analysis.Compatible), node("soak", "step001", analysis.Compatible)),
		report("orders/create", analysis.SourceResponse, node("checkout", FailingStep, analysis.Broken, analysis.Read{Target: "$.order.id", Status: analysis.Broken})),
		report("orders/list", "", node("soak", "step004", analysis.Unknown)),
	}, nil
}

// CheckDrift answers after a pause long enough to see the page wait: login's token changed type and a field is new;
// creating an order matches its schema; paying has none to compare with.
func (b *Backend) CheckDrift(_ context.Context, _ flowi.FlowTarget, _ flowi.DriftOptions) (flowi.DriftReport, error) {
	time.Sleep(700 * time.Millisecond)
	return flowi.DriftReport{Flow: "checkout", RunStatus: engine.StatusPassed, Requests: []flowi.RequestDrift{
		{Request: "auth/login", Version: "1", Status: 200, Differences: []schemainfer.Difference{
			{Path: "$.token", Kind: schemainfer.DriftChanged, Detail: "was string, is object"},
			{Path: "$.session", Kind: schemainfer.DriftNew, Detail: "a field the schema does not know"},
		}},
		{Request: "orders/create", Version: "1", Status: 201},
		{Request: "orders/pay", Version: "1", Status: 200, NoSchema: true},
	}}, nil
}

// CheckRequestDrift answers a request sent on its own after the same pause: its response has a field its schema does not
// know.
func (b *Backend) CheckRequestDrift(_ context.Context, t flowi.RequestTarget, _ flowi.SendOptions) (flowi.DriftReport, error) {
	time.Sleep(700 * time.Millisecond)
	path := string(t.Request)
	for _, c := range b.Collections() {
		for _, r := range c.Requests {
			if r.ID == t.Request {
				path = r.Path
			}
		}
	}
	return flowi.DriftReport{Flow: path, RunStatus: engine.StatusPassed, Requests: []flowi.RequestDrift{
		{Request: path, Version: "1", Status: 200, Differences: []schemainfer.Difference{{Path: "$.region", Kind: schemainfer.DriftNew, Detail: "a field the schema does not know"}}},
	}}, nil
}

// madeUpCoverage is what the page's State tab lists: the requests that came from a description, with what runs saw.
func madeUpCoverage() analysis.Coverage {
	return analysis.Coverage{Operations: []analysis.OperationCoverage{
		{Collection: "Demo shop", Request: "auth/login", Version: "1", Used: []string{"checkout", "soak"}, Statuses: []analysis.StatusSeen{{Status: 200, Seen: true}, {Status: 401}}},
		{Collection: "Demo shop", Request: "orders/create", Version: "1", Used: []string{"checkout"}, Statuses: []analysis.StatusSeen{{Status: 201, Seen: true}, {Status: 422}}, Unread: []string{"$.order.total"}},
		{Collection: "Demo shop", Request: "orders/list", Version: "1", Used: []string{"soak"}, Statuses: []analysis.StatusSeen{{Status: 200}}},
		{Collection: "Demo shop", Request: "orders/pay", Version: "1", Statuses: []analysis.StatusSeen{{Status: 200}, {Status: 402}}},
		{Collection: "Demo shop", Request: "orders/cancel", Version: "1", Statuses: []analysis.StatusSeen{{Status: 204}, {Status: 409}}},
		{Collection: "Demo shop", Request: "health", Version: "1", Statuses: []analysis.StatusSeen{{Status: 200}}},
	}}
}

// madeUpExports are the descriptions the page offers to save, with some text for each.
func madeUpExports() ([]flowi.ExportItem, map[string]string) {
	items := []flowi.ExportItem{
		{ID: flowi.ExportGenerated, Label: "The requests as Flowi sends them (OpenAPI)", File: "requests.openapi.yaml"},
		{ID: flowi.ExportGeneratedAsync, Label: "The message requests as Flowi sends them (AsyncAPI)", File: "requests.asyncapi.yaml"},
		{ID: "kept:shop.openapi.yaml", Label: "shop as it stands, with its overlays applied", File: "shop.openapi.yaml"},
		{ID: "kept:orders.asyncapi.yaml", Label: "orders as it stands, with its overlays applied", File: "orders.asyncapi.yaml"},
		{ID: flowi.ExportGraphQL, Label: "The GraphQL operations of the requests", File: "operations.graphql"},
		{ID: "proto:shop.proto", Label: "shop.proto as it is", File: "shop.proto"},
	}
	return items, map[string]string{
		flowi.ExportGenerated:       "openapi: 3.0.3\ninfo: {title: Demo shop, version: '1'}\npaths: {}\n",
		flowi.ExportGeneratedAsync:  "asyncapi: 3.0.0\ninfo: {title: Demo shop messages, version: '1'}\n",
		"kept:shop.openapi.yaml":    "openapi: 3.0.3\ninfo: {title: Shop, version: '1'}\npaths: {}\n",
		"kept:orders.asyncapi.yaml": "asyncapi: 3.0.0\ninfo: {title: Orders, version: '1'}\n",
		flowi.ExportGraphQL:         "# The GraphQL operations of Demo shop\n\n# orders/list\nquery Orders { orders { id } }\n",
		"proto:shop.proto":          "syntax = \"proto3\";\npackage shop;\n",
	}
}

// WorkspaceConnections are the connections of the workspace, kept in memory; it starts with one, so the screen has
// something to show.
func (b *Backend) WorkspaceConnections() []model.Connection {
	b.connMu.Lock()
	defer b.connMu.Unlock()
	if b.conns == nil {
		b.conns = []model.Connection{{Name: "local-db", Description: "The database on this machine", URL: "postgres://postgres@localhost:5432/shop"},
			{Name: "shop-api", URL: "{{env.base_url}}"}, {Name: "events", URL: "nats://localhost:4222"}, {Name: "cache", URL: "redis://localhost:6379"}}
	}
	return slices.Clone(b.conns)
}

// SetWorkspaceConnections replaces them.
func (b *Backend) SetWorkspaceConnections(conns []model.Connection, _ flowi.SaveOptions) error {
	if err := checkMadeUpConnections(conns); err != nil {
		return err
	}
	b.WorkspaceConnections() // the starting one is gone once the page has changed them
	b.connMu.Lock()
	b.conns = slices.Clone(conns)
	b.connMu.Unlock()
	return nil
}

// SetCollectionConnections replaces a collection's, in its manifest, so the page reads what was typed.
func (b *Backend) SetCollectionConnections(id model.ID, conns []model.Connection, _ flowi.SaveOptions) error {
	if err := checkMadeUpConnections(conns); err != nil {
		return err
	}
	b.Mu.Lock()
	defer b.Mu.Unlock()
	for i := range b.Cols {
		if b.Cols[i].Manifest.ID == id {
			b.Cols[i].Manifest.Connections = slices.Clone(conns)
		}
	}
	return nil
}

// madeUpDestinations are the places a report is sent to that the Destinations screen starts with. The values read
// secrets, as a real collection's do, and nothing here can reach a real service.
func madeUpDestinations() []model.Destination {
	return []model.Destination{
		{Name: "team-chat", Description: "The #shop-alerts channel", Kind: model.DestSlack, URL: "{{secret.slack_hook}}"},
		{Name: "on-call", Description: "Pages whoever is on call", Kind: model.DestPagerDuty, Key: "{{secret.pagerduty_key}}", Severity: model.SeverityCritical},
		{Name: "run-log", Description: "One row per run, in the reporting database", Kind: model.DestRequest, Request: "orders/create"},
	}
}

// SetDestinations replaces a collection's, in its manifest, so the screen reads what was typed.
func (b *Backend) SetDestinations(id model.ID, dests []model.Destination, _ flowi.SaveOptions) error {
	seen := map[string]bool{}
	for _, d := range dests {
		if p := d.Problem(); p != "" {
			return errors.New(d.Name + ": " + p)
		}
		if seen[d.Name] {
			return errors.New(d.Name + ": there is already a destination with this name")
		}
		seen[d.Name] = true
	}
	b.Mu.Lock()
	defer b.Mu.Unlock()
	for i := range b.Cols {
		if b.Cols[i].Manifest.ID == id {
			b.Cols[i].Manifest.Destinations = slices.Clone(dests)
		}
	}
	return nil
}

// TestDestination says a test message was accepted, or why not: a destination that is not in the collection is the one
// problem a made-up send can have. Nothing leaves the process.
func (b *Backend) TestDestination(_ context.Context, id model.ID, name, _ string) (flowi.DestinationTest, error) {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	for _, c := range b.Cols {
		if c.Manifest.ID != id {
			continue
		}
		if _, ok := c.Manifest.Destination(name); ok {
			return flowi.DestinationTest{Sent: true}, nil
		}
	}
	return flowi.DestinationTest{Problem: "there is no destination called " + name}, nil
}

func checkMadeUpConnections(conns []model.Connection) error {
	seen := map[string]bool{}
	for _, c := range conns {
		if p := c.Problem(); p != "" {
			return errors.New(p)
		}
		if seen[c.Name] {
			return errors.New("there is already a connection called " + c.Name)
		}
		seen[c.Name] = true
	}
	return nil
}

// madeUpLedger is what two runs of Checkout left behind: kept on purpose, a removal the server refused, and one whose
// values held a secret. None of it is real.
func madeUpLedger() []flowi.LedgerEntry {
	at := time.Now().Add(-3 * time.Hour)
	mk := func(run, label, state, detail string, secret bool, started time.Time) flowi.LedgerEntry {
		return flowi.LedgerEntry{Flow: FlowCheckout, FlowPath: "checkout", FlowName: "Checkout", Run: run, Env: "staging", Started: started, Resource: report.Resource{
			Step: "undo", Label: label, Request: "orders/cancel", With: map[string]string{"id": label}, When: "always", State: state, Detail: detail, Secret: secret}}
	}
	out := []flowi.LedgerEntry{
		mk("20261228b", "order o-1042", report.ResourceFailed, "DELETE /orders/o-1042 answered 500", false, at),
		mk("20261228b", "order o-1041", report.ResourcePending, "", false, at),
		mk("20261227a", "order o-0977", report.ResourcePending, "", true, at.Add(-24*time.Hour)),
	}
	out[1].Index = 1
	return out
}

// Ledger lists what the made-up runs left.
func (b *Backend) Ledger(id model.ID) ([]flowi.LedgerEntry, error) {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if id != "C-demo" {
		return nil, nil
	}
	return slices.Clone(b.ledger), nil
}

// CleanUpOnly removes the chosen made-up leftovers of a run, except one whose values held a secret.
func (b *Backend) CleanUpOnly(_ context.Context, _ flowi.FlowTarget, run string, only []int) (flowi.CleanupResult, error) {
	b.Mu.Lock()
	defer b.Mu.Unlock()
	var res flowi.CleanupResult
	kept := b.ledger[:0:0]
	for _, e := range b.ledger {
		switch {
		case e.Run != run || !slices.Contains(only, e.Index):
			kept = append(kept, e)
		case e.Secret:
			res.Skipped++
			res.Problems = append(res.Problems, e.Label+": its values held a secret, which a saved run does not keep")
			kept = append(kept, e)
		default:
			res.Removed++
		}
	}
	b.ledger = kept
	return res, nil
}

// madeUpResponse is a stored response the Workbench offers, with the body it answered with. None of it is real.
type madeUpResponse struct {
	collection, name, request, path, label string
	status, rows                           int
	age                                    time.Duration
	body                                   string
}

// madeUpResponses are lists and single records of several collections, so the pick list can be looked at as it is with
// a real workspace.
func madeUpResponses() []madeUpResponse {
	return []madeUpResponse{
		{"C-demo", "Demo shop", "R-orders", "orders/list", "List orders", 200, 4, 2 * time.Hour,
			`{"data":[{"id":"o-1","user_id":"u-1","total":42.5,"status":"paid","items":[{"sku":"a"}]},{"id":"o-2","user_id":"u-2","total":18,"status":"paid","items":[]},{"id":"o-3","user_id":"u-1","total":7.25,"status":"refunded","items":[{"sku":"b"}]},{"id":"o-4","user_id":"u-3","total":120,"status":"paid","items":[]}],"next":null}`},
		{"C-demo", "Demo shop", "R-users", "users/list", "List users", 200, 3, 3 * time.Hour,
			`[{"id":"u-1","name":"Ada","address":{"city":"Oslo"}},{"id":"u-2","name":"Grace","address":{"city":"Rome"}},{"id":"u-3","name":"Edsger","address":{"city":"Lyon"}}]`},
		{"C-demo", "Demo shop", "R-health", "health", "Health", 503, 1, 26 * time.Hour,
			`{"ok":false,"version":"1.4.2","uptime_seconds":81,"checks":{"db":"down","cache":"ok"},"message":"database is not answering"}`},
		{string(vmtest.ScratchID), "Scratch", "S-poke", "pokeapi-ditto", "pokeapi - ditto", 200, 2, 96 * time.Hour,
			`{"abilities":[{"ability":{"name":"limber"},"is_hidden":false,"slot":1},{"ability":{"name":"imposter"},"is_hidden":true,"slot":3}],"height":3,"name":"ditto"}`},
		{"C-msg", "Test Collection", "M-pg", "datasets/postgres-call", "postgres-call", 0, 3, 40 * 24 * time.Hour,
			`[{"id":101,"total":240,"state":"shipped"},{"id":102,"total":130,"state":"pending"},{"id":103,"total":80,"state":"failed"}]`},
		{"C-msg", "Test Collection", "M-nats", "messaging/rabbitmq-message", "rabbitmq-message", 0, 1, 39 * 24 * time.Hour,
			`{"published":true,"subject":"orders.created","bytes":128}`},
		{"C-par", "Parcel Service", "PS-token", "token", "Get a token", 200, 1, 5 * 24 * time.Hour,
			`{"token_type":"Bearer","expires_in":3600}`},
	}
}

// WorkbenchChoices offers the made-up responses.
func (b *Backend) WorkbenchChoices() []flowi.WorkbenchChoice {
	var out []flowi.WorkbenchChoice
	for _, r := range madeUpResponses() {
		out = append(out, flowi.WorkbenchChoice{CollectionName: r.name, RequestPath: r.path, RequestName: r.label, Status: r.status, At: time.Now().Add(-r.age), Rows: r.rows,
			Ref: flowi.WorkbenchRef{Target: flowi.RequestTarget{Collection: model.ID(r.collection), Request: model.ID(r.request)}, Kind: flowi.StoredSaved, Version: "1", Name: "last"}})
	}
	return out
}

// Ask answers with the real engine over the made-up bodies.
func (b *Backend) Ask(ctx context.Context, sources []flowi.WorkbenchSource, mode, statement string, limit int) (flowi.WorkbenchResult, error) {
	bodies, err := madeUpBodies(sources)
	if err != nil {
		return flowi.WorkbenchResult{}, err
	}
	return flowi.AskBodies(ctx, bodies, mode, statement, limit)
}

// Describe says what is in the made-up tables.
func (b *Backend) Describe(sources []flowi.WorkbenchSource) ([]flowi.WorkbenchTable, error) {
	bodies, err := madeUpBodies(sources)
	if err != nil {
		return nil, err
	}
	return flowi.DescribeBodies(bodies)
}

// Build writes and runs a question over the made-up bodies.
func (b *Backend) Build(ctx context.Context, sources []flowi.WorkbenchSource, q flowi.WorkbenchQuestion, limit int) (string, flowi.WorkbenchResult, error) {
	bodies, err := madeUpBodies(sources)
	if err != nil {
		return "", flowi.WorkbenchResult{}, err
	}
	return flowi.BuildBodies(ctx, bodies, q, limit)
}

func madeUpBodies(sources []flowi.WorkbenchSource) ([]flowi.WorkbenchBody, error) {
	bodies := make([]flowi.WorkbenchBody, len(sources))
	for i, s := range sources {
		made := madeUpResponses()
		j := slices.IndexFunc(made, func(r madeUpResponse) bool { return r.request == string(s.Ref.Target.Request) })
		if j < 0 {
			return nil, errors.New("that response is not kept here")
		}
		bodies[i] = flowi.WorkbenchBody{Name: s.Name, Body: made[j].body}
	}
	return bodies, nil
}
