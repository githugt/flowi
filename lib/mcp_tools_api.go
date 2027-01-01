// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/vault"
)

// The toolsets `flowi mcp` can switch on. A tool of a toolset that is off is not listed, so it costs the model nothing.
const (
	ToolsetExplore = "explore"
	ToolsetRun     = "run"
	ToolsetQuality = "quality"
	ToolsetSpecs   = "specs"
	ToolsetAuthor  = "author"
	ToolsetDocs    = "docs"
)

// MCPToolsetNames lists every toolset, in the order they are documented.
func MCPToolsetNames() []string {
	return []string{ToolsetExplore, ToolsetRun, ToolsetQuality, ToolsetSpecs, ToolsetAuthor, ToolsetDocs}
}

// DefaultMCPToolsets are on when --toolsets is not given: reading, running and checking, which change nothing.
func DefaultMCPToolsets() []string { return []string{ToolsetExplore, ToolsetRun, ToolsetQuality} }

// MCPOptions configure Serving.MCPTools. The zero value is the safe one: read-only, the only mounted collection, the
// default environment, the default toolsets.
type MCPOptions struct {
	// AllowWrites lets the tools change files of the collection: a send may keep its response and learn response
	// schemas, a drift check may accept the drift as the new baseline, and the author and specs toolsets may apply
	// their changes. Off (the default), every tool leaves the collection's files as they are. Sends and runs still keep
	// their usual history in the workspace's data folder.
	AllowWrites bool
	// Environ is the process environment. The values of FLOWI_SECRET_* and FLOWI_VAULT_KEY in it are scrubbed from
	// every tool output, on top of the masking the engine does.
	Environ []string
	// Collection pins the server to one collection, by name or id. "" is allowed when exactly one is mounted. No tool
	// takes a collection argument: the model cannot reach another.
	Collection string
	// Toolsets are the groups of tools to offer; nil is DefaultMCPToolsets.
	Toolsets []string
	// AllowEnvs are the environments a send or a run may use. Empty allows only the collection's default environment;
	// AllEnvs allows every one.
	AllowEnvs []string
	// MaxOutput is the most text a result holds before it becomes a handle and an outline; 0 is DefaultMCPMaxOutput.
	MaxOutput int
	// CallTimeout ends a call that takes longer; 0 is DefaultMCPCallTimeout.
	CallTimeout time.Duration
	// Now tells the time, for the rate limit and the audit log; nil is the clock.
	Now func() time.Time
}

// mcpInlineBody is how large a response body may be to be shown in the result; a larger one is kept under a handle and
// described by its shape.
const mcpInlineBody = 4 << 10

// mcpDefaultLimit is how many items a list returns when the model gives no limit.
const mcpDefaultLimit = 20

// MCPTools returns the tools `flowi mcp` offers over this workspace, for the toolsets in o. Secrets never appear in
// their output: results are the engine's masked ones, scrubbed again here. An unknown toolset name is an error that names
// the valid ones.
func (fa Serving) MCPTools(o MCPOptions) ([]mcp.Tool, error) {
	m, err := newMCPTools(fa.w, o)
	if err != nil {
		return nil, err
	}
	return m.tools(), nil
}

type mcpTools struct {
	w       *Workspace
	o       MCPOptions
	mask    vault.Masker
	scope   *mcpScope
	blobs   *mcp.Blobs
	enabled []string // the toolsets that are on
	names   map[string]bool
	max     int
	timeout time.Duration
}

func newMCPTools(w *Workspace, o MCPOptions) (*mcpTools, error) {
	sets := o.Toolsets
	if len(sets) == 0 {
		sets = DefaultMCPToolsets()
	}
	for _, s := range sets {
		if !slices.Contains(MCPToolsetNames(), s) {
			return nil, fmt.Errorf("there is no toolset %q: the toolsets are %s", s, strings.Join(MCPToolsetNames(), ", "))
		}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	m := &mcpTools{w: w, o: o, mask: mcpMasker(o.Environ), blobs: mcp.NewBlobs(), enabled: sets, names: map[string]bool{}, max: o.MaxOutput, timeout: o.CallTimeout}
	if m.max <= 0 {
		m.max = DefaultMCPMaxOutput
	}
	if m.timeout <= 0 {
		m.timeout = DefaultMCPCallTimeout
	}
	m.scope = &mcpScope{w: w, collection: o.Collection, allowEnvs: o.AllowEnvs, writes: o.AllowWrites, now: o.Now}
	return m, nil
}

// toolsets is the registry: one line per toolset, so that each can grow in its own file.
func (m *mcpTools) toolsets() map[string]func() []mcp.Tool {
	return map[string]func() []mcp.Tool{
		ToolsetExplore: m.exploreTools,
		ToolsetRun:     m.runTools,
		ToolsetQuality: m.qualityTools,
		ToolsetSpecs:   m.specsTools,
		ToolsetAuthor:  m.authorTools,
		ToolsetDocs:    m.docsTools,
	}
}

// tools builds the tools of the enabled toolsets and wraps each in the guard. flowi_read is always there, because any
// tool may hand out a handle.
func (m *mcpTools) tools() []mcp.Tool {
	reg := m.toolsets()
	all := []mcp.Tool{m.readTool()}
	for _, name := range MCPToolsetNames() {
		if slices.Contains(m.enabled, name) {
			for _, t := range reg[name]() {
				t.Toolset = name
				all = append(all, t)
			}
		}
	}
	for i := range all {
		m.names[all[i].Name] = true
		all[i] = m.guard(all[i])
	}
	return all
}

// has says whether a tool is on, so a failure only suggests a call the model can make.
func (m *mcpTools) has(tool string) bool { return m.names[tool] }

// next returns the suggestion for tool when it is on, and nothing when it is not.
func (m *mcpTools) next(f *mcp.Failure, tool string, args map[string]any, why string) *mcp.Failure {
	if m.has(tool) {
		return f.Then(tool, args, why)
	}
	return f
}

// callsAPI lists the tools whose call goes to the network: they are rate limited.
func callsAPI() []string {
	return []string{"flowi_send", "flowi_run_flow", "flowi_drift", "flowi_notebook_run", "flowi_spec_check", "flowi_spec_apply"}
}

// guard wraps a handler with what every call gets: a time limit, the rate limit for calls that reach the API, the same
// failure shape, secrets scrubbed from failures, and a line in the audit log.
func (m *mcpTools) guard(t mcp.Tool) mcp.Tool {
	inner := t.Handler
	name := t.Name
	t.Handler = func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
		start := m.o.Now()
		target, env := targetOf(raw)
		finish := func(res mcp.Result, f *mcp.Failure) (mcp.Result, error) {
			e := auditEntry{Time: start.UTC().Format(time.RFC3339), Tool: name, Target: target, Env: env, OK: f == nil, MS: m.o.Now().Sub(start).Milliseconds(), Bytes: len(res.Text)}
			if f != nil {
				e.Code = f.Code
			}
			m.scope.audit(e)
			if f != nil {
				return mcp.Result{}, m.scrub(f)
			}
			return res, nil
		}
		if slices.Contains(callsAPI(), name) {
			if f := m.scope.allowCall(); f != nil {
				return finish(mcp.Result{}, f)
			}
		}
		ctx, cancel := context.WithTimeout(ctx, m.timeout)
		defer cancel()
		res, err := inner(ctx, raw)
		if err == nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = ctx.Err() // Before: a send cut short by the time limit came back as a bare "cancelled" result
		}
		if err != nil {
			return finish(mcp.Result{}, m.failure(ctx, name, err))
		}
		return finish(res, nil)
	}
	return t
}

// scrub removes secrets from the text of a failure.
func (m *mcpTools) scrub(f *mcp.Failure) *mcp.Failure {
	f.Message = m.mask.String(f.Message)
	for i, s := range f.Suggest {
		f.Suggest[i] = m.mask.String(s)
	}
	return f
}

// failure turns whatever a handler returned into a Failure: its own when it is one, a diagnostic list as the problems it
// holds, a time-out as one, and anything else as a failure the model cannot act on.
func (m *mcpTools) failure(ctx context.Context, tool string, err error) *mcp.Failure {
	var f *mcp.Failure
	if errors.As(err, &f) {
		return f
	}
	var le *diag.ListError
	switch {
	case errors.As(err, &le):
		return m.fromDiags(le.List)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return mcp.Fail(mcp.CodeUpstream, "%s did not finish in %d seconds and was stopped", tool, int(m.timeout.Seconds())).
			With("how", "the API may be slow or down; try again, or ask the person to raise --call-timeout")
	case errors.Is(ctx.Err(), context.Canceled):
		return mcp.Fail(mcp.CodeInternal, "the call was cancelled")
	case slices.Contains(callsAPI(), tool):
		return mcp.Fail(mcp.CodeUpstream, "%s", m.mask.String(err.Error()))
	}
	return mcp.AsFailure(err)
}

// fromDiags is a list of diagnostics as one failure: a missing request or flow is not_found, a collection that does not
// validate says so, and the first few problems are in the text.
func (m *mcpTools) fromDiags(l diag.List) *mcp.Failure {
	code := mcp.CodeInvalidCollection
	if len(l) > 0 {
		switch l[0].Code {
		case diag.CodeRequestNotFound, diag.CodeFlowNotFound:
			code = mcp.CodeNotFound
		case diag.CodeWSUnknownCollection, diag.CodeWSManyCollections:
			code = mcp.CodeOutOfScope
		}
	}
	var lines []string
	for i, d := range l {
		if i == 3 {
			lines = append(lines, fmt.Sprintf("… and %d more", len(l)-3))
			break
		}
		lines = append(lines, m.diagText(d))
	}
	f := mcp.Fail(code, "%s", strings.Join(lines, "; "))
	if code == mcp.CodeInvalidCollection {
		f = m.next(f, "flowi_validate", map[string]any{}, "lists every problem with file and line")
	}
	return f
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

// result encodes v as the tool's text, compact and scrubbed. A result over the budget is not cut: it is kept under a
// handle and described by its outline, so the model reads the part it needs with flowi_read.
func (m *mcpTools) result(label string, v any) (mcp.Result, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return mcp.Result{}, fmt.Errorf("encoding the result: %w", err)
	}
	text := m.mask.String(string(data))
	if len(text) <= m.max {
		return mcp.Result{Text: text}, nil
	}
	return m.handleResult(label, "application/json", []byte(text))
}

// handleResult keeps data under a handle and returns what the model needs to read it: size, outline and how.
func (m *mcpTools) handleResult(label, contentType string, data []byte) (mcp.Result, error) {
	handle, ok := m.blobs.Put(label, contentType, data)
	if !ok {
		return mcp.Result{}, m.next(mcp.Fail(mcp.CodeTooLarge, "%s is %d bytes, more than the %d bytes this server keeps for one result", label, len(data), mcp.MaxBlobBytes).
			With("how", "ask for less: a narrower request, a limit, or a filter"), "flowi_find", nil, "")
	}
	sh := mcp.Summarize(data, contentType)
	out := map[string]any{
		"truncated": true, "bytes": len(data), "handle": handle, "outline": sh.Outline,
		"how": "read a part with flowi_read {handle, path} (JSON Pointer or JSONPath), or {handle, offset, limit}, or {handle, grep}",
	}
	text, err := json.Marshal(out)
	if err != nil {
		return mcp.Result{}, fmt.Errorf("encoding the result: %w", err)
	}
	return mcp.Result{Text: m.mask.String(string(text))}, nil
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

// diags lists problems, errors first.
func (m *mcpTools) diags(l diag.List) []mcpDiag {
	out := make([]mcpDiag, 0, len(l))
	for _, d := range l {
		msg, hint := diag.English().Message(d)
		out = append(out, mcpDiag{Code: string(d.Code), Severity: d.Severity.String(), Message: msg, Hint: hint, File: d.File, Line: d.Pos.Line, Path: d.Path})
	}
	slices.SortStableFunc(out, func(a, b mcpDiag) int { return severityRank(a.Severity) - severityRank(b.Severity) })
	return out
}

func severityRank(s string) int {
	switch s {
	case diag.SeverityError.String():
		return 0
	case diag.SeverityWarning.String():
		return 1
	}
	return 2
}

// decodeArgs reads the arguments. The server has already checked them against the schema, so what fails here is a
// type the schema cannot say (a number out of range).
func decodeArgs(raw json.RawMessage, into any) *mcp.Failure {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return mcp.Fail(mcp.CodeInvalidArguments, "the arguments are not valid: %s", err)
	}
	return nil
}

// page returns the part of n items a call asks for: limit items from cursor, and the cursor of the next part.
func page(n, limit int, cursor string) (from, to int, next string, f *mcp.Failure) {
	if limit <= 0 {
		limit = mcpDefaultLimit
	}
	if cursor != "" {
		v, err := strconv.Atoi(cursor)
		if err != nil || v < 0 || v > n {
			return 0, 0, "", mcp.Fail(mcp.CodeInvalidArguments, "the cursor %q is not one this list gave", cursor).
				With("how", "leave cursor out to start from the first item, or pass the next_cursor of the last page")
		}
		from = v
	}
	to = min(n, from+limit)
	if to < n {
		next = strconv.Itoa(to)
	}
	return from, to, next, nil
}

// mcpLimit is the page size a call asks for: a missing, zero or negative limit is the default.
func mcpLimit(n int) int {
	if n <= 0 {
		return mcpDefaultLimit
	}
	return n
}
