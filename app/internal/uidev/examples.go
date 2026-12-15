// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"encoding/json"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/replay"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// madeUpExamples gives every request the same four examples, a few saved responses and a feed of requests of several
// kinds, so the Examples tab and the replayer's feed have something to show. The fake answers one request's worth for
// all of them.
func madeUpExamples(b *vmtest.Backend) {
	file := func(title, scenario string, status int, def bool, when []examplefile.When, body string) examplefile.File {
		return examplefile.File{Title: title, Scenario: scenario, Status: status, Default: def, When: when, Body: json.RawMessage(body)}
	}
	files := map[string]examplefile.File{
		"created":      file("Created", "Success", 201, true, nil, `{"id": "ord_9f3a", "status": "pending", "total": 1250, "currency": "EUR", "created_at": "2026-01-15T09:00:00Z"}`),
		"name-missing": file("Name missing", "Validation", 400, false, []examplefile.When{{Path: "body.name", Test: "missing"}}, `{"error": "name_required", "message": "name is required"}`),
		"conflict":     file("Already exists", "Conflict", 409, false, []examplefile.When{{Path: "body.name", Test: "equals", Value: "kong"}}, `{"error": "duplicate", "message": "an order with that name exists"}`),
		"unavailable":  file("Gateway down", "Failure", 503, false, nil, `{"error": "unavailable"}`),
	}
	files["unavailable"] = withDelay(files["unavailable"], 1200)
	b.Examples.Files = files
	b.Examples.Order = []string{"created", "name-missing", "conflict", "unavailable"}
	b.Examples.Saved = []vmtest.SavedBody{
		{Status: 201, ExampleSample: flowi.ExampleSample{From: "v3", Name: "201", Saved: true, Version: "3",
			Body: map[string]any{"id": "ord_a1b2", "status": "pending", "total": json.Number("980"), "currency": "EUR", "created_at": "2026-01-14T12:00:00Z", "coupon": "SPRING"}}},
	}
	at := time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
	b.Stored = []flowi.StoredResponse{
		{Kind: flowi.StoredSaved, Version: "3", Name: "201", Status: 201, At: at, Size: 168},
		{Kind: flowi.StoredSaved, Version: "3", Name: "400", Status: 400, At: at.Add(-time.Hour), Size: 72},
		{Kind: flowi.StoredSaved, Version: "3", Name: "last", Status: 201, At: at.Add(time.Minute), Size: 168},
	}
	b.Examples.Explained = replay.Explanation{Found: true, Name: "name-missing", Status: 400, Why: replay.WhyWhen, DelayMs: 0, Body: `{"error": "name_required", "message": "name is required"}`,
		Steps: []replay.Step{
			{Mark: replay.StepNone, Text: "No X-Flowi-Example or X-Flowi-Status header on the call."},
			{Mark: replay.StepYes, Text: "Name missing: used when body.name is missing, and it is."},
		}}
	get := model.RequestVersion{Method: "GET"}
	post := model.RequestVersion{Method: "POST"}
	publish := model.RequestVersion{Async: &model.Async{Protocol: "kafka", Send: &model.AsyncSend{}}}
	b.Examples.Overview = []flowi.RequestExamples{
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Collection: "Shop", Path: "orders/create-an-order", Version: post, Saved: 3,
			Examples: []flowi.ExampleInfo{{Name: "created", Status: 201, Default: true}, {Name: "name-missing", Status: 400}, {Name: "conflict", Status: 409}, {Name: "unavailable", Status: 503}}},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R2"}, Collection: "Shop", Path: "orders/get-an-order", Version: get, SchemaStatuses: []int{200}},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R3"}, Collection: "Shop", Path: "health/check", Version: get},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R4"}, Collection: "Shop", Path: "events/publish-order", Version: publish,
			Examples: []flowi.ExampleInfo{{Name: "ack", Outcome: "ack", Default: true}}},
	}
	b.Examples.Generated = []string{"generated-from-the-schema"}
}

func withDelay(f examplefile.File, ms int) examplefile.File {
	f.DelayMs = ms
	return f
}
