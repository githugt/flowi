// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

type editArgs struct {
	Request, Flow, Version, Base string
	Ops                          []json.RawMessage
	Apply                        bool
}

func (a *authorToolset) edit(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	m := a.m
	if f := m.scope.needWrites("flowi_edit"); f != nil {
		return mcp.Result{}, f
	}
	var args editArgs
	if f := decodeArgs(raw, &args); f != nil {
		return mcp.Result{}, f
	}
	if (args.Request == "") == (args.Flow == "") {
		return mcp.Result{}, mcp.Fail(mcp.CodeInvalidArguments, "give exactly one of request and flow: the path or id of what to change")
	}
	if args.Apply && args.Base == "" {
		return mcp.Result{}, mcp.Fail(mcp.CodeInvalidArguments, "apply needs base: the revision the preview returned, so a file that changed since you read it is not overwritten").
			With("how", "call flowi_edit without apply first, read the diff, then call again with its base and apply=true")
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	var plan editPlan
	if args.Request != "" {
		plan, f = a.planRequestEdit(c, args)
	} else {
		plan, f = a.planFlowEdit(c, args)
	}
	if f != nil {
		return mcp.Result{}, f
	}
	return a.finishEdit(c, plan, args)
}

// editPlan is a change worked out and not yet written: the file before and after, and what it would cause.
type editPlan struct {
	kind     authorKind
	path     string // path after the change
	oldPath  string
	oldFile  string
	newFile  string
	old, new []byte
	rev      string // revision of the file now
	problems diag.List
	broken   []brokenOut
	before   []brokenOut // the consumers that are broken now, before any write
	renamed  bool
	apply    func(expect string) error
	after    func() ([]brokenOut, error) // the consumers that are broken once written
}

func (p editPlan) changed() bool { return p.renamed || string(p.old) != string(p.new) }

// checkBase is the conflict of a file that is not the revision the model read.
func (a *authorToolset) checkBase(kind authorKind, path, base, rev string) *mcp.Failure {
	if base == "" || sameRevision(base, rev) {
		return nil
	}
	f := mcp.Fail(mcp.CodeConflict, "%s %q changed since the revision %s you based this on (it is %s now)", kind, path, base, rev)
	f = a.m.next(f, "flowi_get", map[string]any{string(kind): path}, "read it again")
	return f.Then("flowi_edit", map[string]any{string(kind): path, "ops": "…"}, "preview the edit again to get the new base")
}

func (a *authorToolset) planRequestEdit(c model.Collection, args editArgs) (editPlan, *mcp.Failure) {
	m := a.m
	target, f := m.request(c, args.Request)
	if f != nil {
		return editPlan{}, f
	}
	_, cur, err := m.w.requestFor(target)
	if err != nil {
		return editPlan{}, mcp.AsFailure(err)
	}
	ops, f := decodeOps(args.Ops, kindRequest)
	if f != nil {
		return editPlan{}, f
	}
	old, f := a.readEditable(c, cur.File)
	if f != nil {
		return editPlan{}, f
	}
	plan := editPlan{kind: kindRequest, path: cur.Path, oldPath: cur.Path, oldFile: cur.File, newFile: cur.File, old: old, rev: revisionOf(old)}
	if f := a.checkBase(kindRequest, cur.Path, args.Base, plan.rev); f != nil {
		return plan, f
	}
	e, f := a.editRequest(c, cur, args.Version, ops)
	if f != nil {
		return plan, f
	}
	moved := e.r
	moved.ID, moved.File, moved.Path = cur.ID, cur.File, cur.Path
	if e.newPath != "" {
		if moved, f = a.moveRequest(c, moved, e.newPath, &plan); f != nil {
			return plan, f
		}
	}
	if plan.new, err = m.w.store.EncodeRequest(moved); err != nil {
		return plan, mcp.Fail(mcp.CodeInvalidArguments, "that change cannot be written as a file: %s", err)
	}
	after := c
	after.Requests = slices.Clone(c.Requests)
	if i := slices.IndexFunc(after.Requests, func(r model.Request) bool { return r.ID == cur.ID }); i >= 0 {
		after.Requests[i] = moved
	}
	plan.problems = newProblems(m.w.validateWith(c), m.w.validateWith(after))
	plan.before, _ = a.brokenNow(target) // an analysis that fails leaves nothing to compare with: every broken consumer shows as new
	plan.broken = markNew(a.brokenOfDraft(target, moved), plan.before)
	saved := e.r
	plan.apply = func(expect string) error {
		if err := m.w.Requests().Save(target, saved, SaveOptions{Expect: expect}); err != nil {
			return err
		}
		if plan.renamed {
			_, err := m.w.Requests().Move(target, c.Manifest.ID, e.newPath)
			return err
		}
		return nil
	}
	plan.after = func() ([]brokenOut, error) { return a.brokenNow(target) }
	return plan, nil
}

// moveRequest names the request as Requests.Move will leave it, and where its file goes.
func (a *authorToolset) moveRequest(c model.Collection, r model.Request, to string, plan *editPlan) (model.Request, *mcp.Failure) {
	path, name := pathForName(to)
	file, f := a.destination(c, kindRequest, path)
	if f != nil {
		return r, f
	}
	if path == r.Path {
		return r, nil
	}
	moved := renamedRequest(r, path, file)
	if name != filepath.Base(path) {
		moved.Name = name
	}
	plan.path, plan.newFile, plan.renamed = path, file, true
	return moved, nil
}

// destination checks the path a rename goes to: a plain name, inside the collection, not taken.
func (a *authorToolset) destination(c model.Collection, kind authorKind, path string) (string, *mcp.Failure) {
	if detail := requestPathProblem(path); detail != "" {
		return "", mcp.Fail(mcp.CodeInvalidArguments, "cannot rename to %q: %s", path, detail)
	}
	file := filepath.Join(c.Root, kind.tree(), filepath.FromSlash(path)+kind.suffix())
	if f := confineToCollection(c.Root, file); f != nil {
		return "", f
	}
	if _, err := os.Lstat(file); err == nil {
		return "", mcp.Fail(mcp.CodeConflict, "cannot rename to %q: a %s with that path exists", path, kind)
	}
	return file, nil
}

// readEditable reads the file an edit is based on, and refuses one the canonical writer would strip comments from.
func (a *authorToolset) readEditable(c model.Collection, file string) ([]byte, *mcp.Failure) {
	old, f := currentFile(c, file)
	if f != nil {
		return nil, f
	}
	if a.m.w.store.HasComments(old) {
		return nil, mcp.Fail(mcp.CodeNeedsConfirm, "%s has comments, and writing it in the app's canonical form would drop them", relFile(c, file)).
			With("how", "this tool never drops comments: the person edits the file by hand, or saves it from the app after confirming")
	}
	return old, nil
}

func (a *authorToolset) planFlowEdit(c model.Collection, args editArgs) (editPlan, *mcp.Failure) {
	m := a.m
	if args.Version != "" {
		return editPlan{}, mcp.Fail(mcp.CodeInvalidArguments, "version is for a request; a flow has none")
	}
	target, f := m.flow(c, args.Flow)
	if f != nil {
		return editPlan{}, f
	}
	_, cur, err := m.w.flowFor(target)
	if err != nil {
		return editPlan{}, mcp.AsFailure(err)
	}
	ops, f := decodeOps(args.Ops, kindFlow)
	if f != nil {
		return editPlan{}, f
	}
	old, f := a.readEditable(c, cur.File)
	if f != nil {
		return editPlan{}, f
	}
	plan := editPlan{kind: kindFlow, path: cur.Path, oldPath: cur.Path, oldFile: cur.File, newFile: cur.File, old: old, rev: revisionOf(old)}
	if f := a.checkBase(kindFlow, cur.Path, args.Base, plan.rev); f != nil {
		return plan, f
	}
	e, f := a.editFlow(c, cur, ops)
	if f != nil {
		return plan, f
	}
	moved := e.f
	moved.ID, moved.File, moved.Path = cur.ID, cur.File, cur.Path
	if e.newPath != "" {
		if moved, f = a.moveFlow(c, moved, e.newPath, &plan); f != nil {
			return plan, f
		}
	}
	if plan.new, err = m.w.store.EncodeFlow(c, moved); err != nil {
		return plan, mcp.Fail(mcp.CodeInvalidArguments, "that change cannot be written as a file: %s", err)
	}
	after := c
	after.Flows = slices.Clone(c.Flows)
	if i := slices.IndexFunc(after.Flows, func(x model.Flow) bool { return x.ID == cur.ID }); i >= 0 {
		after.Flows[i] = moved
	}
	plan.problems = newProblems(m.w.validateWith(c), m.w.validateWith(after))
	saved := e.f
	plan.apply = func(expect string) error {
		if err := m.w.Flows().Save(target, saved, SaveOptions{Expect: expect}); err != nil {
			return err
		}
		if plan.renamed {
			_, err := m.w.Flows().Move(target, e.newPath)
			return err
		}
		return nil
	}
	return plan, nil
}

// moveFlow names the flow as Flows.Move will leave it.
func (a *authorToolset) moveFlow(c model.Collection, f model.Flow, to string, plan *editPlan) (model.Flow, *mcp.Failure) {
	path, name := pathForName(to)
	file, fail := a.destination(c, kindFlow, path)
	if fail != nil {
		return f, fail
	}
	if path == f.Path {
		return f, nil
	}
	moved := f
	if f.Name == "" || f.Name == filepath.Base(f.Path) {
		moved.Name = filepath.Base(path)
	}
	if name != filepath.Base(path) {
		moved.Name = name
	}
	moved.Path, moved.File = path, file
	plan.path, plan.newFile, plan.renamed = path, file, true
	return moved, nil
}

// finishEdit answers a preview, or writes the change and answers with what the validator and the impact analysis say.
func (a *authorToolset) finishEdit(c model.Collection, plan editPlan, args editArgs) (mcp.Result, error) {
	m := a.m
	changed := plan.changed()
	out := authorOut{Kind: string(plan.kind), Path: plan.path, File: relFile(c, plan.newFile), Base: plan.rev, Revision: revisionOf(plan.new), Changed: &changed, Broken: plan.broken}
	if plan.renamed {
		out.RenameOf = plan.oldPath
	}
	a.listProblems(&out, plan.problems)
	if !args.Apply {
		if !changed {
			out.Note = "These ops change nothing: the file is as asked already."
			return m.result("preview of "+plan.path, out)
		}
		diff := unifiedDiff(relFile(c, plan.oldFile), relFile(c, plan.newFile), string(plan.old), string(plan.new))
		a.show(&out, "diff of "+plan.path, "text/x-diff", diff, true)
		out.Note = strings.TrimSpace(out.Note + " Nothing was written: call again with the same ops, base and apply=true.")
		return m.result("preview of "+plan.path, out)
	}
	if !changed {
		out.Note = "Nothing to write: these ops change nothing."
		return m.result("edit of "+plan.path, out)
	}
	if plan.problems.HasErrors() {
		return mcp.Result{}, a.refuseErrors(plan.problems)
	}
	before := plan.before
	if err := plan.apply(FileSum(plan.old)); err != nil {
		return mcp.Result{}, a.fail(err)
	}
	out.Applied, out.Base, out.Diff, out.Content = true, "", "", ""
	file := plan.newFile
	a.afterWrite(&out, file, string(plan.kind), plan.path)
	out.Broken = nil
	if plan.after != nil {
		if now, err := plan.after(); err == nil {
			out.Broken = markNew(now, before)
		}
	}
	a.checkLanded(&out, file, plan.new)
	return m.result("edit of "+plan.path, out)
}

// checkLanded compares the file on disk with the bytes the preview showed. They are the same unless something else wrote
// the file in between, in which case the model is told.
func (a *authorToolset) checkLanded(out *authorOut, file string, want []byte) {
	got, err := os.ReadFile(file)
	if err != nil || string(got) != string(want) {
		out.Note = "The file on disk is not exactly what the preview showed (something else changed it, or the encoder normalised it): read it again before the next edit."
	}
}

// brokenOfDraft lists the consumers of a request that would not fit it once draft is saved.
func (a *authorToolset) brokenOfDraft(t RequestTarget, draft model.Request) []brokenOut {
	rep, _, err := a.m.w.Analysis().ImpactOfDraft(t, draft)
	if err != nil {
		return nil
	}
	return brokenOf(rep)
}

func (a *authorToolset) brokenNow(t RequestTarget) ([]brokenOut, error) {
	rep, _, err := a.m.w.Analysis().Impact(t, "")
	if err != nil {
		return nil, err
	}
	return brokenOf(rep), nil
}

// brokenOf lists the consumers of every version of a request that no longer fit it.
func brokenOf(rep analysis.Report) []brokenOut {
	var out []brokenOut
	for _, v := range rep.Versions {
		for _, c := range v.Consumers {
			if c.Status != analysis.Broken {
				continue
			}
			reason := c.Reason
			for _, r := range c.Reads {
				if reason == "" && r.Status == analysis.Broken {
					reason = strings.TrimSpace(r.Expr + " " + r.Reason)
				}
			}
			out = append(out, brokenOut{Flow: c.Flow, Node: c.Node, Hook: c.Hook, Version: c.Version, Reason: reason})
		}
	}
	return out
}

// markNew flags the consumers in now that were not broken before, puts them first, and keeps the list short.
func markNew(now, before []brokenOut) []brokenOut {
	had := map[brokenOut]bool{}
	for _, b := range before {
		b.New, b.Reason = false, ""
		had[b] = true
	}
	for i, b := range now {
		key := b
		key.New, key.Reason = false, ""
		now[i].New = !had[key]
	}
	slices.SortStableFunc(now, func(x, y brokenOut) int {
		switch {
		case x.New && !y.New:
			return -1
		case !x.New && y.New:
			return 1
		}
		return 0
	})
	if len(now) > maxListed {
		now = now[:maxListed]
	}
	return now
}
