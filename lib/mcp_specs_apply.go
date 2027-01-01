// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/specdiff"
	"github.com/githugt/flowi/lib/internal/specimpact"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
	"github.com/githugt/flowi/lib/store"
)

// mcpFilesListed is how many files a preview names; the rest are counted.
const mcpFilesListed = 25

type specApplyArgs struct {
	Spec  string
	Only  []string
	Apply bool
	Base  string
}

// specApply previews, and with apply and the preview's base writes, the update of the requests from the newer description.
func (m *mcpTools) specApply(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a specApplyArgs
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	if f := m.scope.needWrites("updating requests from a description"); f != nil {
		return mcp.Result{}, f
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	if a.Apply && a.Base == "" {
		return mcp.Result{}, m.next(mcp.Fail(mcp.CodeInvalidArguments, "apply needs base, the revision hash the preview returned: preview first, read it, then apply with that base"),
			"flowi_spec_apply", map[string]any{"spec": a.Spec, "only": a.Only}, "preview the update")
	}
	rv, f := m.reviewSpec(ctx, c, a.Spec)
	if f != nil {
		return mcp.Result{}, f
	}
	chosen, f := m.pickChanges(rv, a.Only)
	if f != nil {
		return mcp.Result{}, f
	}
	plan, partial, err := m.planFiles(rv, chosen)
	if err != nil {
		return mcp.Result{}, m.specError(err, rv.source)
	}
	rev := specRevision(rv, plan)
	files := writableFiles(plan)
	view := map[string]any{"spec": rv.kept.Name, "base": rev, "changes": map[string]int{"selected": len(chosen), "of": len(rv.sync.Changes), "breaking": breakingOf(rv.sync, chosen)},
		"files": specFilesView(files), "stale_schemas_left": staleSchemas(rv.sync.Plan), "kept_description": keptNote(partial)}
	if !a.Apply {
		view["preview"], view["written"] = true, false
		view["how"] = "nothing was written; to write it call flowi_spec_apply again with apply=true and this base"
		if len(files) == 0 {
			view["how"] = "nothing would be written: the requests already match the newer description"
		}
		return m.result("spec update preview", view)
	}
	if a.Base != rev {
		return mcp.Result{}, m.next(mcp.Fail(mcp.CodeConflict, "the description, its source or the collection changed since that preview (base %s, now %s): nothing was written", clipText(a.Base, 20), rev),
			"flowi_spec_apply", map[string]any{"spec": a.Spec, "only": a.Only}, "preview again and apply the new base")
	}
	if len(files) > 0 {
		sync := rv.sync
		sync.Plan = plan
		if err := m.w.Specs().ApplySync(sync, true); err != nil {
			return mcp.Result{}, m.writeError(err)
		}
	}
	view["written"] = len(files) > 0
	view["validation"] = m.validationView()
	return m.result("spec update", view)
}

func keptNote(partial bool) string {
	if partial {
		return "unchanged: only the requests of the chosen changes were updated, so flowi_spec_check still lists the rest"
	}
	return "replaced by the newer description"
}

func breakingOf(s SpecSync, chosen []int) int {
	n := 0
	for _, i := range chosen {
		if s.Changes[i].Severity == SpecBreaking {
			n++
		}
	}
	return n
}

// pickChanges turns the ids the model gave into indexes of the sync's changes; none given is all of them.
func (m *mcpTools) pickChanges(rv specReview, only []string) ([]int, *mcp.Failure) {
	ids := specChangeIDs(rv.sync.Changes)
	if len(only) == 0 {
		all := make([]int, len(ids))
		for i := range all {
			all[i] = i
		}
		return all, nil
	}
	var chosen []int
	for _, id := range only {
		i := slices.Index(ids, id)
		if i < 0 {
			near := mcp.Closest(id, ids, 3)
			if len(near) == 0 {
				near = ids
			}
			f := mcp.Fail(mcp.CodeInvalidArguments, "the check has no change %q: ids come from flowi_spec_check and last as long as the description does not change", clipText(id, 40)).Suggesting(near...)
			return nil, m.next(f, "flowi_spec_check", map[string]any{"spec": rv.kept.Name}, "list the change ids")
		}
		if !slices.Contains(chosen, i) {
			chosen = append(chosen, i)
		}
	}
	slices.Sort(chosen)
	return chosen, nil
}

// planFiles is what an apply writes for the chosen changes. All of them is the plan of the sync, less what this server may
// not write (a file it would remove, an environment of the workspace). A part is the requests of the chosen operations with
// their schemas and examples, and the kept description is left as it was, so the rest still shows in the next check.
func (m *mcpTools) planFiles(rv specReview, chosen []int) (plan ImportPlan, partial bool, err error) {
	plan = rv.sync.Plan
	allowed := func(f PlannedFile) bool { return !f.Remove && !f.Workspace }
	if len(chosen) == len(rv.sync.Changes) {
		return filterPlan(plan, allowed), false, nil
	}
	paths, err := m.requestsOf(rv, chosen)
	if err != nil {
		return ImportPlan{}, true, err
	}
	return filterPlan(plan, func(f PlannedFile) bool { return allowed(f) && ofRequests(f.Rel, paths) }), true, nil
}

func filterPlan(p ImportPlan, keep func(PlannedFile) bool) ImportPlan {
	p.Files = slices.DeleteFunc(slices.Clone(p.Files), func(f PlannedFile) bool { return !keep(f) })
	return p
}

// ofRequests says a planned file is a request of paths, or a schema or an example beside one.
func ofRequests(rel string, paths map[string]bool) bool {
	rest, ok := strings.CutPrefix(rel, "requests/")
	if !ok {
		return false
	}
	for _, suffix := range []string{".req.yaml", ".schemas/", ".examples/"} {
		if i := strings.Index(rest, suffix); i > 0 && paths[rest[:i]] {
			return true
		}
	}
	return false
}

// requestsOf finds the requests, in the collection now or in the newer description, that call the operations of the
// chosen changes. The matching is the one the impact of a change uses.
func (m *mcpTools) requestsOf(rv specReview, chosen []int) (map[string]bool, error) {
	km, err := m.w.keptMatch(rv.collection.Manifest.ID, rv.kept.Name)
	if err != nil {
		return nil, err
	}
	data, err := km.overlaidOn(rv.newData, km.editActions())
	if err != nil {
		return nil, err
	}
	res, diags := openapi.Import(data, openapi.Options{NewID: func() model.ID { return "" }, Files: rv.kept.refFiles()})
	if diags.HasErrors() {
		return nil, diags.Err()
	}
	paths := map[string]bool{}
	for _, i := range chosen {
		ch := rv.sync.Changes[i]
		was := specdiff.Change{Kind: ch.Kind, Operation: ch.Operation, ID: ch.ID, From: ch.From}
		now := specdiff.Change{Operation: ch.Operation, ID: ch.ID}
		for _, r := range rv.collection.Requests {
			if specimpact.Calls(r, was) {
				paths[r.Path] = true
			}
		}
		for _, r := range res.Requests {
			if specimpact.Calls(r, now) {
				paths[r.Path] = true
			}
		}
	}
	return paths, nil
}

// writableFiles are the planned files that change something.
func writableFiles(p ImportPlan) []PlannedFile {
	return slices.DeleteFunc(slices.Clone(p.Files), func(f PlannedFile) bool { return f.Same })
}

// staleSchemas counts response schemas the newer description no longer has: the plan removes them, this server leaves them.
func staleSchemas(p ImportPlan) int {
	n := 0
	for _, f := range p.Files {
		if f.Remove {
			n++
		}
	}
	return n
}

type specFileOut struct {
	File string `json:"file"`
	Do   string `json:"do"`
	Kind string `json:"kind,omitempty"`
}

// specFilesView is the diff summary of the files: counts, and the requests, flows and descriptions by name; schemas and
// examples are only counted.
func specFilesView(files []PlannedFile) map[string]any {
	add, rewrite, schemas, examples := 0, 0, 0, 0
	var listed []specFileOut
	for _, f := range files {
		do := "rewrite"
		if !f.Exists {
			do = "add"
			add++
		} else {
			rewrite++
		}
		switch f.Kind {
		case PlannedSchema:
			schemas++
		case PlannedExample:
			examples++
		default:
			listed = append(listed, specFileOut{File: f.Rel, Do: do, Kind: string(f.Kind)})
		}
	}
	out := map[string]any{"add": add, "rewrite": rewrite}
	if schemas+examples > 0 {
		out["schemas_and_examples"] = schemas + examples
	}
	if len(listed) > mcpFilesListed {
		out["omitted"] = len(listed) - mcpFilesListed
		listed = listed[:mcpFilesListed]
	}
	out["list"] = listed
	return out
}

// specRevision is the hash a preview hands out and an apply must give back: the kept description, the newer one and the
// files the update would write, with what the existing ones would hold. A new file's text holds an id made for the preview,
// so only its name counts; what goes into it is the newer description, which is hashed whole.
func specRevision(rv specReview, p ImportPlan) string {
	h := sha256.New()
	h.Write(rv.oldData)
	h.Write([]byte{0})
	h.Write(rv.newData)
	for _, f := range p.Files {
		fmt.Fprintf(h, "\x00%s|%t|%t", f.Rel, f.Exists, f.Same)
		if f.Exists {
			sum := sha256.Sum256(p.data[f.File])
			h.Write(sum[:])
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// writeError says why a write did not happen.
func (m *mcpTools) writeError(err error) *mcp.Failure {
	if errors.Is(err, store.ErrChangedOnDisk) {
		return mcp.Fail(mcp.CodeConflict, "a file changed on disk while it was being written: nothing more was written; preview again")
	}
	return mcp.Fail(mcp.CodeInternal, "the files could not be written; check the collection with flowi_validate")
}

// validationView is the state of the collection after a write: errors first, the first few only.
func (m *mcpTools) validationView() map[string]any {
	l := m.w.Maintenance().Validate()
	all := m.diags(l)
	errs, warns := 0, 0
	for _, d := range all {
		switch d.Severity {
		case diag.SeverityError.String():
			errs++
		case diag.SeverityWarning.String():
			warns++
		}
	}
	out := map[string]any{"ok": errs == 0, "errors": errs, "warnings": warns}
	if len(all) > 0 {
		out["problems"] = all[:min(len(all), 5)]
		if len(all) > 5 {
			out["omitted"] = map[string]any{"problems": len(all) - 5, "how": "flowi_validate lists them"}
		}
	}
	return out
}
