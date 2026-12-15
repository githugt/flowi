// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/vault"
)

// MCPOptions configure Serving.MCPTools.
type MCPOptions struct {
	// AllowWrites lets the tools change files of the collection: a send may keep its response and learn response
	// schemas, and a drift check may accept the drift as the new baseline. Off (the default), every tool leaves the
	// collection's files as they are. Sends and runs still keep their usual history in the workspace's data folder.
	AllowWrites bool
	// Environ is the process environment. The values of FLOWI_SECRET_* and FLOWI_VAULT_KEY in it are scrubbed from
	// every tool output, on top of the masking the engine does.
	Environ []string
}

// maxMCPBody bounds a response body in a tool result, so one large download does not fill the model's context.
const maxMCPBody = 32 << 10

// MCPTools returns the tools `flowi mcp` offers over this workspace: send, run_flow, validate, impact and drift.
// Secrets never appear in their output: results are the engine's masked ones, scrubbed again here.
func (fa Serving) MCPTools(o MCPOptions) []mcp.Tool {
	w := fa.w

	m := &mcpTools{w: w, o: o, mask: mcpMasker(o.Environ)}
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	obj := func(props map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": append([]string{}, required...), "additionalProperties": false}
	}
	pairs := map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}
	common := func(extra map[string]any, required ...string) map[string]any {
		props := map[string]any{"collection": str("collection name or id (needed when several are mounted)"), "env": str("environment name (default: the defaults.environment setting)")}
		for k, v := range extra {
			props[k] = v
		}
		return obj(props, required...)
	}
	sendProps := map[string]any{
		"request": str("request path (auth/login) or id"), "version": str("send this version"),
		"with": pairs, "seed": map[string]any{"type": "integer"},
	}
	driftProps := map[string]any{"flow": str("flow path or id"), "inputs": pairs, "seed": map[string]any{"type": "integer"}}
	if o.AllowWrites {
		sendProps["save"] = str("keep the response: none, last or per-status")
		driftProps["update"] = map[string]any{"type": "boolean", "description": "accept the drift as the new baseline: rewrites the stored schemas"}
	}
	return []mcp.Tool{
		{Name: "flowi_send", Title: "Send a request", Description: "Send a saved request with its hooks and return the response (status, headers, body, checks). Secrets are masked. The request really goes out.",
			InputSchema: common(sendProps, "request"), Handler: m.send},
		{Name: "flowi_run_flow", Title: "Run a flow", Description: "Run a saved flow and return each step's status, checks and problems. Secrets are masked. The flow's requests really go out.",
			InputSchema: common(map[string]any{"flow": str("flow path or id"), "inputs": pairs, "seed": map[string]any{"type": "integer"}}, "flow"), Handler: m.run},
		{Name: "flowi_validate", Title: "Validate the collections", Description: "Check every mounted collection and return the problems found (errors and warnings, with file and line).",
			InputSchema: obj(map[string]any{}), ReadOnly: true, Handler: m.validate},
		{Name: "flowi_impact", Title: "Impact of a request", Description: "List the flows, hooks and checks that use a request and whether they still fit its contract (compatible, unknown, broken).",
			InputSchema: obj(map[string]any{"request": str("request path or id"), "collection": str("collection name or id"), "version": str("report only this version")}, "request"), ReadOnly: true, Handler: m.impact},
		{Name: "flowi_drift", Title: "Check for drift", Description: "Run a flow and compare each response with the schema stored for it: new, missing and changed fields. The flow's requests really go out.",
			InputSchema: common(driftProps, "flow"), ReadOnly: !o.AllowWrites, Handler: m.drift},
	}
}

type mcpTools struct {
	w    *Workspace
	o    MCPOptions
	mask vault.Masker
}

// mcpMasker holds the secrets the process environment itself carries.
func mcpMasker(environ []string) vault.Masker {
	var values []string
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "FLOWI_SECRET_") || k == "FLOWI_VAULT_KEY" {
			values = append(values, v)
		}
	}
	return vault.NewMasker(values...)
}

// result encodes v as the tool's text (and structured content), scrubbed.
func (m *mcpTools) result(v any) (mcp.Result, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.Result{}, fmt.Errorf("encoding the result: %w", err)
	}
	text := m.mask.String(string(data))
	var structured any
	if err := json.Unmarshal([]byte(text), &structured); err != nil {
		structured = nil // scrubbing a value cut the JSON: the text alone is the answer
	}
	return mcp.Result{Text: text, Structured: structured}, nil
}

// fail turns an error into the message a person would read: a diagnostic's text and hint.
func (m *mcpTools) fail(err error) error {
	var le *diag.ListError
	if errors.As(err, &le) {
		var parts []string
		for _, d := range le.List {
			parts = append(parts, m.diagText(d))
		}
		return errors.New(strings.Join(parts, "\n"))
	}
	return errors.New(m.mask.String(err.Error()))
}

func (m *mcpTools) diagText(d diag.Diagnostic) string {
	msg, hint := diag.English().Message(d)
	text := string(d.Code) + " " + msg
	if hint != "" {
		text += " (" + hint + ")"
	}
	return m.mask.String(text)
}

type mcpDiag struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Hint     string `json:"hint,omitempty"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Path     string `json:"path,omitempty"`
}

func (m *mcpTools) diags(l diag.List) []mcpDiag {
	out := make([]mcpDiag, 0, len(l))
	for _, d := range l {
		msg, hint := diag.English().Message(d)
		out = append(out, mcpDiag{Code: string(d.Code), Severity: d.Severity.String(), Message: msg, Hint: hint, File: d.File, Line: d.Pos.Line, Path: d.Path})
	}
	return out
}

func decodeArgs(raw json.RawMessage, into any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("the arguments are not valid: %w", err)
	}
	return nil
}

type sendArgs struct {
	Request, Collection, Env, Version, Save string
	With                                    map[string]string
	Seed                                    uint64
}

func (m *mcpTools) send(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a sendArgs
	if err := decodeArgs(raw, &a); err != nil {
		return mcp.Result{}, err
	}
	if a.Save != "" && !m.o.AllowWrites {
		return mcp.Result{}, errors.New("saving a response writes files: start the server with --allow-writes")
	}
	target, err := m.w.Requests().Find(a.Request, a.Collection)
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	save := a.Save
	if save == "" {
		save = "none"
	}
	opts := SendOptions{Env: a.Env, Version: a.Version, With: a.With, Seed: a.Seed, Save: save}
	send, err := m.w.startSend(ctx, target, opts, m.o.AllowWrites)
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	for range send.Events() { //nolint:revive // the events are not shown: draining lets the send end
	}
	return m.result(m.sendView(send.Wait()))
}

type sendOut struct {
	Status   string          `json:"status"`
	HTTP     int             `json:"http_status,omitempty"`
	Method   string          `json:"method,omitempty"`
	URL      string          `json:"url,omitempty"`
	Headers  []engine.Header `json:"headers,omitempty"`
	Body     any             `json:"body,omitempty"`
	BodyNote string          `json:"body_note,omitempty"`
	TotalMS  int64           `json:"total_ms,omitempty"`
	Checks   any             `json:"checks,omitempty"`
	Vars     map[string]any  `json:"vars,omitempty"`
	Problems []mcpDiag       `json:"problems,omitempty"`
}

func (m *mcpTools) sendView(res engine.SendResult) sendOut {
	out := sendOut{Status: string(res.Status), Vars: res.Vars, Problems: m.diags(res.Diags)}
	if len(res.Checks) > 0 {
		out.Checks = res.Checks
	}
	if rec := res.Record; rec != nil {
		out.HTTP, out.Method, out.URL, out.Headers = rec.Status, rec.Request.Method, rec.Request.URL, rec.Header
		out.TotalMS = rec.Timings.Total.Milliseconds()
		out.Body, out.BodyNote = bodyView(rec.Body)
	}
	return out
}

// bodyView is a response body as the model reads it: the parsed JSON, or the text, cut at maxMCPBody.
func bodyView(b engine.Body) (any, string) {
	switch {
	case b.Dropped != "" || b.Base64 != "" || b.File != "":
		return nil, fmt.Sprintf("%s, %d bytes, not shown", cmpString(b.ContentType, "binary"), b.Size)
	case b.Parsed() != nil:
		if data, err := json.Marshal(b.Parsed()); err == nil && len(data) <= maxMCPBody {
			return b.Parsed(), ""
		}
	}
	text := b.Text
	if len(text) > maxMCPBody {
		return strings.ToValidUTF8(text[:maxMCPBody], ""), fmt.Sprintf("cut at %d of %d bytes", maxMCPBody, len(text))
	}
	return text, ""
}

func cmpString(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

type runArgs struct {
	Flow, Collection, Env string
	Inputs                map[string]string
	Seed                  uint64
}

func (m *mcpTools) run(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a runArgs
	if err := decodeArgs(raw, &a); err != nil {
		return mcp.Result{}, err
	}
	target, err := m.w.Flows().Find(a.Flow, a.Collection)
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	res, err := m.w.runQuietly(ctx, target, RunOptions{Env: a.Env, Inputs: a.Inputs, Seed: a.Seed, SkipSchemas: !m.o.AllowWrites, Trigger: "mcp"})
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	return m.result(m.runView(res))
}

type stepOut struct {
	Path     string   `json:"path"`
	Type     string   `json:"type"`
	Status   string   `json:"status"`
	Reason   string   `json:"reason,omitempty"`
	Failed   []string `json:"failed_checks,omitempty"`
	Problems []string `json:"problems,omitempty"`
}

type runOut struct {
	Status   string         `json:"status"`
	Seed     uint64         `json:"seed"`
	Steps    []stepOut      `json:"steps"`
	Outputs  map[string]any `json:"outputs,omitempty"`
	Problems []mcpDiag      `json:"problems,omitempty"`
}

func (m *mcpTools) runView(res engine.RunResult) runOut {
	out := runOut{Status: string(res.Status), Seed: res.Seed, Steps: []stepOut{}, Problems: m.diags(res.Diags)}
	flattenSteps(res.Report.Nodes, &out.Steps)
	for _, o := range res.Report.Outputs {
		if out.Outputs == nil {
			out.Outputs = map[string]any{}
		}
		out.Outputs[o.Name] = o.Value
	}
	return out
}

func flattenSteps(nodes []report.Node, into *[]stepOut) {
	for _, n := range nodes {
		s := stepOut{Path: n.Path, Type: n.Type, Status: n.Status, Reason: n.Reason}
		for _, c := range n.Checks {
			if c.Verdict != "passed" {
				s.Failed = append(s.Failed, strings.TrimSpace(c.Line+" "+c.Note))
			}
		}
		for _, d := range n.Diagnostics {
			s.Problems = append(s.Problems, d.Code+" "+d.Message)
		}
		*into = append(*into, s)
		for _, l := range n.Lanes {
			flattenSteps(l.Nodes, into)
		}
	}
}

func (m *mcpTools) validate(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return mcp.Result{}, err
	}
	l := m.w.Maintenance().Validate()
	errs := 0
	for _, d := range l {
		if d.Severity == diag.SeverityError {
			errs++
		}
	}
	return m.result(map[string]any{"ok": errs == 0, "errors": errs, "total": len(l), "problems": m.diags(l)})
}

func (m *mcpTools) impact(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a struct{ Request, Collection, Version string }
	if err := decodeArgs(raw, &a); err != nil {
		return mcp.Result{}, err
	}
	target, err := m.w.Requests().Find(a.Request, a.Collection)
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	rep, diags, err := m.w.Analysis().Impact(target, a.Version)
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	return m.result(map[string]any{"report": rep, "problems": m.diags(diags)})
}

func (m *mcpTools) drift(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a struct {
		Flow, Collection, Env string
		Inputs                map[string]string
		Seed                  uint64
		Update                bool
	}
	if err := decodeArgs(raw, &a); err != nil {
		return mcp.Result{}, err
	}
	if a.Update && !m.o.AllowWrites {
		return mcp.Result{}, errors.New("accepting drift rewrites the stored schemas: start the server with --allow-writes")
	}
	target, err := m.w.Flows().Find(a.Flow, a.Collection)
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	rep, err := m.w.Sending().CheckDrift(ctx, target, DriftOptions{Env: a.Env, Inputs: a.Inputs, Seed: a.Seed})
	if err != nil {
		return mcp.Result{}, m.fail(err)
	}
	view := map[string]any{"report": rep}
	if a.Update {
		changes, err := m.w.Sending().AcceptDrift(rep, nil)
		if err != nil {
			return mcp.Result{}, m.fail(err)
		}
		view["accepted_changes"] = len(changes)
	}
	return m.result(view)
}
