// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
	"github.com/githugt/flowi/lib/workspace"
)

// Kinds of what the trash holds.
const (
	TrashRequest = "request"
	TrashFlow    = "flow"
	// TrashNotebook is a notebook: its Markdown file, which Trash.Restore puts back in its folder.
	TrashNotebook = "notebook"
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

// StaleDrafts moves the requests and flows of the Scratch draft that have not
// been changed for olderThan to the trash, unless open says they are in use or they were
// restored from the trash and not changed since (see keptDrafts). It returns what it
// moved. Only Scratch is swept: the other drafts were made on purpose. A request or flow
// is "changed" when its file was written.
func (fa Trash) StaleDrafts(olderThan time.Duration, open func(kind string, id model.ID) bool) ([]TrashedItem, error) {
	w := fa.w

	if olderThan <= 0 {
		return nil, nil
	}
	cutoff := time.Now().Add(-olderThan)
	return w.trashScratch(open, func(_, movable []draftRef) []draftRef {
		var out []draftRef
		for _, d := range movable {
			if d.mod.Before(cutoff) {
				out = append(out, d)
			}
		}
		return out
	})
}

// ExcessDrafts moves the oldest requests and flows of the Scratch draft to the trash while Scratch holds more
// than limit of them. Oldest is the one whose file was written longest ago. One that open says is in use, or that was
// restored from the trash and not changed since, is never moved, so Scratch may stay over limit when only those are
// left. Nothing is removed for good. A limit below 1 moves nothing.
func (fa Trash) ExcessDrafts(limit int, open func(kind string, id model.ID) bool) ([]TrashedItem, error) {
	w := fa.w

	if limit < 1 {
		return nil, nil
	}
	return w.trashScratch(open, func(all, movable []draftRef) []draftRef {
		excess := len(all) - limit
		if excess <= 0 {
			return nil
		}
		slices.SortFunc(movable, func(a, b draftRef) int {
			if c := a.mod.Compare(b.mod); c != 0 {
				return c
			}
			return strings.Compare(a.file, b.file)
		})
		return movable[:min(excess, len(movable))]
	})
}

// draftRef is a request or flow of Scratch.
type draftRef struct {
	kind, name, path, file string
	id                     model.ID
	mod                    time.Time
	files                  []string
}

// trashScratch moves to the trash the drafts that choose picks. choose gets every request and flow of Scratch, and
// those among them that may move: not open in a tab and not kept (restored from the trash and not changed since).
func (w *Workspace) trashScratch(open func(kind string, id model.ID) bool, choose func(all, movable []draftRef) []draftRef) ([]TrashedItem, error) {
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
	all, movable := w.scratchDrafts(c, open)
	picked := choose(all, movable)
	if len(picked) == 0 {
		return nil, nil
	}
	var moved []TrashedItem
	for _, d := range picked {
		item, err := w.trashFiles(c, d.kind, d.name, d.path, d.files, "")
		if err != nil {
			return moved, err
		}
		moved = append(moved, item)
	}
	if _, err := w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan}); err != nil {
		return moved, err
	}
	return moved, nil
}

// scratchDrafts lists the requests and flows of Scratch, and those among them that may be moved to the trash.
func (w *Workspace) scratchDrafts(c model.Collection, open func(kind string, id model.ID) bool) (all, movable []draftRef) {
	kept := w.keptDrafts()
	add := func(d draftRef) {
		all = append(all, d)
		inUse := open != nil && open(d.kind, d.id)
		if !inUse && !kept.holds(d.file, d.mod) {
			movable = append(movable, d)
		}
	}
	for _, r := range c.Requests {
		if info, err := os.Stat(r.File); err == nil {
			add(draftRef{kind: TrashRequest, id: r.ID, name: r.Name, path: r.Path, file: r.File, mod: info.ModTime(), files: requestFiles(c, r)})
		}
	}
	for _, f := range c.Flows {
		if info, err := os.Stat(f.File); err == nil {
			add(draftRef{kind: TrashFlow, id: f.ID, name: f.Name, path: f.Path, file: f.File, mod: info.ModTime(), files: flowFiles(c, f)})
		}
	}
	return all, movable
}

// keptDraftsFile remembers the drafts that were restored from the trash: a draft someone took back is not moved to the
// trash again by the automatic rules, whatever its age or the number of drafts, until it is changed.
func (w *Workspace) keptDraftsFile() string {
	return filepath.Join(workspace.UserDir(w.opts.Paths, w.opts.Name, workspace.DefaultUser), "kept-drafts.json")
}

// keptDrafts maps the file of a restored draft to the time it was last written when it was restored.
type keptDrafts map[string]int64

// holds reports that the draft in file, last written at mod, is still as it was restored.
func (k keptDrafts) holds(file string, mod time.Time) bool {
	at, ok := k[file]
	return ok && at == mod.UnixNano()
}

// keptDrafts reads the list; a missing or unreadable file is an empty list, which only means a restored draft can be moved again.
func (w *Workspace) keptDrafts() keptDrafts {
	data, err := os.ReadFile(w.keptDraftsFile())
	if err != nil {
		return keptDrafts{}
	}
	var k keptDrafts
	if json.Unmarshal(data, &k) != nil || k == nil {
		return keptDrafts{}
	}
	return k
}

// keepDraft remembers that file, as it is now, was restored from the trash. Entries of files that are gone or have
// changed are dropped on the way. The caller holds draftsMu.
func (w *Workspace) keepDraft(file string) error {
	k := w.keptDrafts()
	for f, at := range k {
		if info, err := os.Stat(f); err != nil || info.ModTime().UnixNano() != at {
			delete(k, f)
		}
	}
	info, err := os.Stat(file)
	if err != nil {
		return fmt.Errorf("remembering the restored draft: %w", err)
	}
	k[file] = info.ModTime().UnixNano()
	data, err := json.Marshal(k)
	if err != nil {
		return fmt.Errorf("remembering the restored draft: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(w.keptDraftsFile()), 0o750); err != nil {
		return fmt.Errorf("remembering the restored draft: %w", err)
	}
	return os.WriteFile(w.keptDraftsFile(), data, 0o600)
}

// PurgeOlderThan removes for good the items that were moved to the trash more than age ago, and returns how many
// it removed. An age of 0 or less removes nothing.
func (fa Trash) PurgeOlderThan(age time.Duration) (int, error) {
	w := fa.w

	if age <= 0 {
		return 0, nil
	}
	items, err := w.Trash().List()
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().Add(-age)
	removed := 0
	for _, it := range items {
		if !it.TrashedAt.Before(cutoff) {
			continue
		}
		if err := w.Trash().Delete(it.ID); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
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
	for _, rel := range files { // all are checked before any goes, so none is left half moved
		if err := rootpath.Removable(filepath.Join(c.Root, filepath.FromSlash(rel))); err != nil {
			return TrashedItem{}, err
		}
	}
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

// List lists what the trash holds, newest first. An entry that cannot be
// read is left out: it can still be removed with Trash.Empty.
func (fa Trash) List() ([]TrashedItem, error) {
	w := fa.w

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

// trashedItemSafe reports whether item.json names only places Trash.Restore
// may write: a known kind, and files that sit under the item's own path inside
// requests/ or flows/, each segment a plain name. item.json is plain data on
// disk, so a damaged or edited one must not steer a restore outside Scratch.
func trashedItemSafe(item TrashedItem) bool {
	if item.Kind == TrashCollection {
		return names.Valid(item.DraftDir) && names.Valid(string(item.Collection)) && len(item.Files) == 0
	}
	tree, ok := item.tree()
	if item.Kind == TrashNotebook {
		// A notebook's name may hold spaces and sit in folders, so it is vetted as a notebook's name; its one file is the
		// page itself.
		return ok && validNotebookName(item.Path) && len(item.Files) == 1 && item.Files[0] == notebooksDir+"/"+item.Path+".md"
	}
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
	tree, ok := map[string]string{TrashRequest: "requests", TrashFlow: "flows", TrashNotebook: notebooksDir}[kind]
	return tree, ok
}

// validRelPath reports whether every "/"-separated segment of p is a plain name.
func validRelPath(p string) bool {
	return p != "" && !slices.ContainsFunc(strings.Split(p, "/"), func(seg string) bool { return !names.Valid(seg) })
}

// DeleteRequest takes request t out of its collection into the trash instead of removing it for good: its
// file and what sits beside it (examples, schemas) can come back with Trash.Restore. Flows that use it are not
// rewritten; Validate reports them. An unknown request is FLW-REQ-001.
//
// A fresh request (see requestIsFresh) is the exception: it is removed for good and the item returned is empty (ID
// ""), since a blank request is not worth keeping.
//
// Before: a delete in the tree removed the files at once and nothing could bring them back.
func (fa Trash) DeleteRequest(t RequestTarget) (TrashedItem, error) {
	w := fa.w

	c, r, err := w.requestFor(t)
	if err != nil {
		return TrashedItem{}, err
	}
	if w.requestIsFresh(t) {
		// Nothing was made of it: it goes for good and leaves no item, so there is nothing to restore or undo.
		return TrashedItem{}, w.Requests().Delete(t)
	}
	item, err := w.trashDeleted(c, TrashRequest, r.Name, r.Path, requestFiles(c, r))
	if err != nil {
		return TrashedItem{}, err
	}
	w.forgetActivity(t.Collection, activityRequest, r.ID)
	return item, nil
}

// DeleteFlow is Trash.DeleteRequest for a flow and its canvas layout. An unknown flow is FLW-FLOW-002.
func (fa Trash) DeleteFlow(t FlowTarget) (TrashedItem, error) {
	w := fa.w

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

// DeleteNotebook takes a notebook out of its collection into the trash: it can come back with Trash.Restore, to its folder
// when that is still free. An unknown notebook is ErrNoNotebook.
//
// Before: a notebook could not be deleted from the app at all.
func (fa Trash) DeleteNotebook(collection model.ID, name string) (TrashedItem, error) {
	w := fa.w

	file, err := w.notebookFile(collection, name)
	if err != nil {
		return TrashedItem{}, err
	}
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return TrashedItem{}, fmt.Errorf("%q: %w", name, ErrNoNotebook)
	}
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return TrashedItem{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	item, err := w.trashDeleted(c, TrashNotebook, path.Base(name), name, []string{notebooksDir + "/" + name + ".md"})
	if err != nil {
		return TrashedItem{}, err
	}
	pruneEmptyFolders(filepath.Dir(file), w, collection)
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

// Restore puts a trashed request or flow back: into the collection a deleted item came from while that is
// still mounted, otherwise into Scratch. It keeps the old name or, when that is taken, the next free
// "<name>-restored". It returns the path it got.
func (fa Trash) Restore(id string) (string, error) {
	w := fa.w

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
	destination := func(rel string) string {
		return filepath.Join(c.Root, filepath.FromSlash(strings.Replace(rel, tree+"/"+item.Path, tree+"/"+path, 1)))
	}
	for _, rel := range item.Files { // all are checked before any goes, so none is left half restored
		if err := rootpath.Removable(destination(rel)); err != nil {
			return "", err
		}
	}
	var restored []string
	for _, rel := range item.Files {
		from := filepath.Join(w.trashDir(), id, "files", filepath.FromSlash(rel))
		to := destination(rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
			return "", fmt.Errorf("restoring %s: %w", rel, err)
		}
		if err := os.Rename(from, to); err != nil {
			return "", fmt.Errorf("restoring %s: %w", rel, err)
		}
		restored = append(restored, to)
	}
	if err := w.keepIfScratch(c, item, restored); err != nil {
		return "", err
	}
	if err := os.RemoveAll(filepath.Join(w.trashDir(), id)); err != nil {
		return path, fmt.Errorf("clearing the restored item from the trash: %w", err)
	}
	_, err = w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan})
	return path, err
}

// keepIfScratch remembers a request or flow that came back into Scratch, so the automatic moves to the trash leave it
// alone. The first restored file is the request's or the flow's own.
func (w *Workspace) keepIfScratch(c model.Collection, item TrashedItem, restored []string) error {
	if len(restored) == 0 || (item.Kind != TrashRequest && item.Kind != TrashFlow) {
		return nil
	}
	m, err := w.scratch()
	if err != nil || m.ID != c.Manifest.ID {
		return nil //nolint:nilerr // a restore into another collection is not a draft; nothing to remember
	}
	return w.keepDraft(restored[0])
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
	suffix := map[string]string{TrashRequest: ".req.yaml", TrashFlow: flowSuffix, TrashNotebook: ".md"}[kind] // a folder has none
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

// Delete removes one item for good.
func (fa Trash) Delete(id string) error {
	w := fa.w

	if !names.Valid(id) {
		return fmt.Errorf("%q is not an item of the trash", id)
	}
	if err := os.RemoveAll(filepath.Join(w.trashDir(), id)); err != nil {
		return fmt.Errorf("removing %s from the trash: %w", id, err)
	}
	return nil
}

// Empty removes everything in the trash for good.
func (fa Trash) Empty() error {
	w := fa.w

	if err := os.RemoveAll(w.trashDir()); err != nil {
		return fmt.Errorf("emptying the trash: %w", err)
	}
	return nil
}

// DeleteFolder takes folder path under tree ("requests" or "flows") of collection, with everything in it, out
// of the collection into the trash as one item: Trash.Restore puts the whole folder back, its _folder.yaml too. A bad
// tree or path is FLW-WRITE-007.
//
// Before: a folder was removed for good, the one delete that had no Trash and no Undo.
func (fa Trash) DeleteFolder(collection model.ID, tree, path string) (TrashedItem, error) {
	w := fa.w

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
	if err := rootpath.Removable(dir); err != nil {
		return TrashedItem{}, err
	}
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

// Draft takes draft collection id out of the workspace into the trash instead of removing it for good: its
// directory and its data (history, saved responses, cookies) wait there, and Trash.Restore mounts it again. User
// folders are never touched (ErrNotDraft).
//
// Before: discarding a draft collection deleted it and its data on the spot.
func (fa Trash) Draft(id model.ID) (TrashedItem, error) {
	w := fa.w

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
	if err := w.Collections().Unmount(id); err != nil {
		return TrashedItem{}, err
	}
	files := filepath.Join(w.trashDir(), item.ID, "files")
	if err := os.MkdirAll(files, 0o750); err != nil {
		return TrashedItem{}, fmt.Errorf("making room in the trash: %w", err)
	}
	if err := os.Rename(root, filepath.Join(files, "collection")); err != nil {
		return TrashedItem{}, fmt.Errorf("moving the draft to the trash: %w", err)
	}
	if data := w.Collections().DataDir(id); workspace.DirExists(data) {
		if err := os.Rename(data, filepath.Join(files, "data")); err != nil {
			return item, fmt.Errorf("moving the draft's data to the trash: %w", err)
		}
	}
	return item, w.writeTrashed(item)
}

// restoreDraft puts a trashed draft collection back among the drafts, with its data, and mounts it. It returns the
// name of the collection.
func (w *Workspace) restoreDraft(item TrashedItem) (string, error) {
	w.draftsMu.Lock()
	defer w.draftsMu.Unlock()
	from := filepath.Join(w.trashDir(), item.ID, "files")
	dir := filepath.Join(w.draftsDir(), item.DraftDir)
	for n := 2; workspace.DirExists(dir); n++ {
		dir = filepath.Join(w.draftsDir(), fmt.Sprintf("%s-restored-%d", item.DraftDir, n))
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
		return "", fmt.Errorf("restoring %s: %w", item.Name, err)
	}
	if err := os.Rename(filepath.Join(from, "collection"), dir); err != nil {
		return "", fmt.Errorf("restoring %s: %w", item.Name, err)
	}
	if data := filepath.Join(from, "data"); workspace.DirExists(data) && !workspace.DirExists(w.Collections().DataDir(item.Collection)) {
		if err := os.MkdirAll(filepath.Dir(w.Collections().DataDir(item.Collection)), 0o750); err != nil {
			return "", fmt.Errorf("restoring the data of %s: %w", item.Name, err)
		}
		if err := os.Rename(data, w.Collections().DataDir(item.Collection)); err != nil {
			return "", fmt.Errorf("restoring the data of %s: %w", item.Name, err)
		}
	}
	m, err := w.Collections().Mount(dir)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(filepath.Join(w.trashDir(), item.ID)); err != nil {
		return m.Name, fmt.Errorf("clearing the restored item from the trash: %w", err)
	}
	return m.Name, nil
}

// markPristine remembers the request's file as it is now as what its creation made, for requestIsFresh. A failure is
// dropped: without the mark the request is just kept in the trash when deleted, which is the safe side.
func (w *Workspace) markPristine(t RequestTarget) {
	_, r, err := w.requestFor(t)
	if err != nil {
		return
	}
	sum, err := w.sumOf(r.File)
	if err != nil {
		return
	}
	w.activityMu.Lock()
	defer w.activityMu.Unlock()
	a, ok := w.readActivity(t.Collection, activityRequest, r.ID)
	if !ok {
		a = Activity{Kind: activityRequest, ID: r.ID, Origin: OriginCreated, Created: time.Now()}
	}
	a.Pristine = sum
	w.writeActivity(t.Collection, a)
}

// requestIsFresh says whether request t is exactly what its creation made and nothing has happened to it since:
// its file is byte for byte what the starter wrote (the pristine mark, kept by newBlankRequest), it was never sent, it
// has no unsaved working copy, and nothing sits beside it (saved examples, schemas). Anything else, including a
// request made by an import, a copy, or by hand in a file, is not fresh: a request without the mark is never
// called fresh, so this errs towards keeping.
func (w *Workspace) requestIsFresh(t RequestTarget) bool {
	c, r, err := w.requestFor(t)
	if err != nil {
		return false
	}
	a, ok := w.readActivityLocked(t.Collection, activityRequest, r.ID)
	if !ok || a.Pristine == "" || a.Runs > 0 || r.Edit != nil {
		return false
	}
	if _, err := os.Stat(w.editFile(t.Collection, r.ID)); err == nil {
		return false
	}
	if len(requestFiles(c, r)) != 1 {
		return false
	}
	sum, err := w.sumOf(r.File)
	return err == nil && sum == a.Pristine
}
