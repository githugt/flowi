// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/schemainfer"

	"github.com/githugt/flowi/app/internal/vm"
)

// The response shapes the made-up shop's requests were seen to return, so the Schemas tab has links to show and the
// chain builder has requests that supply the values others need: login makes a token, create makes an order with an id,
// and the list holds orders (with ids) and comes in pages (a next cursor). They match the canned responses in responseOf.
func madeUpShapes() map[model.ID]schemainfer.Schema {
	obj := func(props map[string]any) schemainfer.Schema {
		return schemainfer.Schema{"type": "object", "properties": props}
	}
	typed := func(t string) map[string]any { return map[string]any{"type": t} }
	return map[model.ID]schemainfer.Schema{
		"R-login":  obj(map[string]any{"token": typed("string"), "expires_in": typed("number")}),
		"R-create": obj(map[string]any{"id": typed("string"), "total": typed("number")}),
		"R-orders": obj(map[string]any{"items": map[string]any{"type": "array", "items": obj(map[string]any{"id": typed("string"), "total": typed("number")})}, "next": typed("string")}),
	}
}

// ListSchemas lists the response a made-up request was seen to return, when it has one.
func (b *Backend) ListSchemas(t flowi.RequestTarget, _ string) []flowi.SchemaPart {
	if _, ok := madeUpShapes()[t.Request]; ok {
		return []flowi.SchemaPart{{Kind: "response", Status: 200}}
	}
	return nil
}

// SchemaFor is the shape Schemas.List lists, as one learned from sends.
func (b *Backend) SchemaFor(t flowi.RequestTarget, _ string, part flowi.SchemaPart) (schemainfer.Schema, flowi.SchemaSource, bool) {
	s, ok := madeUpShapes()[t.Request]
	return s, flowi.SchemaInferred, ok && part == flowi.SchemaPart{Kind: "response", Status: 200}
}

// TryFlow plays a try of the chain builder's draft: each step answers as its canned response does (the made-up shop's
// pay request is declined), the draft's declared outputs are worked out against those bodies, and the steps go at the
// pace of a run so the dialog can be seen running and cancelled. Nothing is sent or kept.
func (b *Backend) TryFlow(ctx context.Context, _ model.ID, draft model.Flow, o flowi.RunOptions) (vm.Running, error) {
	if len(draft.Nodes) > 0 && slices.IndexFunc(draft.Nodes, func(n model.Node) bool { return n.Type != "fuzz" }) < 0 {
		return b.fuzzTry(ctx, draft, o), nil
	}
	played := draft
	if o.Only != nil { // a run of some steps only: the chain's cleanup after a try that stopped before it
		played.Nodes = nil
		for _, n := range draft.Nodes {
			if slices.Contains(o.Only, n.ID) {
				played.Nodes = append(played.Nodes, n)
			}
		}
	}
	events, result := runOf(played, o.Env)
	result.Report.Outputs = triedOutputs(draft)
	return &triedRun{ctx: ctx, events: events, result: result, pause: b.pace(draft.ID)}, nil
}

// triedRun is pacedRun that ends, cancelled, when its context does.
type triedRun struct {
	ctx    context.Context
	events []engine.Event
	result engine.RunResult
	pause  time.Duration
}

func (r *triedRun) Events() <-chan engine.Event {
	ch := make(chan engine.Event, 1)
	go func() {
		defer close(ch)
		for _, e := range r.events {
			select {
			case <-r.ctx.Done():
				return
			case <-time.After(r.pause):
			}
			ch <- e
		}
	}()
	return ch
}

func (r *triedRun) Wait() engine.RunResult {
	if r.ctx.Err() != nil {
		return engine.RunResult{RunID: r.result.RunID, Status: engine.StatusCancelled}
	}
	return r.result
}

// triedOutputs works the draft's declared outputs out against the canned bodies: {{nodes.create.body.id}} reads the id
// the made-up create answers. One that reads a step that failed or a field that is not there is left out, as the
// engine leaves it out.
func triedOutputs(draft model.Flow) []report.OutputValue {
	var out []report.OutputValue
	for _, o := range draft.Outputs {
		path, ok := strings.CutSuffix(strings.TrimPrefix(o.Value, "{{nodes."), "}}")
		if !ok {
			continue
		}
		node, field, _ := strings.Cut(path, ".body.")
		if v, found := cannedField(draft, node, field); found {
			out = append(out, report.OutputValue{Name: o.Name, Value: v})
		}
	}
	return out
}

// cannedField reads a dotted path (data.token, items[0].id) from the canned body of the request a step sends.
func cannedField(draft model.Flow, node, path string) (any, bool) {
	for _, n := range draft.Nodes {
		if n.ID != node || n.Request == nil {
			continue
		}
		rec, st := responseOf(n.Request.Request.ID)
		if st != engine.StatusPassed {
			return nil, false
		}
		cur := rec.Body.Parsed()
		for _, part := range strings.Split(path, ".") {
			name, index, hasIndex := strings.Cut(part, "[")
			m, isMap := cur.(map[string]any)
			if !isMap {
				return nil, false
			}
			cur = m[name]
			if hasIndex {
				list, isList := cur.([]any)
				i, err := strconv.Atoi(strings.TrimSuffix(index, "]"))
				if !isList || err != nil || i >= len(list) {
					return nil, false
				}
				cur = list[i]
			}
		}
		return cur, cur != nil
	}
	return nil, false
}
