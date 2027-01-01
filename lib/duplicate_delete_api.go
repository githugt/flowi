// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
)

// Duplicate copies request t to path in the same collection, with a
// fresh id and without the original's unsaved edit. Path rules are as for
// Requests.New (FLW-WRITE-002); an unknown request is FLW-REQ-001.
func (fa Requests) Duplicate(t RequestTarget, path string) (RequestTarget, error) {
	w := fa.w

	return w.Requests().DuplicateTo(t, t.Collection, path)
}

// DuplicateTo is Requests.Duplicate into collection to, which may be
// t's own: the original stays where it is. An unknown collection is
// FLW-WS-005.
func (fa Requests) DuplicateTo(t RequestTarget, to model.ID, path string) (RequestTarget, error) {
	w := fa.w

	defer w.lockCollection(to)()
	_, r, err := w.requestFor(t)
	if err != nil {
		return RequestTarget{}, err
	}
	dest, ok := w.loadedCollection(to)
	if !ok {
		return RequestTarget{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(to)})
	}
	// Before: the typed text was checked as a path as it stood, so "Create order copy" was refused while the same
	// text names a new request or a rename: the last part is a name, and its file takes the file-safe form.
	path, name := pathForName(path)
	if detail := requestPathProblem(path); detail != "" {
		return RequestTarget{}, diagErr(diag.CodeWriteRequestPath, map[string]string{"path": path, "detail": detail})
	}
	file := filepath.Join(dest.Root, "requests", filepath.FromSlash(path)+".req.yaml")
	if err := requireFree(diag.CodeWriteRequestPath, file, path); err != nil {
		return RequestTarget{}, err
	}
	copied := renamedRequest(r, path, file)
	if name != filepath.Base(path) {
		copied.Name = name // typed with spaces: the name keeps them, the file does not
	}
	copied.ID, copied.Edit = w.newID(), nil
	data, err := w.store.EncodeRequest(copied)
	if err != nil {
		return RequestTarget{}, fmt.Errorf("encoding %s: %w", file, err)
	}
	if err := w.writeAndReloadLocked(to, file, data, SaveOptions{}); err != nil {
		return RequestTarget{}, err
	}
	w.noteOrigin(to, activityRequest, copied.ID, OriginDuplicated, "copy of "+r.Path)
	return RequestTarget{Collection: to, Request: copied.ID}, nil
}

// Delete removes request t's file. Flows that use it are not
// rewritten; Validate reports them. An unknown request is FLW-REQ-001.
func (fa Requests) Delete(t RequestTarget) error {
	w := fa.w

	_, r, err := w.requestFor(t)
	if err != nil {
		return err
	}
	w.forgetActivity(t.Collection, activityRequest, r.ID)
	return w.removeFile(t.Collection, r.File)
}

// Duplicate copies flow t to path in the same collection, with a fresh
// id. Path rules are as for Flows.New (FLW-WRITE-002); an unknown flow is
// FLW-FLOW-002. The canvas layout is not copied: the copy lays itself out.
func (fa Flows) Duplicate(t FlowTarget, path string) (FlowTarget, error) {
	w := fa.w

	defer w.lockCollection(t.Collection)()
	c, f, err := w.flowFor(t)
	if err != nil {
		return FlowTarget{}, err
	}
	path, name := pathForName(path) // as for a new flow: "Sign up copy" is a name, its file is Sign-up-copy
	if detail := requestPathProblem(path); detail != "" {
		return FlowTarget{}, diagErr(diag.CodeWriteRequestPath, map[string]string{"path": path, "detail": detail})
	}
	file := filepath.Join(c.Root, "flows", filepath.FromSlash(path)+flowSuffix)
	if err := requireFree(diag.CodeWriteRequestPath, file, path); err != nil {
		return FlowTarget{}, err
	}
	copied := f
	copied.ID, copied.Path, copied.File = w.newID(), path, file
	if f.Name == "" || f.Name == filepath.Base(f.Path) {
		copied.Name = filepath.Base(path)
	}
	if name != filepath.Base(path) {
		copied.Name = name
	}
	data, err := w.store.EncodeFlow(c, copied)
	if err != nil {
		return FlowTarget{}, fmt.Errorf("encoding %s: %w", file, err)
	}
	if err := w.writeAndReloadLocked(t.Collection, file, data, SaveOptions{}); err != nil {
		return FlowTarget{}, err
	}
	w.noteOrigin(t.Collection, activityFlow, copied.ID, OriginDuplicated, "copy of "+f.Path)
	return FlowTarget{Collection: t.Collection, Flow: copied.ID}, nil
}

// Delete removes flow t's file and its canvas layout. An unknown flow
// is FLW-FLOW-002.
func (fa Flows) Delete(t FlowTarget) error {
	w := fa.w

	_, f, err := w.flowFor(t)
	if err != nil {
		return err
	}
	// The layout goes first: if it cannot be removed the flow is still
	// there and the error says nothing was deleted.
	if err := w.removeFile(t.Collection, layoutFile(f.File)); err != nil {
		return err
	}
	w.forgetActivity(t.Collection, activityFlow, f.ID)
	return w.removeFile(t.Collection, f.File)
}

// removeFile deletes file (already gone is fine) and refreshes the
// collection's view of it.
func (w *Workspace) removeFile(collection model.ID, file string) error {
	if err := rootpath.Removable(file); err != nil {
		return err
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing %s: %w", file, err)
	}
	return w.reloadFile(collection, file)
}
