// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/internal/textenc"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/workspace"
)

// previewImport turns an OpenAPI or Arazzo document into the files it
// would add to collection, writing nothing. A document that is not one
// is FLW-IMPORT-002. Arazzo steps call the collection's requests by their
// operation (see Request.Operation), so import OpenAPI first.
//
// Files that already hold a request or flow keep its id, so re-importing
// does not break references to it.
func (w *Workspace) previewImport(kind ImportKind, data []byte, collection model.ID) (ImportPlan, error) {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return ImportPlan{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	return w.previewIn(c, ImportSource{Kind: kind, Data: data})
}

// Preview is previewImport for a named source, so the report
// can say where each problem is.
func (fa Imports) Preview(src ImportSource, collection model.ID) (ImportPlan, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return ImportPlan{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	return w.previewIn(c, src)
}

// previewImportNew plans an import into a collection not created yet at
// dir, for a dry run before Collections.Init. The plan cannot be applied:
// create the collection, then preview into it.
func (w *Workspace) previewImportNew(kind ImportKind, data []byte, dir string) (ImportPlan, error) {
	return w.Imports().PreviewNew(ImportSource{Kind: kind, Data: data}, dir)
}

// PreviewNew is PreviewImportNew for a named source or a
// folder; like it, the plan cannot be applied.
func (fa Imports) PreviewNew(src ImportSource, dir string) (ImportPlan, error) {
	w := fa.w

	abs, err := filepath.Abs(dir)
	if err != nil {
		return ImportPlan{}, fmt.Errorf("resolving %s: %w", dir, err)
	}
	return w.previewIn(model.Collection{Root: abs}, src)
}

func (w *Workspace) previewIn(c model.Collection, src ImportSource) (ImportPlan, error) {
	into, err := cleanInto(src.Into)
	if err != nil {
		return ImportPlan{}, err
	}
	src.Into = into
	plan, err := w.planSource(c, src)
	if err != nil {
		return ImportPlan{}, err
	}
	plan.Into = into
	w.annotate(&plan)
	w.markDuplicates(&plan, c)
	return plan, nil
}

func (w *Workspace) planSource(c model.Collection, src ImportSource) (ImportPlan, error) {
	// Some Windows tools put a byte order mark at the start of a file, or save
	// it as UTF-16; no JSON parser accepts either, so every source is plain UTF-8 from here.
	src.Data = textenc.ToUTF8(src.Data)
	if transform, ok := importerFor(src.Kind); ok {
		r, fatal := transform(src, c)
		if fatal.HasErrors() {
			return ImportPlan{}, fatal.Err()
		}
		var keep func(map[string][]byte)
		if src.Kind == ImportOpenRPC { // the description is kept beside the requests, as an OpenAPI or AsyncAPI one is, so it can be linted
			keep = func(files map[string][]byte) { planSpecCopy(c, src, "openrpc", files) }
		}
		return w.planResultKeeping(c, intoResult(r, src.Into, src.Kind), keep)
	}
	var (
		files map[string][]byte
		diags diag.List
		setUp []ImportSetUp
		err   error
	)
	switch src.Kind {
	case ImportOpenAPI:
		files, setUp, diags, err = w.planOpenAPI(c, src)
	case ImportAsyncAPI:
		files, diags, err = w.planAsyncAPI(c, src)
	case ImportProto:
		files, diags, err = w.planProto(c, src)
	case ImportArazzo:
		files, diags, err = w.planArazzo(c, src)
	default:
		return ImportPlan{}, fmt.Errorf("unknown import kind %q", src.Kind)
	}
	if err != nil {
		return ImportPlan{}, err
	}
	plan, err := planOf(c, files, diags, workspace.EnvironmentsDir(w.opts.Paths, w.opts.Name))
	plan.SetUp = setUp
	return plan, err
}

// planOf lists the files an import writes. Files in envDir are the
// workspace's environments: they are shown as environments/<name>.yaml
// and are the only files allowed outside the collection.
func planOf(c model.Collection, files map[string][]byte, diags diag.List, envDir string) (ImportPlan, error) {
	plan := ImportPlan{Collection: c.Manifest.ID, Diags: diags, data: files}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		exists, err := fileExists(file)
		if err != nil {
			return ImportPlan{}, err
		}
		same := false
		if exists && files[file] != nil {
			old, err := os.ReadFile(file)
			if err != nil {
				return ImportPlan{}, fmt.Errorf("reading %s: %w", file, err)
			}
			same = bytes.Equal(old, files[file])
		}
		if envDir != "" && filepath.Dir(file) == envDir {
			plan.Files = append(plan.Files, PlannedFile{File: file, Rel: "environments/" + filepath.Base(file), Exists: exists, Workspace: true})
			continue
		}
		// Compare where both really are: a symlink inside the collection must
		// not carry a write out of it.
		rel, err := filepath.Rel(resolvedPath(c.Root), resolvedPath(file))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return ImportPlan{}, fmt.Errorf("import would write %s, outside the collection at %s", file, c.Root)
		}
		plan.Files = append(plan.Files, PlannedFile{File: file, Rel: filepath.ToSlash(rel), Exists: exists, Same: same, Remove: files[file] == nil})
	}
	slices.SortStableFunc(plan.Files, func(a, b PlannedFile) int { return strings.Compare(a.Rel, b.Rel) }) // environments sit elsewhere on disk but are listed in place
	return plan, nil
}

// pathResolver finds a collection's requests and flows by path.
type pathResolver struct{ c model.Collection }

func (r pathResolver) Request(p string) (model.Ref, bool) {
	i := slices.IndexFunc(r.c.Requests, func(x model.Request) bool { return x.Path == p })
	if i < 0 {
		return model.Ref{}, false
	}
	return model.Ref{ID: r.c.Requests[i].ID, Path: p}, true
}

func (r pathResolver) Flow(p string) (model.Ref, bool) {
	i := slices.IndexFunc(r.c.Flows, func(x model.Flow) bool { return x.Path == p })
	if i < 0 {
		return model.Ref{}, false
	}
	return model.Ref{ID: r.c.Flows[i].ID, Path: p}, true
}

// planResult plans what an importer (Postman, Bruno, HAR, curl, Mermaid)
// produced. Importers leave ids empty and point flows at requests by
// path; ids are assigned here, existing files keep theirs, and path refs
// resolve to the planned or existing request.
func (w *Workspace) planResult(c model.Collection, r importers.Result) (ImportPlan, error) {
	return w.planResultKeeping(c, r, nil)
}

// planResultKeeping is planResult that lets keep add files to the plan (the source document, for one).
func (w *Workspace) planResultKeeping(c model.Collection, r importers.Result, keep func(files map[string][]byte)) (ImportPlan, error) {
	var diags diag.List // what planning itself found (a request given another name)
	ids := map[model.ID]model.ID{}
	files := map[string][]byte{}
	byPath := map[string]model.ID{}
	for _, x := range c.Requests {
		byPath[x.Path] = x.ID
	}
	renamed, err := w.planAuths(c, r.Auths, files)
	if err != nil {
		return ImportPlan{}, err
	}
	for _, req := range r.Requests {
		req.ID = w.newID()
		for i := range req.Versions {
			if a := req.Versions[i].Auth; a != nil && renamed[a.Use] != "" {
				req.Versions[i].Auth = &model.Auth{Use: renamed[a.Use]}
			}
		}
		if _, err := w.planRequestFile(c, req, ids, files, &diags); err != nil {
			return ImportPlan{}, err
		}
		byPath[req.Path] = cmp.Or(ids[req.ID], req.ID)
	}
	for _, ex := range r.Examples {
		if err := planExample(c, ex, files); err != nil {
			return ImportPlan{}, err
		}
	}
	for _, env := range r.Environments {
		if err := w.planEnvironment(env, files); err != nil {
			return ImportPlan{}, err
		}
	}
	flows := slices.Clone(r.Flows)
	for i := range flows {
		flows[i].Nodes = refsByPath(flows[i].Nodes, byPath)
	}
	if err := w.planFlows(c, flows, ids, files); err != nil {
		return ImportPlan{}, err
	}
	if keep != nil {
		keep(files)
	}
	plan, err := planOf(c, files, append(r.Diags(), diags...), workspace.EnvironmentsDir(w.opts.Paths, w.opts.Name))
	plan.Items, plan.SetUp = r.Items, resultSetUp(r)
	return plan, err
}

// refsByPath fills request refs that have only a path. Importers only
// produce top-level request nodes, so nested lists are not walked.
func refsByPath(nodes []model.Node, byPath map[string]model.ID) []model.Node {
	out := slices.Clone(nodes)
	for i, n := range out {
		if n.Request != nil && n.Request.Request.ID == "" && n.Request.Request.Collection == "" {
			call := *n.Request
			call.Request.ID = byPath[call.Request.Path]
			out[i].Request = &call
		}
	}
	return out
}

// planExample plans <request>.examples/<name>.json.
func planExample(c model.Collection, ex importers.Example, files map[string][]byte) error {
	if detail := requestPathProblem(ex.RequestPath); detail != "" || !names.Valid(ex.Name) {
		return diagErr(diag.CodeWriteRequestPath, map[string]string{"path": ex.RequestPath + " example " + ex.Name, "detail": cmp.Or(detail, "not a valid example name")})
	}
	data, err := json.MarshalIndent(ex, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding example %s of %s: %w", ex.Name, ex.RequestPath, err)
	}
	file := filepath.Join(c.Root, "requests", filepath.FromSlash(ex.RequestPath)+".examples", ex.Name+".json")
	files[file] = append(data, '\n')
	return nil
}

// planEnvironment plans <workspace>/environments/<name>.yaml, keeping an
// existing environment's id. Imported environments are global. Secret variables are declared without values.
func (w *Workspace) planEnvironment(env model.Environment, files map[string][]byte) error {
	name := importers.FileName(env.Name)
	if !names.Valid(name) {
		return diagErr(diag.CodeWriteRequestPath, map[string]string{"path": "environments/" + env.Name, "detail": "not a valid environment name"})
	}
	env.File = filepath.Join(workspace.EnvironmentsDir(w.opts.Paths, w.opts.Name), name+".yaml")
	env.ID = w.newID()
	if existing := w.Environments().List(); slices.ContainsFunc(existing, func(x model.Environment) bool { return x.File == env.File }) {
		env.ID = existing[slices.IndexFunc(existing, func(x model.Environment) bool { return x.File == env.File })].ID
	}
	for i := range env.Vars {
		if env.Vars[i].Secret {
			env.Vars[i].Value = ""
		}
	}
	data, err := w.store.EncodeEnvironment(env)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", env.File, err)
	}
	files[env.File] = data
	return nil
}

// planAuths plans auths/<name>.auth.yaml for each authentication an importer produced. A name the collection already
// has (or an earlier one took) gets a number, and the returned map says which names changed so the requests that use
// them can follow.
func (w *Workspace) planAuths(c model.Collection, auths []model.NamedAuth, files map[string][]byte) (map[string]string, error) {
	renamed := map[string]string{}
	taken := map[string]bool{}
	for _, a := range c.Auths {
		taken[a.Name] = true
	}
	for _, a := range auths {
		name := a.Name
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s-%d", a.Name, n)
		}
		taken[name] = true
		if name != a.Name {
			renamed[a.Name] = name
		}
		a.Name, a.ID = name, w.newID()
		a.File = filepath.Join(c.Root, "auths", name+authSuffix)
		data, err := w.store.EncodeAuth(a)
		if err != nil {
			return nil, fmt.Errorf("encoding %s: %w", a.File, err)
		}
		files[a.File] = data
	}
	return renamed, nil
}
