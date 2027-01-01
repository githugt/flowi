// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// fuzzTry plays a one-step fuzz flow: the fields of the request's JSON body, a handful of bad bodies for each, the person's
// places read like the real step reads them, and a server that breaks on the very long text. Nothing is sent.
func (b *Backend) fuzzTry(ctx context.Context, draft model.Flow, o flowi.RunOptions) vm.Running {
	var events []engine.Event
	for _, step := range draft.Nodes {
		events = append(events, b.fuzzStep(step, o)...)
	}
	return &triedRun{ctx: ctx, events: events, pause: cmpDuration(b.Pace, 150*time.Millisecond)}
}

// fuzzStep plays one fuzz step: its start and its finish.
func (b *Backend) fuzzStep(step model.Node, o flowi.RunOptions) []engine.Event {
	param := func(key string) any {
		for _, f := range step.Params {
			if f.Key == key {
				return f.Value
			}
		}
		return nil
	}
	body := map[string]any{}
	for _, r := range o.DraftRequests {
		if len(r.Versions) > 0 {
			_ = json.Unmarshal([]byte(r.Versions[0].Body.JSON), &body) // a request with no JSON body has no fields: the plan says so
		}
	}
	if len(o.DraftRequests) == 0 { // a fuzz of a list: the made-up shop's requests all take the same kind of body
		body = map[string]any{"sku": "A-100", "quantity": float64(1)}
	}
	finish := func(outputs map[string]any, status engine.Status) []engine.Event {
		return []engine.Event{
			engine.NodeStarted{Path: step.ID, Node: step.ID, Type: "fuzz"},
			engine.NodeFinished{Path: step.ID, Node: step.ID, Type: "fuzz", Status: status, Outputs: outputs},
		}
	}
	if len(body) == 0 {
		return finish(nil, engine.StatusError)
	}
	skipped, own, only := map[string]bool{}, map[string][]string{}, map[string]bool{}
	places, _ := param("places").([]any)
	for _, p := range places {
		m, _ := p.(map[string]any)
		path := fmt.Sprint(m["path"])
		if skip, _ := m["skip"].(bool); skip {
			skipped[path] = true
		}
		if isOnly, _ := m["only"].(bool); isOnly {
			only[path] = true
		}
		for _, v := range m["values"].([]any) {
			own[path] = append(own[path], fmt.Sprint(v))
		}
	}
	type bad struct {
		path, what, shown string
		mine              bool
	}
	var fields []any
	var all []bad
	for _, key := range sortedKeys(body) {
		kind, built := "text", []string{"null", "empty text", "a number instead of text", "very long text", "SQL quote", "markup", "path traversal", "odd unicode", "removed"}
		if _, isNumber := body[key].(float64); isNumber {
			kind, built = "number", []string{"null", "text instead of a number", "zero", "negative", "past 32 bits", "removed"}
		}
		fields = append(fields, map[string]any{"path": key, "kind": kind, "tries": len(built)})
		if skipped[key] {
			continue
		}
		if !only[key] {
			for _, w := range built {
				all = append(all, bad{key, w, w, false})
			}
		}
		for _, v := range own[key] {
			all = append(all, bad{key, "your value", v, true})
		}
	}
	// Spread over the places, one at a time, like the real plan.
	var ordered []bad
	for round := 0; ; round++ {
		took := false
		for _, key := range sortedKeys(body) {
			var mine []bad
			for _, c := range all {
				if c.path == key {
					mine = append(mine, c)
				}
			}
			if round < len(mine) {
				ordered, took = append(ordered, mine[round]), true
			}
		}
		if !took {
			break
		}
	}
	if param("plan") == true {
		plan := make([]any, 0, len(ordered))
		for _, c := range ordered {
			plan = append(plan, map[string]any{"case": c.path + ": " + c.what, "path": c.path, "what": c.what, "shown": c.shown, "mine": c.mine})
		}
		return finish(map[string]any{"planned": len(ordered), "fields": fields, "plan": plan}, engine.StatusPassed)
	}
	count := 20
	if n, ok := param("count").(int64); ok {
		count = int(n)
	}
	sent := ordered[:min(count, len(ordered))]
	statuses, failures := map[string]int{}, []any{}
	for _, c := range sent {
		status := "400"
		if c.what == "very long text" || strings.Contains(c.shown, "aaaa") {
			status = "500"
			failures = append(failures, map[string]any{"case": c.path + ": " + c.what, "status": 500, "why": "the server failed (500)"})
		}
		statuses[status]++
	}
	out := map[string]any{"cases": len(sent), "planned": len(ordered), "failed": len(failures), "failures": failures, "statuses": statuses}
	if len(failures) > 0 {
		return finish(out, engine.StatusFailed)
	}
	return finish(out, engine.StatusPassed)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
