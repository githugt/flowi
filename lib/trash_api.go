// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
	"github.com/githugt/flowi/lib/workspace"
)

// Kinds of what the trash holds.
const (
	TrashRequest = "request"
	TrashFlow    = "flow"
	// TrashFolder is a folder of requests or of flows with everything in it (its _folder.yaml too).
	TrashFolder = "folder"
	// TrashCollection is a draft collection: its directory, and the data kept for it (history, saved responses).
	TrashCollection = "collection"
)

// TrashedItem is a request or flow moved out of the drafts, or deleted from a collection, and not removed for good yet.
type TrashedItem struct {
	ID   string
	Kind string // TrashRequest, TrashFlow, TrashFolder or TrashCollection
	Name string // what it was called
	Path string // where it was in its collection, "untitled-2"
	// Collection is the collection a deleted item came from, so restoring it puts it back there. It is empty for a
	// stale draft, which always goes back to Scratch.
	Collection model.ID `json:",omitempty"`
	// CollectionName is what that collection was called when the item was deleted, so the trash can still say where it
	// came from after the collection is unmounted.
	CollectionName string `json:",omitempty"`
	// Tree is "requests" or "flows" for a folder, the tree it was in.
	Tree string `json:",omitempty"`
	// DraftDir, for a draft collection, is the name of its directory among the drafts.
	DraftDir  string `json:",omitempty"`
	TrashedAt time.Time
	// Files are its files, relative to the collection root (the request or flow file, and what sat beside it).
	Files []string
}

func (w *Workspace) trashDir() string { return workspace.TrashDir(w.opts.Paths, w.opts.Name) }

// TrashStaleDrafts moves the requests and flows of the Scratch draft that have not
// been changed for olderThan to the trash, unless open says they are in use. It
// returns what it moved. Only Scratch is swept: the other drafts were made on
// purpose. A request or flow is "changed" when its file was written.
func (w *Workspace) TrashStaleDrafts(olderThan time.Duration, open func(kind string, id model.ID) bool) ([]TrashedItem, error) {
	if olderThan <= 0 {
		return nil, nil
	}
	w.draftsMu.Lock()
	defer w.draftsMu.Unlock()
	m, err := w.scratch()
	if err != nil {
		return nil, fmt.Errorf("opening Scratch: %w", err)
	}
	w.mu.RLock()
	c, ok := w.collection(m.ID)
	w.mu.RUnlock()
	if !ok {
		return nil, nil
	}
	var moved []TrashedItem
	cutoff := time.Now().Add(-olderThan)
	for _, r := range c.Requests {
		if open != nil && open(TrashRequest, r.ID) || !staleSince(r.File, cutoff) {
			continue
		}
		item, err := w.trashFiles(c, TrashRequest, r.Name, r.Path, requestFiles(c, r), "")
		if err != nil {
			return moved, err
		}
		moved = append(moved, item)
	}
	for _, f := range c.Flows {
		if open != nil && open(TrashFlow, f.ID) || !staleSince(f.File, cutoff) {
			continue
		}
		item, err := w.trashFiles(c, TrashFlow, f.Name, f.Path, flowFiles(c, f), "")
		if err != nil {
			return moved, err
		}
		moved = append(moved, item)
	}
	if len(moved) > 0 {
		if _, err := w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan}); err != nil {
			return moved, err
		}
	}
	return moved, nil
}

// staleSince reports that file was last written before cutoff.
func staleSince(file string, cutoff time.Time) bool {
	info, err := os.Stat(file)
	return err == nil && info.ModTime().Before(cutoff)
}

// requestFiles are a request's file and what sits beside it, as paths from the collection root.
func requestFiles(c model.Collection, r model.Request) []string {
	stem := strings.TrimSuffix(r.File, ".req.yaml")
	return relativeExisting(c.Root, r.File, stem+".examples", stem+".schemas")
}

func flowFiles(c model.Collection, f model.Flow) []string {
	stem := strings.TrimSuffix(f.File, flowSuffix)
	return relativeExisting(c.Root, f.File, stem+".layout.yaml")
}

// relativeExisting are the paths among candidates that exist, relative to root.
func relativeExisting(root string, candidates ...string) []string {
	var out []string
	for _, p := range candidates {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if rel, err := filepath.Rel(root, p); err == nil {
			out = append(out, filepath.ToSlash(rel))
		}
	}
	return out
}

// trashFiles moves files (relative to the root of c) into a new trash item.
// origin is the collection to restore into, or empty for a stale draft.
func (w *Workspace) trashFiles(c model.Collection, kind, name, path string, files []string, origin model.ID) (TrashedItem, error) {
	item := TrashedItem{ID: string(w.newID()), Kind: kind, Name: name, Path: path, Collection: origin, TrashedAt: time.Now().UTC(), Files: files}
	dir := filepath.Join(w.trashDir(), item.ID)
	for _, rel := range files {
		to := filepath.Join(dir, "files", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
			return TrashedItem{}, fmt.Errorf("making room in the trash: %w", err)
		}
		if err := os.Rename(filepath.Join(c.Root, filepath.FromSlash(rel)), to); err != nil {
			return TrashedItem{}, fmt.Errorf("moving %s to the trash: %w", rel, err)
		}
	}
	if err := w.writeTrashed(item); err != nil {
		return TrashedItem{}, err
	}
	return item, nil
}

// writeTrashed writes (or rewrites) item.json of a trash item.
func (w *Workspace) writeTrashed(item TrashedItem) error {
	dir := filepath.Join(w.trashDir(), item.ID)
	data, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return fmt.Errorf("describing the trashed item: %w", err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("making room in the trash: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "item.json"), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("describing the trashed item: %w", err)
	}
	return nil
}

// ListTrash lists what the trash holds, newest first. An entry that cannot be
// read is left out: it can still be removed with EmptyTrash.
func (w *Workspace) ListTrash() ([]TrashedItem, error) {
	entries, err := os.ReadDir(w.trashDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the trash: %w", err)
	}
	var out []TrashedItem
	for _, e := range entries {
		if item, ok := w.readTrashed(e.Name()); ok {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b TrashedItem) int { return b.TrashedAt.Compare(a.TrashedAt) })
	return out, nil
}

func (w *Workspace) readTrashed(id string) (TrashedItem, bool) {
	if !names.Valid(id) {
		return TrashedItem{}, false
	}
	data, err := os.ReadFile(filepath.Join(w.trashDir(), id, "item.json"))
	if err != nil {
		return TrashedItem{}, false
	}
	var item TrashedItem
	if json.Unmarshal(data, &item) != nil || item.ID != id || !trashedItemSafe(item) {
		return TrashedItem{}, false
	}
	return item, true
}

// trashedItemSafe reports whether item.json names only places RestoreFromTrash
// may write: a known kind, and files that sit under the item's own path inside
// requests/ or flows/, each segment a plain name. item.json is plain data on
// disk, so a damaged or edited one must not steer a restore outside Scratch.
func trashedItemSafe(item TrashedItem) bool {
	if item.Kind == TrashCollection {
		return names.Valid(item.DraftDir) && names.Valid(string(item.Collection)) && len(item.Files) == 0
	}
	tree, ok := item.tree()
	if !ok || !validRelPath(item.Path) {
		return false
	}
	prefix := tree + "/" + item.Path
	for _, rel := range item.Files {
		if !validRelPath(rel) || !strings.HasPrefix(rel, prefix) {
			return false
		}
	}
	return true
}

// tree is the collection directory the item came from: a request's or a flow's by its kind, a folder's as recorded.
func (item TrashedItem) tree() (string, bool) {
	if item.Kind == TrashFolder {
		return item.Tree, item.Tree == "requests" || item.Tree == "flows"
	}
	return trashTree(item.Kind)
}

// trashTree is the collection directory a trashed kind came from.
func trashTree(kind string) (string, bool) {
	tree, ok := map[string]string{TrashRequest: "requests", TrashFlow: "flows"}[kind]
	return tree, ok
}

// validRelPath reports whether every "/"-separated segment of p is a plain name.
func validRelPath(p string) bool {
	return p != "" && !slices.ContainsFunc(strings.Split(p, "/"), func(seg string) bool { return !names.Valid(seg) })
}

// DeleteRequestToTrash takes request t out of its collection into the trash instead of removing it for good: its
// file and what sits beside it (examples, schemas) can come back with RestoreFromTrash. Flows that use it are not
// rewritten; Validate reports them. An unknown request is FLW-REQ-001.
//
// Before: a delete in the tree removed the files at once and nothing could bring them back.
func (w *Workspace) DeleteRequestToTrash(t RequestTarget) (TrashedItem, error) {
	c, r, err := w.requestFor(t)
	if err != nil {
		return TrashedItem{}, err
	}
	item, err := w.trashDeleted(c, TrashRequest, r.Name, r.Path, requestFiles(c, r))
	if err != nil {
		return TrashedItem{}, err
	}
	w.forgetActivity(t.Collection, activityRequest, r.ID)
	return item, nil
}

// DeleteFlowToTrash is DeleteRequestToTrash for a flow and its canvas layout. An unknown flow is FLW-FLOW-002.
func (w *Workspace) DeleteFlowToTrash(t FlowTarget) (TrashedItem, error) {
	c, f, err := w.flowFor(t)
	if err != nil {
		return TrashedItem{}, err
	}
	item, err := w.trashDeleted(c, TrashFlow, f.Name, f.Path, flowFiles(c, f))
	if err != nil {
		return TrashedItem{}, err
	}
	w.forgetActivity(t.Collection, activityFlow, f.ID)
	return item, nil
}

// trashDeleted moves files of a deleted item into the trash, remembers which collection they came from, and refreshes
// the collection's view.
func (w *Workspace) trashDeleted(c model.Collection, kind, name, path string, files []string) (TrashedItem, error) {
	item, err := w.trashFiles(c, kind, name, path, files, c.Manifest.ID)
	if err != nil {
		return TrashedItem{}, err
	}
	item.CollectionName = c.Manifest.Name
	if err := w.writeTrashed(item); err != nil {
		return item, err
	}
	if _, err := w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan}); err != nil {
		return item, err
	}
	return item, nil
}

// RestoreFromTrash puts a trashed request or flow back: into the collection a deleted item came from while that is
// still mounted, otherwise into Scratch. It keeps the old name or, when that is taken, the next free
// "<name>-restored". It returns the path it got.
func (w *Workspace) RestoreFromTrash(id string) (string, error) {
	item, ok := w.readTrashed(id)
	if !ok {
		return "", fmt.Errorf("nothing in the trash is called %q", id)
	}
	if item.Kind == TrashCollection {
		return w.restoreDraft(item)
	}
	w.draftsMu.Lock()
	defer w.draftsMu.Unlock()
	c, err := w.restoreTarget(item)
	if err != nil {
		return "", err
	}
	tree, _ := item.tree() // readTrashed has vetted the kind
	path := freeRestoredPath(c.Root, tree, item.Path, item.Kind)
	for _, rel := range item.Files {
		from := filepath.Join(w.trashDir(), id, "files", filepath.FromSlash(rel))
		to := filepath.Join(c.Root, filepath.FromSlash(strings.Replace(rel, tree+"/"+item.Path, tree+"/"+path, 1)))
		if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
			return "", fmt.Errorf("restoring %s: %w", rel, err)
		}
		if err := os.Rename(from, to); err != nil {
			return "", fmt.Errorf("restoring %s: %w", rel, err)
		}
	}
	if err := os.RemoveAll(filepath.Join(w.trashDir(), id)); err != nil {
		return path, fmt.Errorf("clearing the restored item from the trash: %w", err)
	}
	_, err = w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan})
	return path, err
}

// restoreTarget is the collection an item is restored into. The caller holds draftsMu.
func (w *Workspace) restoreTarget(item TrashedItem) (model.Collection, error) {
	if item.Collection != "" {
		if c, ok := w.loadedCollection(item.Collection); ok {
			return c, nil
		}
	}
	m, err := w.scratch()
	if err != nil {
		return model.Collection{}, fmt.Errorf("opening Scratch: %w", err)
	}
	w.mu.RLock()
	c, ok := w.collection(m.ID)
	w.mu.RUnlock()
	if !ok {
		return model.Collection{}, fmt.Errorf("the Scratch draft is not loaded")
	}
	return c, nil
}

// freeRestoredPath is path, or path-restored, path-restored-2 … the first not taken in tree.
func freeRestoredPath(root, tree, path, kind string) string {
	suffix := map[string]string{TrashRequest: ".req.yaml", TrashFlow: flowSuffix}[kind] // a folder has none
	taken := func(p string) bool {
		_, err := os.Stat(filepath.Join(root, tree, filepath.FromSlash(p)+suffix))
		return err == nil
	}
	candidate := path
	for n := 1; taken(candidate); n++ {
		candidate = path + "-restored"
		if n > 1 {
			candidate = fmt.Sprintf("%s-restored-%d", path, n)
		}
	}
	return candidate
}

// DeleteFromTrash removes one item for good.
func (w *Workspace) DeleteFromTrash(id string) error {
	if !names.Valid(id) {
		return fmt.Errorf("%q is not an item of the trash", id)
	}
	if err := os.RemoveAll(filepath.Join(w.trashDir(), id)); err != nil {
		return fmt.Errorf("removing %s from the trash: %w", id, err)
	}
	return nil
}

// EmptyTrash removes everything in the trash for good.
func (w *Workspace) EmptyTrash() error {
	if err := os.RemoveAll(w.trashDir()); err != nil {
		return fmt.Errorf("emptying the trash: %w", err)
	}
	return nil
}

// DeleteFolderToTrash takes folder path under tree ("requests" or "flows") of collection, with everything in it, out
// of the collection into the trash as one item: RestoreFromTrash puts the whole folder back, its _folder.yaml too. A bad
// tree or path is FLW-WRITE-007.
//
// Before: a folder was removed for good, the one delete that had no Trash and no Undo.
func (w *Workspace) DeleteFolderToTrash(collection model.ID, tree, path string) (TrashedItem, error) {
	c, dir, err := w.folderDir(diag.CodeWriteFolderPath, collection, tree, path)
	if err != nil {
		return TrashedItem{}, err
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return TrashedItem{}, diagErr(diag.CodeWriteFolderPath, map[string]string{"path": path, "detail": "there is no such folder"})
	}
	files := []string{tree + "/" + path}
	item := TrashedItem{ID: string(w.newID()), Kind: TrashFolder, Name: filepath.Base(path), Path: path, Tree: tree, Collection: c.Manifest.ID,
		CollectionName: c.Manifest.Name, TrashedAt: time.Now().UTC(), Files: files}
	to := filepath.Join(w.trashDir(), item.ID, "files", tree, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return TrashedItem{}, fmt.Errorf("making room in the trash: %w", err)
	}
	if err := os.Rename(dir, to); err != nil {
		return TrashedItem{}, fmt.Errorf("moving %s to the trash: %w", dir, err)
	}
	if err := w.writeTrashed(item); err != nil {
		return item, err
	}
	if _, err := w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan}); err != nil {
		return item, err
	}
	return item, nil
}

// TrashDraft takes draft collection id out of the workspace into the trash instead of removing it for good: its
// directory and its data (history, saved responses, cookies) wait there, and RestoreFromTrash mounts it again. User
// folders are never touched (ErrNotDraft).
//
// Before: discarding a draft collection deleted it and its data on the spot.
func (w *Workspace) TrashDraft(id model.ID) (TrashedItem, error) {
	w.draftsMu.Lock()
	defer w.draftsMu.Unlock()
	root, ok := w.draftRoot(id)
	if !ok {
		return TrashedItem{}, ErrNotDraft
	}
	w.mu.RLock()
	c, _ := w.collection(id)
	w.mu.RUnlock()
	dirName := filepath.Base(root)
	if !names.Valid(dirName) || !names.Valid(string(id)) {
		return TrashedItem{}, fmt.Errorf("the draft %s cannot be kept in the trash (its folder is %q)", c.Manifest.Name, dirName)
	}
	item := TrashedItem{ID: string(w.newID()), Kind: TrashCollection, Name: c.Manifest.Name, Path: dirName, Collection: id,
		CollectionName: c.Manifest.Name, DraftDir: dirName, TrashedAt: time.Now().UTC()}
	if err := w.Unmount(id); err != nil {
		return TrashedItem{}, err
	}
	files := filepath.Join(w.trashDir(), item.ID, "files")
	if err := os.MkdirAll(files, 0o750); err != nil {
		return TrashedItem{}, fmt.Errorf("making room in the trash: %w", err)
	}
	if err := os.Rename(root, filepath.Join(files, "collection")); err != nil {
		return TrashedItem{}, fmt.Errorf("moving the draft to the trash: %w", err)
	}
	if data := w.DataDir(id); dirExists(data) {
		if err := os.Rename(data, filepath.Join(files, "data")); err != nil {
			return item, fmt.Errorf("moving the draft's data to the trash: %w", err)
		}
	}
	return item, w.writeTrashed(item)
}

func dirExists(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// restoreDraft puts a trashed draft collection back among the drafts, with its data, and mounts it. It returns the
// name of the collection.
func (w *Workspace) restoreDraft(item TrashedItem) (string, error) {
	w.draftsMu.Lock()
	defer w.draftsMu.Unlock()
	from := filepath.Join(w.trashDir(), item.ID, "files")
	dir := filepath.Join(w.draftsDir(), item.DraftDir)
	for n := 2; dirExists(dir); n++ {
		dir = filepath.Join(w.draftsDir(), fmt.Sprintf("%s-restored-%d", item.DraftDir, n))
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
		return "", fmt.Errorf("restoring %s: %w", item.Name, err)
	}
	if err := os.Rename(filepath.Join(from, "collection"), dir); err != nil {
		return "", fmt.Errorf("restoring %s: %w", item.Name, err)
	}
	if data := filepath.Join(from, "data"); dirExists(data) && !dirExists(w.DataDir(item.Collection)) {
		if err := os.MkdirAll(filepath.Dir(w.DataDir(item.Collection)), 0o750); err != nil {
			return "", fmt.Errorf("restoring the data of %s: %w", item.Name, err)
		}
		if err := os.Rename(data, w.DataDir(item.Collection)); err != nil {
			return "", fmt.Errorf("restoring the data of %s: %w", item.Name, err)
		}
	}
	m, err := w.Mount(dir)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(filepath.Join(w.trashDir(), item.ID)); err != nil {
		return m.Name, fmt.Errorf("clearing the restored item from the trash: %w", err)
	}
	return m.Name, nil
}
