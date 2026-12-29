// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// explainFlow explains the last recorded run of a flow, or runs it now.
func (d *dbgKit) explainFlow(ctx context.Context, c model.Collection, a dbgExplainArgs, env string) (mcp.Result, error) {
	m := d.m
	target, f := m.flow(c, a.Flow)
	if f != nil {
		return mcp.Result{}, f
	}
	_, fl, err := m.w.flowFor(target)
	if err != nil {
		return mcp.Result{}, err
	}
	var doc dbgDoc
	var extra diag.List
	source := "last recorded run"
	if a.Run {
		if f := m.scope.allowCall(); f != nil {
			return mcp.Result{}, f
		}
		res, err := m.w.runQuietly(ctx, target, RunOptions{Env: env, Inputs: a.With, SkipSchemas: !m.o.AllowWrites, Trigger: "mcp"})
		var le *diag.ListError
		if errors.As(err, &le) {
			return d.blocked(dbgSubject{Flow: &fl}, c, "flow "+fl.Path, env, le.List)
		}
		if err != nil {
			return mcp.Result{}, err
		}
		if doc, err = dbgDocOf(res.Report); err != nil {
			return mcp.Result{}, err
		}
		extra, source = res.Diags, "run now"
	} else {
		var found bool
		if doc, found, err = d.lastRun(target, env); err != nil {
			return mcp.Result{}, err
		}
		if !found {
			return d.noRecordFlow(fl, env)
		}
	}
	out := d.describeRun(c, fl, doc, extra)
	out.Source = source
	return m.result("explanation of "+fl.Path, out)
}

// lastRun is the newest saved run of the flow, in env when one is named.
func (d *dbgKit) lastRun(t FlowTarget, env string) (dbgDoc, bool, error) {
	for _, s := range d.runHistory(t) {
		if env == "" || s.Env == env {
			doc, err := d.loadRun(s)
			return doc, err == nil, err
		}
	}
	return dbgDoc{}, false, nil
}

func (d *dbgKit) noRecordFlow(fl model.Flow, env string) (mcp.Result, error) {
	out := dbgExplainOut{Subject: "flow " + fl.Path, Source: "no run recorded", Env: env, Status: "no_record",
		Verdict: "no saved run of " + fl.Path + " yet"}
	n := &dbgNext{m: d.m}
	n.add("flowi_explain", map[string]any{"flow": fl.Path, "run": true}, "run it once and explain the result")
	n.add("flowi_run_flow", map[string]any{"flow": fl.Path}, "run it and see the steps")
	out.Next = n.list
	return d.m.result("explanation of "+fl.Path, out)
}

// describeRun explains a run: its verdict, the first step that failed for its own reason, what was undefined.
func (d *dbgKit) describeRun(c model.Collection, fl model.Flow, doc dbgDoc, extra diag.List) dbgExplainOut {
	m := d.m
	out := dbgExplainOut{Subject: "flow " + fl.Path, Env: doc.Env, Status: doc.Status, Steps: map[string]int{}}
	for _, s := range doc.steps() {
		if len(s.Lanes) == 0 {
			out.Steps[s.Status]++
		}
	}
	node, failed := doc.firstFailure()
	if doc.Status == "passed" || !failed {
		out.Verdict = fmt.Sprintf("%s: %d step(s) in %d ms", doc.Status, total(out.Steps), doc.DurationMS)
		if doc.Status != "passed" {
			out.Verdict = doc.Status + ": no step failed by itself; see problems"
		}
		out.Problems, out.Omitted = dbgReportProblems(m, doc.Warnings, extra)
		n := &dbgNext{m: m}
		if hist := len(d.runHistory(FlowTarget{Collection: c.Manifest.ID, Flow: fl.ID})); hist >= 2 {
			n.add("flowi_diff", map[string]any{"flow": fl.Path}, "compare with the run before")
		}
		out.Next = n.list
		return out
	}
	request, version := dbgRequestOf(doc, node.Path)
	failing := d.failureOfNode(node, request)
	out.Undefined = m.explainMissing(c, dbgSubject{Flow: &fl, Request: request}, dbgMissingInReport(node.Diagnostics))
	if len(out.Undefined) > 0 && failing.Kind == "problem" {
		u := out.Undefined[0]
		failing = &dbgFailure{Step: node.Path, Type: node.Type, Request: request, Kind: "variable", Expected: "a value for " + u.Name, Actual: "undefined", Code: string(diag.CodeTemplateUndefined)}
	}
	out.Failing = failing
	if code := dbgLastStatus(node); code > 0 {
		class, means := dbgHTTPMeaning(code)
		out.HTTP = &dbgHTTP{Status: code, Class: class, Means: means}
	}
	out.Verdict = fmt.Sprintf("%s at step %s (%s): %s", doc.Status, node.Path, node.Type, dbgFailureLine(failing, out.HTTP))
	out.Problems, out.Omitted = dbgReportProblems(m, append(append([]report.Diagnostic{}, node.Diagnostics...), doc.Warnings...), extra)
	if len(out.Undefined) > dbgMaxUndefined {
		out.Omitted = dbgOmit(out.Omitted, "undefined", len(out.Undefined)-dbgMaxUndefined, "flowi_validate lists every undefined name with its file")
		out.Undefined = out.Undefined[:dbgMaxUndefined]
	}
	n := &dbgNext{m: m}
	d.nextForRun(n, c, fl, doc, request, version, out)
	out.Next = n.list
	return out
}

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// dbgRequestOf is the request a step of the run sent, and its version, from the versions the report names.
func dbgRequestOf(doc dbgDoc, path string) (request, version string) {
	for _, v := range doc.Versions {
		if v.Path == path {
			return v.RequestPath, v.Version
		}
	}
	return "", ""
}

func dbgLastStatus(n dbgNode) int {
	if k := len(n.Attempts); k > 0 {
		return n.Attempts[k-1].Status
	}
	return 0
}

// failureOfNode is what went wrong at a step: a check that failed, a status that says failure, a problem it reported.
func (d *dbgKit) failureOfNode(n dbgNode, request string) *dbgFailure {
	base := dbgFailure{Step: n.Path, Type: n.Type, Request: request}
	for _, ch := range n.Checks {
		if ch.Verdict != "passed" {
			f := base
			f.Kind, f.Expected, f.Actual = "check", ch.Line, strings.TrimSuffix(strings.TrimPrefix(cmpString(ch.Note, ch.Verdict), "(saw: "), ")")
			return &f
		}
	}
	for _, x := range n.Diagnostics {
		if x.Severity == "" || x.Severity == "error" {
			f := base
			f.Kind, f.Actual, f.Code = "problem", d.m.mask.String(x.Message), x.Code
			return &f
		}
	}
	if k := len(n.Attempts); k > 0 {
		last := n.Attempts[k-1]
		f := base
		if last.Error != "" {
			f.Kind, f.Actual = "problem", d.m.mask.String(last.Error)
			return &f
		}
		f.Kind, f.Expected, f.Actual = "http", "a status below 400, or the request's own checks to pass", fmt.Sprintf("HTTP %d", last.Status)
		return &f
	}
	f := base
	f.Kind, f.Actual = "problem", "the step ended "+n.Status+" and said no more"
	return &f
}

func dbgFailureLine(f *dbgFailure, h *dbgHTTP) string {
	switch f.Kind {
	case "check":
		return dbgJoin("check failed: "+f.Expected, h)
	case "variable":
		return "undefined value " + strings.TrimPrefix(f.Expected, "a value for ")
	case "http":
		return f.Actual
	}
	return dbgClip(f.Actual, 120)
}

// dbgReportProblems are the diagnostics of a run's report and the run's own, deduplicated, errors first.
func dbgReportProblems(m *mcpTools, fromReport []report.Diagnostic, own diag.List) ([]mcpDiag, map[string]any) {
	var all []mcpDiag
	seen := map[string]bool{}
	add := func(p mcpDiag) {
		if key := p.Code + "\x00" + p.Message; !seen[key] && p.Severity != diag.SeverityNote.String() {
			seen[key] = true
			all = append(all, p)
		}
	}
	for _, x := range fromReport {
		sev := cmpString(x.Severity, "error")
		add(mcpDiag{Code: x.Code, Severity: sev, Message: m.mask.String(x.Message), File: x.File, Line: x.Line})
	}
	for _, p := range m.diags(own) {
		add(p)
	}
	slices.SortStableFunc(all, func(x, y mcpDiag) int { return severityRank(x.Severity) - severityRank(y.Severity) })
	if len(all) <= dbgMaxProblems {
		return all, nil
	}
	return all[:dbgMaxProblems], dbgOmit(nil, "problems", len(all)-dbgMaxProblems, "flowi_run_flow with detail=full keeps the whole report under a handle")
}

// nextForRun suggests what to do about a failed run: the request that failed, who depends on it, the whole report.
func (d *dbgKit) nextForRun(n *dbgNext, c model.Collection, fl model.Flow, doc dbgDoc, request, _ string, out dbgExplainOut) {
	runArgs := map[string]any{"flow": fl.Path, "detail": "full"}
	if doc.Env != "" {
		runArgs["env"] = doc.Env
	}
	if len(d.runHistory(FlowTarget{Collection: c.Manifest.ID, Flow: fl.ID})) >= 2 {
		n.add("flowi_diff", map[string]any{"flow": fl.Path}, "what changed since the run before")
	}
	if request != "" {
		kind := map[string]any{"kind": "request", "path": request}
		if out.Failing != nil && out.Failing.Kind == "variable" {
			n.add("flowi_get", kind, "see where the request reads the missing value")
		} else {
			n.add("flowi_impact", map[string]any{"request": request}, "what depends on the request that failed")
		}
	}
	n.add("flowi_run_flow", runArgs, "run again and keep every step under a handle")
}
