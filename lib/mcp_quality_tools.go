// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/mcp"
)

// qualityTools are validate, impact and drift: they check the collection and say what a change would break.
func (m *mcpTools) qualityTools() []mcp.Tool {
	driftProps := map[string]any{"flow": mcpStr("flow path or id"), "env": m.envProp(), "inputs": mcpPairs(), "seed": mcpInt("random seed")}
	var gated map[string]string
	if m.o.AllowWrites {
		driftProps["update"] = map[string]any{"type": "boolean", "description": "accept the drift as the new baseline: rewrites the stored schemas"}
	} else {
		gated = map[string]string{"update": m.scope.needWrites("accepting drift rewrites the stored schemas and").Message}
	}
	return []mcp.Tool{
		{Name: "flowi_validate", Title: "Validate the collection", ReadOnly: true, Idempotent: true, Handler: m.validate,
			InputSchema: mcpObj(map[string]any{"limit": mcpInt("problems per page (default 20)"), "cursor": mcpStr("next_cursor of the last page")}),
			Description: "Check the collection and list its problems, errors first, with file and line. Use after any edit."},
		{Name: "flowi_impact", Title: "Impact of a request", ReadOnly: true, Idempotent: true, Handler: m.impact,
			InputSchema: mcpObj(map[string]any{"request": mcpStr("request path or id"), "version": mcpStr("report only this version")}, "request"),
			Description: "List the flows, hooks and checks that use a request and whether they still fit its contract (compatible, unknown, broken). Use before changing a request."},
		{Name: "flowi_drift", Title: "Check for drift", OpenWorld: true, ReadOnly: !m.o.AllowWrites, Idempotent: !m.o.AllowWrites, Handler: m.drift,
			InputSchema: mcpObj(driftProps, "flow"), Gated: gated,
			Description: "Run a flow and compare each response with the schema stored for it: new, missing and changed fields. The flow's requests really go out."},
	}
}

func (m *mcpTools) validate(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a struct {
		Limit  int
		Cursor string
	}
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	l := m.w.Maintenance().Validate()
	errs := 0
	for _, d := range l {
		if d.Severity == diag.SeverityError {
			errs++
		}
	}
	all := m.diags(l)
	from, to, next, f := page(len(all), a.Limit, a.Cursor)
	if f != nil {
		return mcp.Result{}, f
	}
	out := map[string]any{"ok": errs == 0, "errors": errs, "total": len(all), "problems": all[from:to]}
	if next != "" {
		out["next_cursor"] = next
		out["omitted"] = len(all) - to
	}
	return m.result("validation problems", out)
}

func (m *mcpTools) impact(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a struct{ Request, Version string }
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	target, f := m.request(c, a.Request)
	if f != nil {
		return mcp.Result{}, f
	}
	rep, diags, err := m.w.Analysis().Impact(target, a.Version)
	if err != nil {
		return mcp.Result{}, err
	}
	return m.result("impact of "+a.Request, map[string]any{"report": rep, "problems": m.diags(diags)})
}

func (m *mcpTools) drift(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a struct {
		Flow, Env string
		Inputs    map[string]string
		Seed      uint64
		Update    bool
	}
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	if a.Update {
		if f := m.scope.needWrites("accepting drift rewrites the stored schemas and"); f != nil {
			return mcp.Result{}, f
		}
	}
	env, f := m.scope.env(c, a.Env)
	if f != nil {
		return mcp.Result{}, f
	}
	target, f := m.flow(c, a.Flow)
	if f != nil {
		return mcp.Result{}, f
	}
	rep, err := m.w.Sending().CheckDrift(ctx, target, DriftOptions{Env: env, Inputs: a.Inputs, Seed: a.Seed})
	if err != nil {
		return mcp.Result{}, err
	}
	view := map[string]any{"report": rep}
	if rep.RunStatus != engine.StatusPassed {
		view["incomplete"] = "the run did not pass (" + string(rep.RunStatus) + "), so not every response was compared: no difference listed does not mean no drift"
	}
	if a.Update {
		changes, err := m.w.Sending().AcceptDrift(rep, nil)
		if err != nil {
			return mcp.Result{}, err
		}
		view["accepted_changes"] = len(changes)
	}
	return m.result("drift of "+a.Flow, view)
}
