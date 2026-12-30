// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// Move moves request t to path (slash-separated, without suffix) in
// collection to, which may be its own collection (a rename). The request
// keeps its id, versions and dirty edit. A destination that exists, or a bad
// path, is FLW-WRITE-006 and nothing moves; an unknown collection is
// FLW-WS-005. Flows that refer to the request by path or collection are not
// rewritten (a request leaving its collection breaks them; Validate says so).
func (fa Requests) Move(t RequestTarget, to model.ID, path string) (RequestTarget, error) {
	w := fa.w

	defer w.lockCollections(t.Collection, to)()
	_, r, err := w.requestFor(t)
	if err != nil {
		return RequestTarget{}, err
	}
	dest, ok := w.loadedCollection(to)
	if !ok {
		return RequestTarget{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(to)})
	}
	path, name := pathForName(path) // a rename may be typed as a name, like a new request
	if detail := requestPathProblem(path); detail != "" {
		return RequestTarget{}, diagErr(diag.CodeWriteMovePath, map[string]string{"path": path, "detail": detail})
	}
	file := filepath.Join(dest.Root, "requests", filepath.FromSlash(path)+".req.yaml")
	if err := requireFree(diag.CodeWriteMovePath, file, path); err != nil {
		return RequestTarget{}, err
	}
	moved := renamedRequest(r, path, file)
	if name != filepath.Base(path) {
		moved.Name = name // typed with spaces: the name keeps them, the file does not
	}
	data, err := w.store.EncodeRequest(moved)
	if err != nil {
		return RequestTarget{}, fmt.Errorf("encoding %s: %w", file, err)
	}
	if err := store.Apply([]store.FileChange{{File: file, New: data}}); err != nil {
		return RequestTarget{}, err
	}
	if to != t.Collection {
		// The working copy is kept per collection (edit_store.go): it goes along.
		if err := w.writeEdit(to, moved); err != nil {
			return RequestTarget{}, err
		}
		_ = os.Remove(w.editFile(t.Collection, r.ID))
		w.moveResponses(t.Collection, to, r.ID)
	}
	if err := os.Remove(r.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
		// The copy goes, so two files never claim the request's id (before: both stayed).
		return RequestTarget{}, errors.Join(fmt.Errorf("removing the old %s: %w", r.File, err), discardCopy(file))
	}
	if err := w.reloadFile(t.Collection, r.File); err != nil {
		return RequestTarget{}, err
	}
	if err := w.reloadFile(to, file); err != nil {
		return RequestTarget{}, err
	}
	return RequestTarget{Collection: to, Request: r.ID}, nil
}

// moveResponses takes a moved request's saved responses to its new collection.
// Before: they stayed with the old one, so a request saved out of Drafts came
// back as never sent.
func (w *Workspace) moveResponses(from, to, request model.ID) {
	dir := filepath.Join(w.Collections().DataDir(to), "responses")
	// Both errors are ignored: saved responses are a cache, a request that was never sent has none, and the move
	// itself is already done.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	_ = os.Rename(filepath.Join(w.Collections().DataDir(from), "responses", string(request)), filepath.Join(dir, string(request)))
}

// discardCopy removes the files a move wrote at its destination, after the move could not finish.
func discardCopy(files ...string) error {
	var errs []error
	for _, f := range files {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("taking back %s: %w", f, err))
		}
	}
	return errors.Join(errs...)
}

// requireFree refuses a destination file that exists, with code (create, or move and rename).
func requireFree(code diag.Code, file, path string) error {
	_, err := os.Stat(file)
	switch {
	case err == nil:
		return diagErr(code, map[string]string{"path": path, "detail": "it already exists"})
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("checking %s: %w", file, err)
	}
	return nil
}

// renamedRequest is r at its new path and file. A name that was only the
// old file name (the default) follows the new one.
func renamedRequest(r model.Request, path, file string) model.Request {
	if r.Name == "" || r.Name == filepath.Base(r.Path) {
		r.Name = filepath.Base(path)
	}
	r.Path, r.File = path, file
	r.Versions = slices.Clone(r.Versions)
	return r
}

// folderDir resolves folder path under tree ("requests" or "flows") of
// collection to its directory. A bad tree or path is code (FLW-WRITE-006 for a move, FLW-WRITE-007 otherwise).
func (w *Workspace) folderDir(code diag.Code, collection model.ID, tree, path string) (model.Collection, string, error) {
	c, ok := w.loadedCollection(collection)
	if !ok {
		return model.Collection{}, "", diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	fail := func(detail string) error {
		return diagErr(code, map[string]string{"path": path, "detail": detail})
	}
	if tree != "requests" && tree != "flows" {
		return c, "", fail("folders go under requests or flows")
	}
	if detail := requestPathProblem(path); detail != "" {
		return c, "", fail(detail)
	}
	return c, filepath.Join(c.Root, tree, filepath.FromSlash(path)), nil
}

// MoveFolder moves the folder from to the path to under tree ("requests" or
// "flows") of collection, with everything in it: requests keep their ids,
// versions and dirty edits, since a request's path is its place on disk. A
// destination that exists, a move into the folder itself, or a bad path is
// FLW-WRITE-006 and nothing moves. Flows that refer to the requests by path
// are not rewritten (Validate says so).
func (fa Collections) MoveFolder(collection model.ID, tree, from, to string) error {
	w := fa.w

	c, src, err := w.folderDir(diag.CodeWriteMovePath, collection, tree, from)
	if err != nil {
		return err
	}
	_, dst, err := w.folderDir(diag.CodeWriteMovePath, collection, tree, to)
	if err != nil {
		return err
	}
	fail := func(detail string) error {
		return diagErr(diag.CodeWriteMovePath, map[string]string{"path": to, "detail": detail})
	}
	if to == from || strings.HasPrefix(to, from+"/") {
		return fail("a folder cannot be moved into itself")
	}
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return diagErr(diag.CodeWriteMovePath, map[string]string{"path": from, "detail": "there is no such folder"})
	}
	if err := requireFree(diag.CodeWriteMovePath, dst, to); err != nil {
		return err
	}
	for _, end := range []string{src, dst} {
		if err := rootpath.Removable(end); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { //nolint:gosec // collection directories are normally world-readable
		return fmt.Errorf("creating %s: %w", filepath.Dir(dst), err)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("moving %s to %s: %w", src, dst, err)
	}
	_, err = w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan})
	return err
}

// deleteFolder removes the folder path under tree of collection and
// everything in it. Callers ask first when it holds anything.
func (w *Workspace) deleteFolder(collection model.ID, tree, path string) error {
	c, dir, err := w.folderDir(diag.CodeWriteFolderPath, collection, tree, path)
	if err != nil {
		return err
	}
	if err := rootpath.Removable(dir); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("removing %s: %w", dir, err)
	}
	_, err = w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan})
	return err
}

// Move moves flow t to path (slash-separated, without suffix) in its own collection: a rename when only the last
// part changes, a move into another folder otherwise. The flow keeps its id, so its saved runs, schedules and the
// steps of other flows that call it stay; its canvas layout moves with it. A name that was only the old file name
// follows the new one. A destination that exists, or a bad path, is FLW-WRITE-006 and nothing moves; an unknown flow
// is FLW-FLOW-002.
// Before: a mistyped flow could only be fixed with Duplicate then Delete, which loses its saved runs.
func (fa Flows) Move(t FlowTarget, path string) (FlowTarget, error) {
	w := fa.w

	defer w.lockCollection(t.Collection)()
	c, f, err := w.flowFor(t)
	if err != nil {
		return FlowTarget{}, err
	}
	path, name := pathForName(path) // a rename may be typed as a name, like a new request
	if detail := requestPathProblem(path); detail != "" {
		return FlowTarget{}, diagErr(diag.CodeWriteMovePath, map[string]string{"path": path, "detail": detail})
	}
	file := filepath.Join(c.Root, "flows", filepath.FromSlash(path)+flowSuffix)
	if file == f.File {
		return t, nil
	}
	if err := requireFree(diag.CodeWriteMovePath, file, path); err != nil {
		return FlowTarget{}, err
	}
	moved := f
	if f.Name == "" || f.Name == filepath.Base(f.Path) {
		moved.Name = filepath.Base(path)
	}
	if name != filepath.Base(path) {
		moved.Name = name // typed with spaces: the name keeps them, the file does not
	}
	moved.Path, moved.File = path, file
	data, err := w.store.EncodeFlow(c, moved)
	if err != nil {
		return FlowTarget{}, fmt.Errorf("encoding %s: %w", file, err)
	}
	changes := []store.FileChange{{File: file, New: data}}
	if layout, err := os.ReadFile(layoutFile(f.File)); err == nil {
		changes = append(changes, store.FileChange{File: layoutFile(file), New: layout})
	}
	if err := store.Apply(changes); err != nil {
		return FlowTarget{}, err
	}
	// The old file goes first: it is the one that would duplicate the flow's id. When it cannot be removed, the copy
	// is taken back, so two files never claim the same id.
	// Before: a failed removal returned with both files in place, and the next load reported a duplicate id.
	if err := os.Remove(f.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return FlowTarget{}, errors.Join(fmt.Errorf("removing the old %s: %w", f.File, err), discardCopy(file, layoutFile(file)))
	}
	if err := os.Remove(layoutFile(f.File)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("the old canvas layout of a moved flow could not be removed", "file", layoutFile(f.File), "error", err)
	}
	if err := w.reloadFile(t.Collection, f.File); err != nil {
		return FlowTarget{}, err
	}
	if err := w.reloadFile(t.Collection, file); err != nil {
		return FlowTarget{}, err
	}
	return t, nil
}
