// SPDX-License-Identifier: Apache-2.0

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/githugt/flowi/lib/arazzo"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/internal/migrate"
	"github.com/githugt/flowi/lib/model"
)

// Load reads the collection at root. User problems are returned as
// diagnostics; the error is reserved for I/O failures and ErrNotCollection.
func (s *Store) Load(root string) (model.Collection, diag.List, error) {
	root, err := resolveRoot(root)
	if err != nil {
		return model.Collection{}, nil, err
	}
	c := model.Collection{Root: root}
	manifest, diags, err := s.loadManifest(root)
	if err != nil {
		return c, nil, err
	}
	c.Manifest = manifest
	if slices.ContainsFunc(diags, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeFormatTooNew || d.Code == diag.CodeFormatNeedsNewer
	}) {
		// Files written by a newer Flowi may use syntax this version
		// misreads, so nothing else is decoded.
		return c, diags, nil
	}
	files, walkDiags, err := discover(root)
	if err != nil {
		return c, nil, err
	}
	diags = append(diags, walkDiags...)
	loaded, err := s.loadFiles(files)
	if err != nil {
		return c, nil, err
	}
	for _, l := range loaded {
		c = mergeEntities(c, l.entities)
		diags = append(diags, l.diags...)
	}
	return c, diags, nil
}

// loadedFile is what one discovered file gave: the entities it holds (at most one) and its diagnostics.
type loadedFile struct {
	entities model.Collection
	diags    diag.List
	err      error
}

// loadFiles decodes files with a bounded group of workers and returns the results in the order of files, so the
// collection and its diagnostics come out the same as from a serial pass.
//
// A flow is decoded against the requests that were loaded before it in that order (its resolver and the generated
// description depend on them), so flows run in a second round, each with the requests of the files that precede it.
// Before: every file was decoded one after the other, on one core.
func (s *Store) loadFiles(files []discovered) ([]loadedFile, error) {
	out := make([]loadedFile, len(files))
	runBounded(len(files), func(i int) {
		if files[i].kind != kindFlow {
			out[i] = s.loadOne(model.Collection{}, files[i])
		}
	})
	var requests []model.Request
	before := make([]int, len(files)) // before[i] is how many of requests come from files[:i]
	for i := range files {
		before[i] = len(requests)
		requests = append(requests, out[i].entities.Requests...)
	}
	runBounded(len(files), func(i int) {
		if files[i].kind == kindFlow {
			out[i] = s.loadOne(model.Collection{Requests: requests[:before[i]:before[i]]}, files[i])
		}
	})
	for _, l := range out {
		if l.err != nil {
			return nil, l.err
		}
	}
	return out, nil
}

// runBounded calls fn for 0..n-1 on at most GOMAXPROCS goroutines and returns when all are done.
func runBounded(n int, fn func(int)) {
	var g errgroup.Group
	g.SetLimit(runtime.GOMAXPROCS(0))
	for i := range n {
		g.Go(func() error {
			fn(i)
			return nil
		})
	}
	_ = g.Wait() // fn reports its own errors; the group only bounds the workers
}

// mergeEntities appends the entities of add to c.
func mergeEntities(c, add model.Collection) model.Collection {
	c.Environments = append(c.Environments, add.Environments...)
	c.Requests = append(c.Requests, add.Requests...)
	c.Flows = append(c.Flows, add.Flows...)
	c.Folders = append(c.Folders, add.Folders...)
	c.Blueprints = append(c.Blueprints, add.Blueprints...)
	c.Auths = append(c.Auths, add.Auths...)
	c.Overlays = append(c.Overlays, add.Overlays...)
	c.Broken = append(c.Broken, add.Broken...)
	return c
}

func resolveRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", root, err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%s: %w", root, ErrNotCollection)
	}
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", root, err)
	}
	return resolved, nil
}

func (s *Store) loadManifest(root string) (model.Manifest, diag.List, error) {
	file := filepath.Join(root, manifestName)
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return model.Manifest{}, nil, fmt.Errorf("%s: %w", root, ErrNotCollection)
	}
	if err != nil {
		return model.Manifest{}, nil, fmt.Errorf("reading %s: %w", file, err)
	}
	s.remember(file, data)
	m, diags := s.codec.DecodeManifest(file, data)
	if diags.HasErrors() && m.Format == 0 {
		return m, diags, nil // the format line itself is broken; already reported
	}
	if need := migrate.CheckVersion(m.MinVersion, s.running); need.Code != "" {
		// Like a newer format: what a newer release wrote cannot be judged by an older one, so the rest is not reported.
		need.File = file
		return m, diag.List{s.Locate(need)}, nil
	}
	check := migrate.Check(m.Format)
	if check.Code == "" {
		return m, diags, nil
	}
	check.File = file
	if check.Code == diag.CodeFormatTooNew {
		// Other problems in a newer-format file are likely false alarms.
		return m, diag.List{s.Locate(check)}, nil
	}
	diags = append(diags, s.Locate(check))
	return m, diags, nil
}

// loadFile decodes one discovered file into the collection.
func (s *Store) loadFile(c model.Collection, f discovered) (model.Collection, diag.List, error) {
	l := s.loadOne(c, f)
	return mergeEntities(c, l.entities), l.diags, l.err
}

// loadOne reads and decodes one file. view is the collection a flow is decoded against; the entities come back in
// the result and are not added to view.
func (s *Store) loadOne(view model.Collection, f discovered) loadedFile {
	if f.kind == kindUnrecognised {
		d := diag.New(diag.CodeFileUnrecognised, diag.Location{File: f.abs}, map[string]string{"name": path.Base(f.rel)})
		return loadedFile{diags: diag.List{d}}
	}
	data, err := os.ReadFile(f.abs)
	if err != nil {
		// A dangling symlink or unreadable file is that file's problem only.
		return loadedFile{diags: diag.List{unreadable(f.abs, err)}}
	}
	s.remember(f.abs, data)
	entities, diags := s.decodeInto(view, f, data)
	return loadedFile{entities: entities, diags: diags}
}

// decodeInto decodes data as the file f says and returns the entity it holds as a collection of its own. view is
// the collection a flow's resolver reads.
func (s *Store) decodeInto(view model.Collection, f discovered, data []byte) (model.Collection, diag.List) {
	var c model.Collection
	var diags diag.List
	switch f.kind {
	case kindEnvironment:
		var env model.Environment
		env, diags = s.codec.DecodeEnvironment(f.abs, data)
		if env.ID == "" {
			break
		}
		if env.Name == "" {
			env.Name = strings.TrimSuffix(path.Base(f.rel), ".yaml")
		}
		c.Environments = append(c.Environments, env)
	case kindRequest:
		var r model.Request
		r, diags = s.codec.DecodeRequest(f.abs, entityPath(f.rel, "requests", requestSuffix), data)
		if r.ID != "" {
			c.Requests = append(c.Requests, r)
		} else {
			c.Broken = appendBroken(c.Broken, f, "request", entityPath(f.rel, "requests", requestSuffix), diags)
		}
	case kindFlow:
		var fl model.Flow
		fl, diags = arazzo.DecodeFlow(f.abs, entityPath(f.rel, "flows", flowSuffix), data, s.flowOptions(view, entityPath(f.rel, "flows", flowSuffix)))
		if fl.ID != "" {
			c.Flows = append(c.Flows, fl)
		} else {
			c.Broken = appendBroken(c.Broken, f, "flow", entityPath(f.rel, "flows", flowSuffix), diags)
		}
	case kindBlueprint:
		var bp model.Blueprint
		bp, diags = s.codec.DecodeBlueprint(f.abs, entityPath(f.rel, "blueprints", blueprintSuffix), data)
		if bp.ID != "" {
			c.Blueprints = append(c.Blueprints, bp)
		}
	case kindAuth:
		var a model.NamedAuth
		a, diags = s.codec.DecodeAuth(f.abs, data)
		if a.ID == "" {
			break
		}
		if a.Name == "" {
			a.Name = strings.TrimSuffix(path.Base(f.rel), authSuffix)
		}
		c.Auths = append(c.Auths, a)
	case kindOverlay:
		var ov model.Overlay
		ov, diags = flowioverlay.Decode(f.abs, strings.TrimSuffix(path.Base(f.rel), flowioverlay.Suffix), data)
		if !unparsed(diags) {
			c.Overlays = append(c.Overlays, ov)
		}
	case kindFolder:
		var fo model.Folder
		fo, diags = s.codec.DecodeFolder(f.abs, path.Dir(f.rel), data)
		if !unparsed(diags) {
			c.Folders = append(c.Folders, fo)
		}
	}
	return c, diags
}

// ReloadFile re-reads one file and returns a new collection with that
// file's entity replaced, added or (if the file is gone) removed.
func (s *Store) ReloadFile(c model.Collection, file string) (model.Collection, diag.List, error) {
	file, err := resolveFile(file)
	if err != nil {
		return c, nil, err
	}
	rel, err := filepath.Rel(c.Root, file)
	if err != nil {
		return c, nil, fmt.Errorf("relating %s to %s: %w", file, c.Root, err)
	}
	rel = filepath.ToSlash(rel)
	if rel == manifestName {
		return s.reloadManifest(c)
	}
	next := withoutFile(c, file)
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		// The path may have been a directory: drop everything beneath it.
		s.forget(file)
		return withoutPrefix(next, file+string(filepath.Separator)), nil, nil
	}
	kind := classify(rel)
	if kind == kindIgnored {
		return c, nil, nil
	}
	next, diags, err := s.loadFile(next, discovered{kind: kind, abs: file, rel: rel})
	if err != nil {
		return c, nil, err
	}
	return sortEntities(next), diags, nil
}

func (s *Store) reloadManifest(c model.Collection) (model.Collection, diag.List, error) {
	m, diags, err := s.loadManifest(c.Root)
	if err != nil {
		return c, nil, err
	}
	next := c
	next.Manifest = m
	return next, diags, nil
}

// withoutFile returns a copy of c with every entity loaded from file removed.
func withoutFile(c model.Collection, file string) model.Collection {
	c.Environments = slices.DeleteFunc(slices.Clone(c.Environments), func(e model.Environment) bool { return e.File == file })
	c.Requests = slices.DeleteFunc(slices.Clone(c.Requests), func(r model.Request) bool { return r.File == file })
	c.Flows = slices.DeleteFunc(slices.Clone(c.Flows), func(f model.Flow) bool { return f.File == file })
	c.Folders = slices.DeleteFunc(slices.Clone(c.Folders), func(f model.Folder) bool { return f.File == file })
	c.Blueprints = slices.DeleteFunc(slices.Clone(c.Blueprints), func(b model.Blueprint) bool { return b.File == file })
	c.Auths = slices.DeleteFunc(slices.Clone(c.Auths), func(a model.NamedAuth) bool { return a.File == file })
	c.Overlays = slices.DeleteFunc(slices.Clone(c.Overlays), func(o model.Overlay) bool { return o.File == file })
	c.Broken = slices.DeleteFunc(slices.Clone(c.Broken), func(b model.BrokenFile) bool { return b.File == file })
	return c
}

// withoutPrefix returns a copy of c without entities loaded from under dir.
func withoutPrefix(c model.Collection, dir string) model.Collection {
	under := func(file string) bool { return strings.HasPrefix(file, dir) }
	c.Environments = slices.DeleteFunc(slices.Clone(c.Environments), func(e model.Environment) bool { return under(e.File) })
	c.Requests = slices.DeleteFunc(slices.Clone(c.Requests), func(r model.Request) bool { return under(r.File) })
	c.Flows = slices.DeleteFunc(slices.Clone(c.Flows), func(f model.Flow) bool { return under(f.File) })
	c.Folders = slices.DeleteFunc(slices.Clone(c.Folders), func(f model.Folder) bool { return under(f.File) })
	c.Blueprints = slices.DeleteFunc(slices.Clone(c.Blueprints), func(b model.Blueprint) bool { return under(b.File) })
	c.Auths = slices.DeleteFunc(slices.Clone(c.Auths), func(a model.NamedAuth) bool { return under(a.File) })
	c.Overlays = slices.DeleteFunc(slices.Clone(c.Overlays), func(o model.Overlay) bool { return under(o.File) })
	c.Broken = slices.DeleteFunc(slices.Clone(c.Broken), func(b model.BrokenFile) bool { return under(b.File) })
	return c
}

// sortEntities keeps entities in file-path order, matching Load.
func sortEntities(c model.Collection) model.Collection {
	slices.SortFunc(c.Environments, func(a, b model.Environment) int { return strings.Compare(a.File, b.File) })
	slices.SortFunc(c.Requests, func(a, b model.Request) int { return strings.Compare(a.File, b.File) })
	slices.SortFunc(c.Flows, func(a, b model.Flow) int { return strings.Compare(a.File, b.File) })
	slices.SortFunc(c.Folders, func(a, b model.Folder) int { return strings.Compare(a.File, b.File) })
	slices.SortFunc(c.Blueprints, func(a, b model.Blueprint) int { return strings.Compare(a.File, b.File) })
	slices.SortFunc(c.Auths, func(a, b model.NamedAuth) int { return strings.Compare(a.File, b.File) })
	slices.SortFunc(c.Overlays, func(a, b model.Overlay) int { return strings.Compare(a.File, b.File) })
	slices.SortFunc(c.Broken, func(a, b model.BrokenFile) int { return strings.Compare(a.File, b.File) })
	return c
}

// resolveFile makes file absolute with symlinks resolved, like collection
// roots. Only the directory is resolved because the file may be deleted.
func resolveFile(file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", file, err)
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", file, err)
	}
	return filepath.Join(dir, filepath.Base(abs)), nil
}

// appendBroken notes a request or flow file that gave no entity: it could not be read as a mapping, or (for a flow)
// not as an Arazzo document. A file that was read and found wrong is an entity with problems, not a broken file.
func appendBroken(list []model.BrokenFile, f discovered, kind, entity string, diags diag.List) []model.BrokenFile {
	i := slices.IndexFunc(diags, func(d diag.Diagnostic) bool { return unparsed(diag.List{d}) })
	if i < 0 {
		i = slices.IndexFunc(diags, func(d diag.Diagnostic) bool { return d.Severity == diag.SeverityError })
	}
	if i < 0 {
		return list
	}
	d := diags[i]
	msg := diag.Text(d)
	if d.Pos.Line > 0 {
		msg += fmt.Sprintf(" (line %d)", d.Pos.Line)
	}
	return append(list, model.BrokenFile{File: f.abs, Path: entity, Kind: kind, Code: string(d.Code), Message: msg})
}

// unparsed reports whether a file could not be read as a mapping at all.
func unparsed(diags diag.List) bool {
	return slices.ContainsFunc(diags, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeYAMLSyntax || d.Code == diag.CodeFileConflict || d.Code == diag.CodeYAMLEmpty || (d.Code == diag.CodeYAMLType && d.Path == "$")
	})
}

// LoadEnvironments reads the global environment files in dir (one
// <name>.yaml each). A missing dir means there are none. Every environment
// is stamped with scope, the vault scope of its secrets. Problems are
// diagnostics; a broken file does not hide the others.
func (s *Store) LoadEnvironments(dir string, scope model.ID) ([]model.Environment, diag.List, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	var envs []model.Environment
	var diags diag.List
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") || isEditorScratch(e.Name()) {
			continue
		}
		file := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(file)
		if err != nil {
			diags = append(diags, unreadable(file, err))
			continue
		}
		s.remember(file, data)
		env, fileDiags := s.codec.DecodeEnvironment(file, data)
		diags = append(diags, fileDiags...)
		if env.ID == "" {
			continue
		}
		if env.Name == "" {
			env.Name = strings.TrimSuffix(e.Name(), ".yaml")
		}
		env.Scope = scope
		envs = append(envs, env)
	}
	return envs, diags, nil
}
