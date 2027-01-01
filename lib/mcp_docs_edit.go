// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/notebook"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// mcpMaxCellText is the most Markdown one cell takes from a call: a notebook is read by people, in pieces.
const mcpMaxCellText = 64 << 10

func (m *mcpTools) notebookEditTool() mcp.Tool {
	return mcp.Tool{Name: "flowi_notebook_edit", Title: "Edit a notebook", Destructive: true, Handler: m.notebookEdit,
		InputSchema: mcpObj(map[string]any{
			"notebook": mcpStr("notebook name (guides/start)"),
			"op":       mcpEnum("what to do", "create", "add", "replace", "move"),
			"kind":     mcpEnum("add: kind of the cell", "markdown", "request", "flow"),
			"cell":     mcpInt("cell to replace or move"),
			"after":    mcpInt("put it after this cell; -1 first; omit for last"),
			"text":     mcpStr("Markdown of the cell"),
			"title":    mcpStr("title of a new notebook"),
			"target":   mcpStr("request or flow path to run"),
			"as":       mcpStr("block name, used as {{blocks.NAME.key}}"),
			"env":      m.envProp(),
			"version":  mcpStr("request version"),
			"with":     mcpPairs(),
			"expect":   mcpStr("status expected, as 200 or 2xx"),
			"assert":   mcpStrings("check lines, as status == 200"),
			"apply":    mcpBool("write it; default false only shows the diff"),
			"base":     mcpStr("revision flowi_notebook gave; needed to apply"),
		}, "notebook", "op"),
		Description: "Edit a notebook by cell: create it, or add, replace or move Markdown, request and flow cells. Shows the diff unless apply=true, which needs base (the revision read) and fails with conflict if the file changed. Never deletes. Credentials must be {{secret.name}}, never literal."}
}

type notebookEditArgs struct {
	Notebook, Op, Kind, Text, Title, Target, Base string
	As, Env, Version, Expect                      *string
	With                                          map[string]string
	Assert                                        []string
	Cell, After                                   *int
	Apply                                         bool
}

// docsEditPlan is a change worked out and checked, before anything is written.
type docsEditPlan struct {
	name, oldText, newText string
	create                 bool
	changed                []int    // the cells of the new page that this edit wrote
	filled                 []string // values a new block was given from what its request needs
}

func (m *mcpTools) notebookEdit(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a notebookEditArgs
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	if a.Apply {
		if f := m.scope.needWrites("editing a notebook"); f != nil {
			return mcp.Result{}, f
		}
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	plan, f := m.planEdit(c, a)
	if f != nil {
		return mcp.Result{}, f
	}
	diff, added, removed := lineDiff(plan.oldText, plan.newText)
	out := map[string]any{"applied": false, "notebook": plan.name, "new_revision": docsRevisionOf(plan.newText), "added_lines": added, "removed_lines": removed}
	if !plan.create {
		out["revision"] = docsRevisionOf(plan.oldText)
	}
	if len(plan.changed) > 0 {
		out["changed_cells"] = plan.changed
	}
	if len(plan.filled) > 0 {
		out["filled"] = plan.filled // values the request needs, given from its defaults or the cells above
	}
	if w := newWarnings(plan.oldText, plan.newText); len(w) > 0 {
		out["warnings"] = w
	}
	m.putDiff(out, plan.name, diff)
	if !a.Apply {
		out["how"] = "nothing was written: call again with the same arguments and apply=true" + baseHint(plan)
		return m.result("preview of "+plan.name, out)
	}
	if f := m.writeNotebook(c, plan); f != nil {
		return mcp.Result{}, f
	}
	out["applied"] = true
	out["revision"] = docsRevisionOf(plan.newText)
	delete(out, "new_revision")
	delete(out, "how")
	m.afterWrite(out, plan)
	return m.result("edit of "+plan.name, out)
}

func baseHint(p docsEditPlan) string {
	if p.create {
		return ""
	}
	return " and base=" + docsRevisionOf(p.oldText)
}

// putDiff adds the diff to the result: inline when it is small, otherwise kept under a handle with its first lines.
func (m *mcpTools) putDiff(out map[string]any, name, diff string) {
	if len(diff) <= mcpInlineBody {
		out["diff"] = diff
		return
	}
	lines := strings.SplitAfter(diff, "\n")
	out["diff_head"] = strings.Join(lines[:min(len(lines), 20)], "")
	out["diff_bytes"] = len(diff)
	if handle, ok := m.blobs.Put("diff of "+name, "text/plain", []byte(diff)); ok {
		out["diff_handle"] = handle
	}
}

// afterWrite adds what the person needs after a write: whether the collection still validates, and what to do next.
func (m *mcpTools) afterWrite(out map[string]any, plan docsEditPlan) {
	errs := 0
	for _, d := range m.w.Maintenance().Validate() {
		if d.Severity.String() == "error" {
			errs++
		}
	}
	if errs > 0 {
		out["collection_errors"] = errs
		if m.has("flowi_validate") {
			out["how"] = "the collection has problems: flowi_validate lists them"
		}
		return
	}
	if m.has("flowi_notebook_run") && !plan.create {
		out["how"] = "flowi_notebook_run {notebook} runs it"
	}
}

// planEdit works out the new text of the notebook and checks it, so that what is previewed is what would be written.
func (m *mcpTools) planEdit(c model.Collection, a notebookEditArgs) (docsEditPlan, *mcp.Failure) {
	if a.Op == "create" {
		return m.planCreate(c, a)
	}
	ref, f := m.readNotebook(c, a.Notebook)
	if f != nil {
		return docsEditPlan{}, f
	}
	if f := m.checkNotebookPath(c.Manifest.ID, ref.Name); f != nil {
		return docsEditPlan{}, f
	}
	if f := m.checkBase(ref, a); f != nil {
		return docsEditPlan{}, f
	}
	cells := notebook.Parse(ref.Text).Cells()
	var (
		edit cellEdit
		err  *mcp.Failure
	)
	switch a.Op {
	case "add":
		edit, err = m.addCell(c, a, ref.Text, cells)
	case "replace":
		edit, err = m.replaceCell(c, a, ref.Text, cells)
	default:
		edit, err = moveCell(a, cells)
	}
	if err != nil {
		return docsEditPlan{}, err
	}
	next := notebook.Join(edit.cells, tidyOf(edit.orig))
	if f := checkEdited(ref.Text, next, edit); f != nil {
		return docsEditPlan{}, f
	}
	return docsEditPlan{name: ref.Name, oldText: ref.Text, newText: next, changed: edit.changed, filled: edit.filled}, nil
}

// checkBase refuses an edit of a page that is not the one the model read: apply names the revision it read, and a preview
// that names one is told early.
func (m *mcpTools) checkBase(ref notebookRef, a notebookEditArgs) *mcp.Failure {
	switch {
	case a.Base != "" && a.Base != ref.Revision:
		f := mcp.Fail(mcp.CodeConflict, "%s changed since revision %s (it is now %s): read it again and redo the edit", ref.Name, a.Base, ref.Revision)
		return m.next(f, "flowi_notebook", map[string]any{"notebook": ref.Name}, "read the current cells and revision")
	case a.Apply && a.Base == "":
		f := mcp.Fail(mcp.CodeInvalidArguments, "apply needs base: the revision of %s that the diff was made against (%s)", ref.Name, ref.Revision)
		return m.next(f, "flowi_notebook", map[string]any{"notebook": ref.Name}, "read it, and pass its revision as base")
	}
	return nil
}

func (m *mcpTools) planCreate(c model.Collection, a notebookEditArgs) (docsEditPlan, *mcp.Failure) {
	name, f := cleanNotebookName(a.Notebook)
	if f != nil {
		return docsEditPlan{}, f
	}
	list, err := m.notebookNames(c)
	if err != nil {
		return docsEditPlan{}, mcp.AsFailure(err)
	}
	if i := slices.IndexFunc(list, func(n NotebookInfo) bool { return n.Name == name }); i >= 0 {
		f := mcp.Fail(mcp.CodeConflict, "the notebook %q already exists", name)
		return docsEditPlan{}, m.next(f, "flowi_notebook", map[string]any{"notebook": name}, "read it, then add or replace cells")
	}
	if f := m.checkNotebookPath(c.Manifest.ID, name); f != nil {
		return docsEditPlan{}, f
	}
	title := strings.TrimSpace(a.Title)
	if title == "" {
		title = path.Base(name)
	}
	if f := m.refuseCredentialText("the title", title); f != nil {
		return docsEditPlan{}, f
	}
	return docsEditPlan{name: name, create: true, newText: "# " + title + "\n\n" + newIntro(NotebookBlank, nil) + "\n", changed: []int{0}}, nil
}

// cellEdit is the cells of the page after an edit, and where each came from: orig is the index of the cell in the old page,
// or -1 for a cell this edit wrote.
type cellEdit struct {
	cells   []notebook.Cell
	orig    []int
	changed []int
	filled  []string
	// blocks is how many blocks the new page must have: a block written into a Markdown cell would change it.
	blocks int
}

func originals(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func countBlocks(cells []notebook.Cell) int {
	n := 0
	for _, c := range cells {
		if c.Block != nil {
			n++
		}
	}
	return n
}

// tidyOf says which cells need a blank line before them: those this edit wrote, and those it put next to a cell they were
// not next to.
func tidyOf(orig []int) []bool {
	tidy := make([]bool, len(orig))
	for i := 1; i < len(orig); i++ {
		tidy[i] = orig[i] < 0 || orig[i-1] < 0 || orig[i] != orig[i-1]+1
	}
	return tidy
}

func (m *mcpTools) addCell(c model.Collection, a notebookEditArgs, text string, cells []notebook.Cell) (cellEdit, *mcp.Failure) {
	pos := len(cells)
	if a.After != nil {
		if *a.After < -1 || *a.After >= len(cells) {
			return cellEdit{}, cellRangeFailure(a.Notebook, "after", *a.After, len(cells), -1)
		}
		pos = *a.After + 1
	}
	if a.Kind == "" {
		return cellEdit{}, mcp.Fail(mcp.CodeInvalidArguments, "add needs kind: markdown, request or flow").Suggesting("markdown", "request", "flow")
	}
	nc, filled, f := m.newCell(c, a, a.Kind, nil, text, countBlocks(cells[:pos]))
	if f != nil {
		return cellEdit{}, f
	}
	out := cellEdit{filled: filled, changed: []int{pos}, blocks: countBlocks(cells)}
	if nc.Block != nil {
		out.blocks++
	}
	out.cells = slices.Insert(slices.Clone(cells), pos, nc)
	out.orig = slices.Insert(originals(len(cells)), pos, -1)
	return out, nil
}

func (m *mcpTools) replaceCell(c model.Collection, a notebookEditArgs, text string, cells []notebook.Cell) (cellEdit, *mcp.Failure) {
	if a.Cell == nil {
		return cellEdit{}, mcp.Fail(mcp.CodeInvalidArguments, "replace needs cell: the index of the cell to replace")
	}
	i := *a.Cell
	if i < 0 || i >= len(cells) {
		return cellEdit{}, cellRangeFailure(a.Notebook, "cell", i, len(cells), 0)
	}
	old := cells[i]
	kind := cmpKind(old)
	if a.Kind != "" && a.Kind != kind {
		if old.Block != nil && a.Kind == "markdown" {
			return cellEdit{}, mcp.Fail(mcp.CodeInvalidArguments, "cell %d is a %s cell: it cannot be turned into Markdown, which would delete it; no tool deletes", i, kind)
		}
		kind = a.Kind
	}
	nc, filled, f := m.newCell(c, a, kind, &old, text, countBlocks(cells[:i]))
	if f != nil {
		return cellEdit{}, f
	}
	out := cellEdit{filled: filled, changed: []int{i}, cells: slices.Clone(cells), orig: originals(len(cells)), blocks: countBlocks(cells)}
	out.cells[i] = nc
	if (old.Block == nil) != (nc.Block == nil) {
		out.orig[i] = -1
		out.blocks++
	}
	return out, nil
}

func cmpKind(c notebook.Cell) string {
	if c.Block == nil {
		return "markdown"
	}
	return c.Block.Kind()
}

func moveCell(a notebookEditArgs, cells []notebook.Cell) (cellEdit, *mcp.Failure) {
	if a.Cell == nil {
		return cellEdit{}, mcp.Fail(mcp.CodeInvalidArguments, "move needs cell: the index of the cell to move")
	}
	i := *a.Cell
	if i < 0 || i >= len(cells) {
		return cellEdit{}, cellRangeFailure(a.Notebook, "cell", i, len(cells), 0)
	}
	dest := len(cells) - 1 // the index in the page without the cell: the end
	if a.After != nil {
		k := *a.After
		if k < -1 || k >= len(cells) {
			return cellEdit{}, cellRangeFailure(a.Notebook, "after", k, len(cells), -1)
		}
		switch {
		case k == i:
			return cellEdit{}, mcp.Fail(mcp.CodeInvalidArguments, "cell %d cannot be moved after itself", i)
		case k < i:
			dest = k + 1
		default:
			dest = k
		}
	}
	if dest == i {
		return cellEdit{}, mcp.Fail(mcp.CodeInvalidArguments, "cell %d is already there: nothing would change", i)
	}
	rest := slices.Delete(slices.Clone(cells), i, i+1)
	orig := slices.Delete(originals(len(cells)), i, i+1)
	return cellEdit{cells: slices.Insert(rest, dest, cells[i]), orig: slices.Insert(orig, dest, i), changed: []int{dest}, blocks: countBlocks(cells)}, nil
}

func cellRangeFailure(name, field string, got, n, lowest int) *mcp.Failure {
	return mcp.Fail(mcp.CodeInvalidArguments, "%s: %d is not a cell of %s (it has %d cells, %d to %d)", field, got, name, n, lowest, n-1).
		With("cells", n)
}

// checkEdited reads the new page back and refuses an edit that did not become what it said: a Markdown cell that held a
// block of its own, a block that cannot run, or one that forges a saved result.
func checkEdited(oldText, next string, edit cellEdit) *mcp.Failure {
	if strings.Contains(next, "flowi:result") && strings.Count(next, "flowi:result") > strings.Count(oldText, "flowi:result") {
		return mcp.Fail(mcp.CodeInvalidArguments, "the text holds the marker of a saved result: results are written by a run, not by hand")
	}
	blocks := notebook.Parse(next).Blocks()
	if len(blocks) != edit.blocks {
		return mcp.Fail(mcp.CodeInvalidArguments, "the page would have %d blocks, not %d: the Markdown holds a ```flowi fence", len(blocks), edit.blocks).
			With("how", "write a block as a request or flow cell (kind, target, with), not as Markdown")
	}
	before := notebook.Parse(oldText).Blocks()
	for _, b := range blocks {
		if b.Problem == "" {
			continue
		}
		known := slices.ContainsFunc(before, func(o notebook.Block) bool { return o.Problem == b.Problem })
		if !known {
			return mcp.Fail(mcp.CodeInvalidArguments, "the block at line %d cannot run: %s", b.Line, b.Problem)
		}
	}
	return nil
}

// newCell makes the cell an add or a replace writes. old is the cell being replaced, nil for an add; above is how many
// blocks are above it, which is what its values may use.
func (m *mcpTools) newCell(c model.Collection, a notebookEditArgs, kind string, old *notebook.Cell, text string, above int) (notebook.Cell, []string, *mcp.Failure) {
	if kind == "markdown" {
		cell, f := m.markdownCell(a, old)
		return cell, nil, f
	}
	if a.Text != "" {
		return notebook.Cell{}, nil, mcp.Fail(mcp.CodeInvalidArguments, "text is for a Markdown cell; a %s cell takes target, with, expect and assert", kind)
	}
	var oldBlock *notebook.Block
	if old != nil && old.Block != nil {
		oldBlock = old.Block
	}
	b, filled, f := m.buildBlock(c, a, kind, oldBlock, text, above)
	if f != nil {
		return notebook.Cell{}, nil, f
	}
	if old != nil && old.Block != nil {
		return old.WithBlock(b), filled, nil
	}
	return notebook.BlockCell(b), filled, nil
}

func (m *mcpTools) markdownCell(a notebookEditArgs, old *notebook.Cell) (notebook.Cell, *mcp.Failure) {
	if a.Target != "" || a.With != nil || a.As != nil || a.Env != nil || a.Version != nil || a.Expect != nil || a.Assert != nil {
		return notebook.Cell{}, mcp.Fail(mcp.CodeInvalidArguments, "a Markdown cell takes only text; target, with, as, env, version, expect and assert are for a request or flow cell")
	}
	text := strings.TrimSpace(a.Text)
	switch {
	case text == "":
		return notebook.Cell{}, mcp.Fail(mcp.CodeInvalidArguments, "a Markdown cell needs text (an empty one would delete the cell, and no tool deletes)")
	case len(text) > mcpMaxCellText:
		return notebook.Cell{}, mcp.Fail(mcp.CodeTooLarge, "the text is %d bytes; a cell takes at most %d: split it into cells", len(text), mcpMaxCellText)
	}
	if f := m.refuseCredentialText("the text", text); f != nil {
		return notebook.Cell{}, f
	}
	if old == nil || old.Block != nil {
		return notebook.MarkdownCell(text), nil
	}
	// The blank lines around the text it replaces stay, so the page keeps its shape.
	lead := old.Text[:len(old.Text)-len(strings.TrimLeft(old.Text, "\r\n"))]
	trail := old.Text[len(strings.TrimRight(old.Text, "\r\n")):]
	return notebook.Cell{Text: lead + text + cmpTrail(trail)}, nil
}

func cmpTrail(trail string) string {
	if trail == "" {
		return "\n"
	}
	return trail
}

// buildBlock writes the block of an add or a replace. A replace keeps what it is not told to change, as long as the cell
// still runs the same thing; a block for something new is given what its request or flow needs.
func (m *mcpTools) buildBlock(c model.Collection, a notebookEditArgs, kind string, old *notebook.Block, text string, above int) (notebook.Block, []string, *mcp.Failure) {
	target := a.Target
	if target == "" && old != nil && old.Kind() == kind {
		target = old.Target()
	}
	if target == "" {
		return notebook.Block{}, nil, mcp.Fail(mcp.CodeInvalidArguments, "a %s cell needs target: the path of the %s to run", kind, kind)
	}
	found, f := m.canonicalTarget(c, kind, target)
	if f != nil {
		return notebook.Block{}, nil, f
	}
	same := old != nil && old.Kind() == kind && old.Target() == found
	var b notebook.Block
	if same {
		b = *old
	}
	b.Index, b.Line, b.Problem = 0, 0, ""
	if old != nil {
		b.Number = old.Number // where the page counts from is the page's, whatever the block now runs
	}
	values := map[string]string(nil)
	if same {
		values = old.With
		if kind == "flow" {
			values = old.Inputs
		}
	}
	var filled []string
	if !same {
		values, filled = m.blockDefaults(c, text, kind, found, above)
	}
	if a.With != nil {
		if values == nil || !same {
			values = copyPairs(values)
		} else {
			values = map[string]string{}
		}
		for k, v := range a.With {
			values[k] = v
		}
	}
	b.Request, b.Flow, b.With, b.Inputs = "", "", nil, nil
	if kind == "flow" {
		b.Flow, b.Inputs = found, values
	} else {
		b.Request, b.With = found, values
	}
	if f := m.applyBlockFields(c, &b, a); f != nil {
		return notebook.Block{}, nil, f
	}
	return b, filled, m.refuseBlockCredentials(b)
}

// copyPairs copies m, and is an empty map for nil.
func copyPairs(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// applyBlockFields sets the fields the call gave: an omitted field is left as it was, an empty one clears it.
func (m *mcpTools) applyBlockFields(c model.Collection, b *notebook.Block, a notebookEditArgs) *mcp.Failure {
	if a.As != nil {
		b.Name = strings.TrimSpace(*a.As)
	}
	if a.Version != nil {
		b.Version = strings.TrimSpace(*a.Version)
	}
	if a.Expect != nil {
		b.Expect = strings.TrimSpace(*a.Expect)
	}
	if a.Assert != nil {
		b.Assert = a.Assert
	}
	if a.Env != nil {
		b.Env = strings.TrimSpace(*a.Env)
	}
	if b.Env != "" {
		// A block's env wins over the call's, so the person's allowlist is held to it here and again when it runs.
		if _, f := m.scope.env(c, b.Env); f != nil {
			return f
		}
	}
	if b.Flow != "" && (b.Expect != "" || len(b.Assert) > 0) {
		return mcp.Fail(mcp.CodeInvalidArguments, "a flow has no response to check: expect and assert are for a request cell")
	}
	return nil
}

// canonicalTarget finds the request or flow a block runs and returns its path, so a block holds a path whatever the model gave.
func (m *mcpTools) canonicalTarget(c model.Collection, kind, ref string) (string, *mcp.Failure) {
	if kind == "flow" {
		t, f := m.flow(c, ref)
		if f != nil {
			return "", f
		}
		if i := slices.IndexFunc(c.Flows, func(fl model.Flow) bool { return fl.ID == t.Flow }); i >= 0 {
			return c.Flows[i].Path, nil
		}
		return ref, nil
	}
	t, f := m.request(c, ref)
	if f != nil {
		return "", f
	}
	if i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == t.Request }); i >= 0 {
		return c.Requests[i].Path, nil
	}
	return ref, nil
}

// blockDefaults gives a new block the values its request or flow needs: its own default, or what a block above it leaves.
func (m *mcpTools) blockDefaults(c model.Collection, text, kind, target string, above int) (map[string]string, []string) {
	needs, err := m.w.Notebooks().NeedsIn(c.Manifest.ID, text, kind, target, above)
	if err != nil {
		return nil, nil // the target was found a moment ago; if it cannot be read, the block is written without values
	}
	values := map[string]string{}
	var filled []string
	for _, n := range needs {
		if n.FromEnv && len(n.Suggest) == 0 {
			continue
		}
		v := n.Default
		if len(n.Suggest) > 0 {
			v = n.Suggest[len(n.Suggest)-1]
		}
		values[n.Name] = v
		filled = append(filled, n.Name)
	}
	if len(values) == 0 {
		return nil, nil
	}
	return values, filled
}

// A notebook is a file in a collection that is committed. A literal credential in it is refused, whatever it is called:
// a reference to the vault says where the value comes from and is not the value.

func credentialShapes() []*regexp.Regexp {
	return []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+[A-Za-z0-9._~+/=-]*\d[A-Za-z0-9._~+/=-]{7,}`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\b(?:ghp|gho|ghs|github_pat)_[A-Za-z0-9_]{20,}`),
		regexp.MustCompile(`\bsk_(?:live|test)_[A-Za-z0-9]{16,}`),
		regexp.MustCompile(`\bxox[abp]-[A-Za-z0-9-]{10,}`),
	}
}

// looksLikeLiteralCredential says whether a value written into a notebook is a credential and not a reference to one.
func (m *mcpTools) looksLikeLiteralCredential(key, value string) bool {
	if value == "" || strings.Contains(value, "{{") {
		return false
	}
	if key != "" && engine.LooksLikeCredential(key) {
		return true
	}
	if m.mask.String(value) != value {
		return true // a secret this server knows
	}
	return slices.ContainsFunc(credentialShapes(), func(re *regexp.Regexp) bool { return re.MatchString(value) })
}

func credentialFailure(where string) *mcp.Failure {
	return mcp.Fail(mcp.CodeInvalidArguments, "%s holds what looks like a literal credential; a notebook is a file in a committed collection, so it is not written", where).
		With("how", "write a reference instead: {{secret.name}} for a secret of the vault, or {{env.name}} for an environment value").
		Suggesting("{{secret.name}}", "{{env.name}}")
}

func (m *mcpTools) refuseCredentialText(where, text string) *mcp.Failure {
	for _, line := range strings.Split(text, "\n") {
		if m.looksLikeLiteralCredential("", line) {
			return credentialFailure(where)
		}
	}
	return nil
}

func (m *mcpTools) refuseBlockCredentials(b notebook.Block) *mcp.Failure {
	values := b.With
	if b.Flow != "" {
		values = b.Inputs
	}
	for k, v := range values {
		if m.looksLikeLiteralCredential(k, v) {
			return credentialFailure("the value of " + k)
		}
	}
	for _, line := range append([]string{b.Expect}, b.Assert...) {
		if m.looksLikeLiteralCredential("", line) {
			return credentialFailure("a check")
		}
	}
	return nil
}

// checkNotebookPath refuses a name whose file or folders include a link: a link could lead a write out of the collection,
// or onto a file that is not a notebook.
func (m *mcpTools) checkNotebookPath(collection model.ID, name string) *mcp.Failure {
	base, err := m.w.collectionRoot(collection)
	if err != nil {
		return mcp.AsFailure(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return mcp.AsFailure(err)
	}
	defer root.Close()
	parts := strings.Split(notebooksDir+"/"+name+".md", "/")
	for i := range parts {
		info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
		if errors.Is(err, fs.ErrNotExist) {
			return nil // the rest is made by the write, inside the collection
		}
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			return mcp.Fail(mcp.CodeOutOfScope, "%q cannot be written: its path goes through a link, and a notebook stays inside the collection", name)
		}
	}
	return nil
}

// writeNotebook writes the plan: a new notebook only if it is still new, an edited one only if it is still what was read.
func (m *mcpTools) writeNotebook(c model.Collection, p docsEditPlan) *mcp.Failure {
	if p.create {
		err := m.w.Notebooks().Save(c.Manifest.ID, p.name, p.newText, true)
		if errors.Is(err, ErrNotebookExists) {
			return mcp.Fail(mcp.CodeConflict, "the notebook %q was made by someone else since the preview", p.name)
		}
		if err != nil {
			return mcp.AsFailure(err)
		}
		return nil
	}
	file, err := m.w.notebookFile(c.Manifest.ID, p.name)
	if err != nil {
		return mcp.AsFailure(err)
	}
	err = store.Apply([]store.FileChange{{File: filepath.Clean(file), Old: []byte(p.oldText), New: []byte(p.newText)}})
	if errors.Is(err, store.ErrChangedOnDisk) {
		f := mcp.Fail(mcp.CodeConflict, "%s changed while the edit was being made; nothing was written", p.name)
		return m.next(f, "flowi_notebook", map[string]any{"notebook": p.name}, "read the current cells and revision")
	}
	if err != nil {
		return mcp.AsFailure(err)
	}
	return nil
}

var blockRefPattern = regexp.MustCompile(`\{\{\s*blocks\.([A-Za-z_][A-Za-z0-9_]*)\.`) //nolint:gochecknoglobals // a compiled pattern, never changed

// referenceWarnings lists the references to blocks that nothing above provides: {{blocks.x.y}} needs a block named x above it.
func referenceWarnings(text string) []string {
	var out []string
	seen := map[string]bool{}
	for i, c := range notebook.Parse(text).Cells() {
		b := c.Block
		if b == nil {
			continue
		}
		values := b.With
		if b.Flow != "" {
			values = b.Inputs
		}
		var lines []string
		for _, v := range values {
			lines = append(lines, v)
		}
		lines = append(lines, b.Assert...)
		slices.Sort(lines)
		for _, l := range lines {
			for _, g := range blockRefPattern.FindAllStringSubmatch(l, -1) {
				if !seen[g[1]] {
					out = append(out, fmt.Sprintf("a cell uses {{blocks.%s.…}} but no block named %s is above it (cell %d)", g[1], g[1], i))
				}
			}
		}
		if b.Name != "" {
			seen[b.Name] = true
		}
	}
	return out
}

// newWarnings are the warnings of the new page that the old one did not have.
func newWarnings(oldText, newText string) []string {
	had := referenceWarnings(oldText)
	var out []string
	for _, w := range referenceWarnings(newText) {
		if !slices.Contains(had, w) {
			out = append(out, w)
		}
	}
	return out[:min(len(out), 5)]
}
