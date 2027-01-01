// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/validate"
)

// authorToolset is the author toolset: flowi_create and flowi_edit. Both are previews until apply is true, both write
// through the library's own encoders and writers (so ids, layout and formatting are the app's), both refuse a name that
// could leave the collection and a value that is a credential typed out, and neither can delete anything.
type authorToolset struct {
	m *mcpTools

	mu       sync.Mutex
	reserved map[string]model.ID // the id a preview showed, by what it was made from, so apply writes the same bytes
}

// maxReservedIDs bounds the ids kept for previews that were never applied.
const maxReservedIDs = 64

// authorTools returns flowi_create and flowi_edit. A server that may not write still lists them, with no arguments and a
// description that says so: a person who switched the toolset on without --allow-writes sees why every call fails, and
// so does the model, from the first call.
func (m *mcpTools) authorTools() []mcp.Tool {
	a := &authorToolset{m: m, reserved: map[string]model.ID{}}
	create, edit := a.createProps(), a.editProps()
	createTool := mcp.Tool{Name: "flowi_create", Title: "Create a request or flow", Handler: a.create, InputSchema: mcpObj(create, "kind", "path"),
		Description: "Create a request or flow from a compact spec. Without apply it returns the file it would write and the problems it would cause; apply=true writes it. Fails with conflict if the path exists. Credentials are never written: use {{secret.name}}."}
	editTool := mcp.Tool{Name: "flowi_edit", Title: "Edit a request or flow", Destructive: true, Handler: a.edit, InputSchema: mcpObj(edit, "ops"),
		Description: "Change a request or flow with small ops (set_url, set_header, add_check, add_node, rename...). Without apply it returns a diff and a base revision; apply=true needs that base, writes, then reports problems and broken consumers. Cannot delete."}
	if m.o.AllowWrites {
		return []mcp.Tool{createTool, editTool}
	}
	why := m.scope.needWrites("flowi_create and flowi_edit change files and").Message
	for _, t := range []*mcp.Tool{&createTool, &editTool} {
		props := create
		if t.Name == "flowi_edit" {
			props = edit
		}
		t.Gated = map[string]string{}
		for name := range props {
			t.Gated[name] = why
		}
		t.InputSchema = mcpObj(map[string]any{})
		t.Description = "Unavailable: this server is read-only, so every call fails with read_only. Only the person can enable it, by starting the server with --allow-writes."
	}
	return []mcp.Tool{createTool, editTool}
}

func (a *authorToolset) createProps() map[string]any {
	strs := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	arr := func(desc string) map[string]any { return map[string]any{"type": "array", "description": desc} }
	return map[string]any{
		"kind":        map[string]any{"type": "string", "enum": []string{"request", "flow"}, "description": "what to create"},
		"path":        mcpStr("name inside the collection, like auth/ping; no .., no leading /"),
		"name":        mcpStr("display name (default: from the path)"),
		"description": mcpStr("what it is for"),
		"tags":        merge(strs, "description", "tags"),
		"status":      mcpStr("development status"),
		"method":      mcpStr("request: HTTP method (default GET)"),
		"url":         mcpStr("request: address, e.g. {{env.base_url}}/v1/ping"),
		"query":       mcpNamedPairs("request: query parameters, values may use {{with.x}}"),
		"headers":     mcpNamedPairs("request: headers, values may use {{secret.x}} or {{with.x}}, never literal credentials"),
		"body":        mcpStr("request: JSON or text body, may use {{with.x}}"),
		"auth":        mcpStr("request: name of a named authentication of the collection"),
		"checks":      merge(strs, "description", "request: assertions like status == 200"),
		"expect":      mcpStr("request: expected status like 201 or 2xx"),
		"extract":     arr("request: [{name, from: body|header|cookie|status, path, header, cookie, regex, keep}]"),
		"inputs":      arr("flow: [{name, type, default}]"),
		"outputs":     arr("flow: [{name, type, value}]"),
		"nodes":       arr("flow: steps [{id, name, request|flow, version, needs, when, with}]"),
		"apply":       map[string]any{"type": "boolean", "description": "write the file (default false: preview)"},
	}
}

func (a *authorToolset) editProps() map[string]any {
	ops := map[string]any{"type": "array", "description": "operations in order: [{op, key, value, values, with, node, extract, input, output, after}]; a wrong op lists the valid ones",
		"items": map[string]any{"type": "object"}}
	return map[string]any{
		"request": mcpStr("request path or id"),
		"flow":    mcpStr("flow path or id"),
		"version": mcpStr("request version label (default: the default one)"),
		"ops":     ops,
		"base":    mcpStr("revision from the preview; required with apply"),
		"apply":   map[string]any{"type": "boolean", "description": "write the change (default false: preview)"},
	}
}

// merge returns a copy of schema with key set to value.
func merge(schema map[string]any, key string, value any) map[string]any {
	out := make(map[string]any, len(schema)+1)
	for k, v := range schema {
		out[k] = v
	}
	out[key] = value
	return out
}

// authorOut is what both tools answer. Its first fields are what the model must read first: the problems, and for an edit
// the consumers it would break or broke.
type authorOut struct {
	Problems []mcpDiag   `json:"problems,omitempty"`
	Omitted  int         `json:"problems_omitted,omitempty"`
	Broken   []brokenOut `json:"broken_consumers,omitempty"`
	Applied  bool        `json:"applied"`
	Kind     string      `json:"kind"`
	Path     string      `json:"path"`
	File     string      `json:"file,omitempty"`
	RenameOf string      `json:"renamed_from,omitempty"`
	Base     string      `json:"base,omitempty"`     // edit preview: the revision to pass back with apply
	Revision string      `json:"revision,omitempty"` // the file after the change
	Changed  *bool       `json:"changed,omitempty"`
	Content  string      `json:"content,omitempty"` // create preview: the file
	Diff     string      `json:"diff,omitempty"`    // edit preview: the change
	Handle   string      `json:"handle,omitempty"`
	Bytes    int         `json:"bytes,omitempty"`
	Outline  any         `json:"outline,omitempty"`
	Others   int         `json:"errors_elsewhere,omitempty"`
	Note     string      `json:"note,omitempty"`
	Next     []mcp.Next  `json:"next,omitempty"`
}

type brokenOut struct {
	Flow    string `json:"flow,omitempty"`
	Node    string `json:"node,omitempty"`
	Hook    string `json:"hook,omitempty"`
	Version string `json:"version,omitempty"`
	Reason  string `json:"reason,omitempty"`
	New     bool   `json:"new,omitempty"`
}

// maxListed bounds the problems and consumers one answer lists.
const maxListed = 15

// revisionOf is the short fingerprint of a file's bytes that previews hand out as base.
func revisionOf(data []byte) string {
	sum := FileSum(data)
	if sum == "" {
		return ""
	}
	return sum[:16]
}

// sameRevision says whether base names the revision rev: a prefix of at least 8 characters is enough.
func sameRevision(base, rev string) bool { return len(base) >= 8 && strings.HasPrefix(rev, base) }

// show puts text in the answer when it is small enough, and otherwise keeps it under a handle with its outline.
func (a *authorToolset) show(out *authorOut, label, contentType, text string, asDiff bool) {
	masked := a.m.mask.String(text)
	if len(masked) <= a.m.max/2 {
		if asDiff {
			out.Diff = masked
		} else {
			out.Content = masked
		}
		return
	}
	handle, ok := a.m.blobs.Put(label, contentType, []byte(masked))
	out.Bytes = len(masked)
	if !ok {
		out.Note = "too large to keep or show; narrow the change"
		return
	}
	out.Handle = handle
	out.Outline = mcp.Summarize([]byte(masked), contentType).Outline
	out.Note = strings.TrimSpace(out.Note + " The text is over the output budget: read it with flowi_read {handle, offset, limit}.")
}

// fail turns an error of a library write into the failure a model can act on.
func (a *authorToolset) fail(err error) error {
	var le *diag.ListError
	if !errors.As(err, &le) || len(le.List) == 0 {
		return err
	}
	d := le.List[0]
	msg, hint := diag.English().Message(d)
	switch d.Code {
	case diag.CodeWriteChangedOnDisk:
		return a.m.next(mcp.Fail(mcp.CodeConflict, "%s", msg), "flowi_get", nil, "read the file again, then preview the edit again")
	case diag.CodeWriteDropsComments:
		return mcp.Fail(mcp.CodeNeedsConfirm, "%s", msg).With("how", "this tool never drops comments; the person edits the file by hand, or saves it from the app after confirming")
	case diag.CodeWriteRequestPath, diag.CodeWriteMovePath:
		if strings.Contains(msg, "already exists") {
			return mcp.Fail(mcp.CodeConflict, "%s", msg).With("how", "choose another path, or change the existing one with flowi_edit")
		}
		return mcp.Fail(mcp.CodeInvalidArguments, "%s", msg).With("how", hint)
	}
	return err
}

// problemKey identifies a problem for the comparison of a collection before and after a change.
func problemKey(d diag.Diagnostic) string {
	keys := make([]string, 0, len(d.Args))
	for k, v := range d.Args {
		keys = append(keys, k+"="+v)
	}
	slices.Sort(keys)
	return string(d.Code) + "|" + d.File + "|" + d.Path + "|" + strings.Join(keys, ",")
}

// newProblems are the problems of after that before did not have: what a change would cause.
func newProblems(before, after diag.List) diag.List {
	had := map[string]bool{}
	for _, d := range before {
		had[problemKey(d)] = true
	}
	var out diag.List
	for _, d := range after {
		if !had[problemKey(d)] {
			out = append(out, d)
		}
	}
	return out
}

// validateWith validates every mounted collection with c in place of the one of its id: the collection as it would be.
func (w *Workspace) validateWith(c model.Collection) diag.List {
	w.mu.RLock()
	defer w.mu.RUnlock()
	cs := slices.Clone(w.collections)
	for i := range cs {
		if cs[i].Manifest.ID == c.Manifest.ID {
			cs[i] = c
		}
	}
	structural := validate.Validate(validate.Target{Collections: cs, AllowDatasetWrites: w.allowDatasetWrites(), DatasetReadOnly: w.datasetReadOnly()})
	return slices.Concat(structural, w.contractWarnings(cs))
}

// listProblems puts the problems in the answer, errors first, and counts what it left out.
func (a *authorToolset) listProblems(out *authorOut, l diag.List) {
	all := a.m.diags(l)
	if len(all) > maxListed {
		out.Omitted = len(all) - maxListed
		all = all[:maxListed]
	}
	out.Problems = all
}

// refuseErrors is the failure of an apply that would leave the collection with errors it did not have.
func (a *authorToolset) refuseErrors(l diag.List) *mcp.Failure {
	var errs diag.List
	for _, d := range l {
		if d.Severity == diag.SeverityError {
			errs = append(errs, d)
		}
	}
	shown := a.m.diags(errs)
	if len(shown) > 5 {
		shown = shown[:5]
	}
	return mcp.Fail(mcp.CodeInvalidArguments, "this would leave the collection with %d error(s) it does not have now, so nothing was written; the first: %s", len(errs), shown[0].Message).
		With("problems", shown).With("how", "fix the spec and call again; the preview (apply false) lists every problem")
}

// currentFile reads the file of an existing entity, refusing one reached through a link.
func currentFile(c model.Collection, file string) ([]byte, *mcp.Failure) {
	if f := confineToCollection(c.Root, file); f != nil {
		return nil, f
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, mcp.Fail(mcp.CodeNotFound, "the file is not there any more; the collection changed on disk")
	}
	return data, nil
}

// relFile is the file's name inside the collection, slash-separated: what the model is shown instead of a path on disk.
func relFile(c model.Collection, file string) string {
	rel, err := filepath.Rel(c.Root, file)
	if err != nil {
		return filepath.Base(file)
	}
	return filepath.ToSlash(rel)
}

// reserveID returns the id a spec gets: the one an earlier call with the same spec reserved, or a new one that is kept
// for the next call, so a preview and its apply write the same bytes.
func (a *authorToolset) reserveID(key string) model.ID {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id, ok := a.reserved[key]; ok {
		return id
	}
	if len(a.reserved) >= maxReservedIDs {
		a.reserved = map[string]model.ID{}
	}
	id := a.m.w.newID()
	a.reserved[key] = id
	return id
}

// release forgets the id a preview reserved, once its file is written.
func (a *authorToolset) release(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.reserved, key)
}

func specKey(s authorSpec, path string) string {
	s.Apply = false
	s.Path = path
	data, _ := json.Marshal(s) // a struct of strings and maps always encodes
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (a *authorToolset) create(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	m := a.m
	if f := m.scope.needWrites("flowi_create"); f != nil {
		return mcp.Result{}, f
	}
	var s authorSpec
	if f := decodeSpec("flowi_create", raw, &s); f != nil {
		return mcp.Result{}, f
	}
	kind := authorKind(s.Kind)
	if kind != kindRequest && kind != kindFlow {
		return mcp.Result{}, mcp.Fail(mcp.CodeInvalidArguments, "kind is request or flow, not %q", s.Kind).Suggesting("request", "flow")
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	plan, f := a.planCreate(c, kind, s)
	if f != nil {
		return mcp.Result{}, f
	}
	out := authorOut{Kind: s.Kind, Path: plan.path, File: relFile(c, plan.file), Revision: revisionOf(plan.data)}
	a.listProblems(&out, plan.problems)
	if !s.Apply {
		a.show(&out, "file of "+plan.path, "application/yaml", string(plan.data), false)
		out.Note = strings.TrimSpace(out.Note + " Nothing was written: call again with the same arguments and apply=true.")
		return m.result("preview of "+plan.path, out)
	}
	if plan.problems.HasErrors() {
		return mcp.Result{}, a.refuseErrors(plan.problems)
	}
	if err := a.writeNew(c, plan, kind); err != nil {
		return mcp.Result{}, a.fail(err)
	}
	a.release(plan.key)
	out.Applied = true
	a.afterWrite(&out, plan.file, kindOf(kind), plan.path)
	return m.result("created "+plan.path, out)
}

func kindOf(k authorKind) string { return string(k) }

// createPlan is everything known before a new file is written: the file, its bytes, and what it would break.
type createPlan struct {
	path     string
	file     string
	data     []byte
	key      string
	id       model.ID
	problems diag.List
}

func (a *authorToolset) planCreate(c model.Collection, kind authorKind, s authorSpec) (createPlan, *mcp.Failure) {
	path, fail := cleanAuthorPath(kind, s.Path)
	if fail != nil {
		return createPlan{}, fail
	}
	path, name := pathForName(path)
	if detail := requestPathProblem(path); detail != "" {
		return createPlan{}, mcp.Fail(mcp.CodeInvalidArguments, "cannot create %s %q: %s", kind, path, detail).With("how", "use letters, digits, '.', '_' or '-' in each part")
	}
	file := filepath.Join(c.Root, kind.tree(), filepath.FromSlash(path)+kind.suffix())
	if fail := confineToCollection(c.Root, file); fail != nil {
		return createPlan{}, fail
	}
	if _, err := os.Lstat(file); err == nil {
		return createPlan{}, a.m.next(mcp.Fail(mcp.CodeConflict, "%s %q already exists; flowi_create never overwrites", kind, path).
			Suggesting(path), "flowi_edit", map[string]any{string(kind): path}, "change the existing one with small ops")
	}
	plan := createPlan{path: path, file: file, key: specKey(s, path)}
	plan.id = a.reserveID(plan.key)
	if s.Name == "" {
		s.Name = name
	}
	var after model.Collection
	var err error
	switch kind {
	case kindRequest:
		r, fail := a.requestFromSpec(c, s, path)
		if fail != nil {
			return plan, fail
		}
		r.ID, r.File = plan.id, file
		plan.data, err = a.m.w.store.EncodeRequest(r)
		after = c
		after.Requests = append(slices.Clone(c.Requests), r)
	default:
		fl, fail := a.flowFromSpec(c, s, path)
		if fail != nil {
			return plan, fail
		}
		fl.ID, fl.File = plan.id, file
		plan.data, err = a.m.w.store.EncodeFlow(c, fl)
		after = c
		after.Flows = append(slices.Clone(c.Flows), fl)
	}
	if err != nil {
		return plan, mcp.Fail(mcp.CodeInvalidArguments, "that spec cannot be written as a file: %s", err)
	}
	plan.problems = newProblems(a.m.w.validateWith(c), a.m.w.validateWith(after))
	return plan, nil
}

// writeNew writes a new file once, under the collection's write lock, and refuses to replace one that appeared since the
// preview. It is the creating half of Requests.New and Flows.New, with the id the preview showed.
func (a *authorToolset) writeNew(c model.Collection, plan createPlan, kind authorKind) error {
	w := a.m.w
	defer w.lockCollection(c.Manifest.ID)()
	if _, err := os.Lstat(plan.file); err == nil {
		return diag.List{diag.New(diag.CodeWriteRequestPath, diag.Location{File: plan.file}, map[string]string{"path": plan.path, "detail": "it already exists"})}.Err()
	}
	if err := w.writeAndReloadLocked(c.Manifest.ID, plan.file, plan.data, SaveOptions{}); err != nil {
		return err
	}
	activity := activityRequest
	if kind == kindFlow {
		activity = activityFlow
	}
	w.noteOrigin(c.Manifest.ID, activity, plan.id, OriginCreated, "")
	return nil
}

// afterWrite fills what a write answers: the problems of the written file first (the validator ran on the result), the
// errors that are elsewhere, the revision on disk and what to do next.
func (a *authorToolset) afterWrite(out *authorOut, file, kind, path string) {
	all := a.m.w.Maintenance().Validate()
	var mine, others diag.List
	for _, d := range all {
		switch {
		case d.File == file:
			mine = append(mine, d)
		case d.Severity == diag.SeverityError:
			others = append(others, d)
		}
	}
	a.listProblems(out, mine)
	out.Others = len(others)
	if data, err := os.ReadFile(file); err == nil {
		out.Revision = revisionOf(data)
		out.Bytes = len(data)
	}
	out.Note = "Written. The file on disk is the one the preview showed."
	if kind == string(kindRequest) {
		out.Next = a.nextCalls(map[string]any{"request": path}, "flowi_send", "send it to see it work")
	} else {
		out.Next = a.nextCalls(map[string]any{"flow": path}, "flowi_run_flow", "run it to see it work")
	}
	if len(out.Problems) > 0 || out.Others > 0 {
		out.Next = append([]mcp.Next{{Tool: "flowi_validate", Why: "list every problem with file and line"}}, out.Next...)
	}
	out.Next = a.onlyOn(out.Next)
}

func (a *authorToolset) nextCalls(args map[string]any, tool, why string) []mcp.Next {
	return []mcp.Next{{Tool: tool, Args: args, Why: why}}
}

// onlyOn keeps the suggestions for tools that are on: a model must not be pointed at a call it cannot make.
func (a *authorToolset) onlyOn(list []mcp.Next) []mcp.Next {
	out := list[:0]
	for _, n := range list {
		if a.m.has(n.Tool) {
			out = append(out, n)
		}
	}
	return out
}
