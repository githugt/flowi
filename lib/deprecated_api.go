// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/yamlpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
)

// deprecatedDiags warns of each request version made from an operation its collection's kept OpenAPI description marks
// deprecated. A request is matched as it is everywhere else: by the path and version label Import gives the operation,
// so one moved since is not matched. Callers hold mu.
//
// Before: an operation on its way out was known only once the server sent a Deprecation header.
func (w *Workspace) deprecatedDiags(cs []model.Collection) diag.List {
	var out diag.List
	for _, c := range cs {
		specs, err := keptSpecs(c.Root)
		if err != nil {
			continue // the load reports a folder that cannot be read
		}
		seen := map[string]bool{} // request and label: the first description that has the operation speaks for it
		for _, kept := range specs {
			for _, op := range w.deprecatedIn(kept) {
				key := op.RequestPath + "\x00" + op.Label
				r, ok := requestByPath(c, op.RequestPath)
				if !ok || seen[key] || !slices.ContainsFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == op.Label }) {
					continue
				}
				seen[key] = true
				loc := diag.Location{File: r.File, Path: yamlpath.Key(yamlpath.Key("$", "versions"), op.Label)}
				name := r.Name
				if name == "" {
					name = r.Path
				}
				out = append(out, diag.New(diag.CodeRequestDeprecated, loc, map[string]string{
					"request": name, "operation": strings.ToUpper(op.Method) + " " + op.Path, "spec": kept.Rel,
				}))
			}
		}
	}
	return out
}

func requestByPath(c model.Collection, path string) (model.Request, bool) {
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.Path == path })
	if i < 0 {
		return model.Request{}, false
	}
	return c.Requests[i], true
}

// deprecatedIn lists the deprecated operations of a kept description with its overlays laid over it. A description
// that cannot be read, or is Swagger 2, has none. The answer is remembered while the files stay the same, because
// Validate runs after every change.
func (w *Workspace) deprecatedIn(kept KeptSpec) []openapi.OperationRef {
	m, err := readSpec(kept)
	if err != nil {
		return nil
	}
	var edits []byte
	if m.edits != nil {
		if edits, err = encodeOverlay(m.editActions()); err != nil {
			return nil
		}
	}
	key := lintKey(kept.File, m.spec, append(slices.Clone(m.overlays), edits), nil)
	w.lintMu.Lock()
	defer w.lintMu.Unlock()
	if got, ok := w.deprecatedMemo[key]; ok {
		return got
	}
	var found []openapi.OperationRef
	if full, err := m.overlaid(m.editActions()); err == nil {
		ops, err := openapi.OperationsOf(full)
		if err == nil {
			found = slices.DeleteFunc(ops, func(o openapi.OperationRef) bool { d, _ := o.Op["deprecated"].(bool); return !d })
		}
	}
	if w.deprecatedMemo == nil || len(w.deprecatedMemo) > 64 {
		w.deprecatedMemo = map[lintKeyT][]openapi.OperationRef{}
	}
	w.deprecatedMemo[key] = found
	return found
}
