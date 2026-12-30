// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/store"
)

// Apply writes a previewed plan and reloads the collection.
// Existing files are checked again at apply time; see ApplyOptions.
func (fa Imports) Apply(p ImportPlan, o ApplyOptions) error {
	w := fa.w

	_, err := w.Imports().ApplyReport(p, o)
	return err
}

// ApplyReport is Imports.Apply that says what it did with each file: written,
// replaced, left as it was, or removed (see ImportReport). The report is what to tell
// the person, so "2 files imported" cannot hide that one of them was kept.
func (fa Imports) ApplyReport(p ImportPlan, o ApplyOptions) (ImportReport, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(p.Collection)
	w.mu.RUnlock()
	if !ok {
		return ImportReport{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(p.Collection)})
	}
	p, picked, left := w.withActions(p, o.Actions)
	changes, existing, err := importChanges(p)
	if err != nil {
		return ImportReport{}, err
	}
	if len(existing) > 0 && !o.Overwrite && !o.SkipExisting {
		return ImportReport{}, diagErr(diag.CodeImportExists, map[string]string{"count": strconv.Itoa(len(existing)), "files": strings.Join(existing, ", ")})
	}
	report := reportOf(p, changes, o)
	report.Left = left
	if o.SkipExisting && !o.Overwrite {
		changes = slices.DeleteFunc(changes, func(ch store.FileChange) bool { return ch.Old != nil })
	}
	writes, removals := splitRemovals(changes)
	if err := store.Apply(writes); err != nil {
		return ImportReport{}, err
	}
	for _, file := range removals {
		if err := rootpath.Removable(file); err != nil {
			return ImportReport{}, err
		}
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ImportReport{}, fmt.Errorf("removing %s: %w", file, err)
		}
	}
	if slices.ContainsFunc(p.Files, func(f PlannedFile) bool { return f.Workspace }) {
		if err := w.reloadEnvironments(); err != nil {
			return ImportReport{}, err
		}
	}
	if _, err = w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan}); err != nil {
		return ImportReport{}, err
	}
	w.noteImported(p, changes)
	w.applyChanges(p.Collection, picked, &report.Applied)
	return report, nil
}

// noteImported records, for each request and flow an import wrote as a new file, that it came from an import. One
// that already has activity (an overwrite) keeps it.
func (w *Workspace) noteImported(p ImportPlan, changes []store.FileChange) {
	fresh := map[string]bool{}
	for _, ch := range changes {
		if ch.Old == nil && ch.New != nil {
			fresh[ch.File] = true
		}
	}
	w.mu.RLock()
	c, ok := w.collection(p.Collection)
	w.mu.RUnlock()
	if !ok {
		return
	}
	for _, r := range c.Requests {
		if _, has := w.readActivityLocked(p.Collection, activityRequest, r.ID); fresh[r.File] && !has {
			w.noteOrigin(p.Collection, activityRequest, r.ID, OriginImported, "")
		}
	}
	for _, f := range c.Flows {
		if _, has := w.readActivityLocked(p.Collection, activityFlow, f.ID); fresh[f.File] && !has {
			w.noteOrigin(p.Collection, activityFlow, f.ID, OriginImported, "")
		}
	}
}

// splitRemovals separates files to write from files to remove (New nil).
func splitRemovals(changes []store.FileChange) ([]store.FileChange, []string) {
	var writes []store.FileChange
	var removals []string
	for _, ch := range changes {
		if ch.New == nil {
			removals = append(removals, ch.File)
		} else {
			writes = append(writes, ch)
		}
	}
	return writes, removals
}

// importChanges reads what is on disk now for each planned file.
func importChanges(p ImportPlan) ([]store.FileChange, []string, error) {
	var changes []store.FileChange
	var existing []string
	for _, f := range p.Files {
		old, err := os.ReadFile(f.File)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("reading %s: %w", f.File, err)
		}
		if old != nil {
			existing = append(existing, f.Rel)
		}
		changes = append(changes, store.FileChange{File: f.File, Old: old, New: p.data[f.File]})
	}
	return changes, existing, nil
}

func fileExists(file string) (bool, error) {
	_, err := os.Stat(file)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return false, fmt.Errorf("checking %s: %w", file, err)
}
