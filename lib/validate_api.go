// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/yamlpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/store"
	"github.com/githugt/flowi/lib/validate"
)

// Validate returns every problem in the workspace: load diagnostics,
// cross-file validation and contract warnings, positioned and sorted.
func (fa Maintenance) Validate() diag.List {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.positioned(slices.Concat(w.structuralDiags(), w.contractWarnings(w.collections), w.specDiags(w.collections), w.deprecatedDiags(w.collections)))
}

// validateStructure is Validate without the contract phase.
func (w *Workspace) validateStructure() diag.List {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.positioned(w.structuralDiags())
}

// structuralDiags are load diagnostics and cross-file validation, without
// the contract phase: what decides whether a send or run may start.
// Callers hold mu.
func (w *Workspace) structuralDiags() diag.List {
	return slices.Concat(w.loadDiags, validate.Validate(validate.Target{Collections: w.collections, AllowDatasetWrites: w.allowDatasetWrites(), DatasetReadOnly: w.datasetReadOnly()}), w.scheduleDiags(), w.allDraftDiags())
}

// allDraftDiags are the unreadable working copies of every collection. Callers hold mu.
func (w *Workspace) allDraftDiags() diag.List {
	var out diag.List
	for _, c := range w.collections {
		out = append(out, w.draftDiags(c)...)
	}
	return out
}

// ValidateDir validates the collection in dir, mounted or not, with the
// mounted collections available as dependencies. Only problems in dir's
// own files are returned.
func (fa Maintenance) ValidateDir(dir string) (diag.List, error) {
	w := fa.w

	c, loadDiags, err := w.store.Load(dir)
	if errors.Is(err, store.ErrNotCollection) {
		return nil, diag.List{notCollection(dir)}.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", dir, err)
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	target := withCollection(w.collections, c)
	all := slices.Concat(loadDiags, validate.Validate(validate.Target{Collections: target, AllowDatasetWrites: w.allowDatasetWrites(), DatasetReadOnly: w.datasetReadOnly()}), w.contractWarnings(target), w.deprecatedDiags([]model.Collection{c}))
	inDir := slices.DeleteFunc(all, func(d diag.Diagnostic) bool { return !within(c.Root, d.File) })
	inDir = dropIgnored(inDir, []string{c.Root}) // c may not be mounted, so positioned does not know its choices
	return w.positioned(inDir), nil
}

// withCollection returns cs with c added, replacing any loaded copy of the
// same collection.
func withCollection(cs []model.Collection, c model.Collection) []model.Collection {
	out := slices.DeleteFunc(slices.Clone(cs), func(x model.Collection) bool { return x.Manifest.ID == c.Manifest.ID })
	return append(out, c)
}

func within(root, file string) bool {
	rel, err := filepath.Rel(root, file)
	return err == nil && !strings.HasPrefix(rel, "..")
}

// positioned fills in positions from YAML paths and sorts. Callers hold mu.
//
// What a collection chose not to be told about (see IgnoredProblemsFile) is left out here, so every list of problems
// agrees: the Problems panel, a validation, and the findings about a description.
func (w *Workspace) positioned(l diag.List) diag.List {
	l = dropIgnored(l, w.ignoreRoots())
	out := make(diag.List, 0, len(l))
	for _, d := range l {
		d = w.store.Locate(d)
		if d.Pos.Line == 0 && d.File == w.model.File && d.Path != "" {
			d = w.locateInFile(d)
		}
		if d.Pos.Line == 0 && d.Path != "" && IsSpecDiagnostic(d) {
			d = w.locateInKept(d)
		}
		out = append(out, d)
	}
	return out.Sorted()
}

// locateInFile positions diagnostics on files the store did not load, such
// as workspace.yaml.
func (w *Workspace) locateInFile(d diag.Diagnostic) diag.Diagnostic {
	data, err := os.ReadFile(d.File)
	if err != nil {
		return d // position is a convenience; the diagnostic stands without it
	}
	if pos, ok := w.codec.Locate(data, d.Path); ok {
		d.Pos = pos
	}
	return d
}

// locateInKept positions a finding about a kept description. The path was found in the description with its overlays
// laid over it, so a place an overlay added is not in the file: the line is then that of the nearest place above it
// that is.
func (w *Workspace) locateInKept(d diag.Diagnostic) diag.Diagnostic {
	data, err := os.ReadFile(d.File)
	if err != nil {
		return d
	}
	for p := d.Path; p != "$" && p != ""; p = yamlpath.Parent(p) {
		if pos, ok := w.codec.Locate(data, p); ok {
			d.Pos = keyLine(data, pos)
			return d
		}
	}
	return d
}

// keyLine moves a position that is the first line of a block mapping or list to the "key:" line above it, which is the
// line a person looks for: the place found for "$.paths./pets.get" is its first field, one line below "get:".
func keyLine(data []byte, pos diag.Position) diag.Position {
	lines := strings.Split(string(data), "\n")
	if pos.Line < 2 || pos.Line > len(lines) {
		return pos
	}
	above := strings.TrimRight(lines[pos.Line-2], " \t\r")
	if !strings.HasSuffix(above, ":") {
		return pos
	}
	return diag.Position{Line: pos.Line - 1, Column: len(above) - len(strings.TrimLeft(above, " \t")) + 1}
}

// datasetReadOnly is the datasets.read_only setting as the user's own layers have it. Callers hold mu.
func (w *Workspace) datasetReadOnly() bool {
	v, _ := settings.Resolve(w.schema, w.settingsLayers(Scope{})...).Get("datasets.read_only")
	on, _ := v.Value.(bool)
	return on
}

// allowDatasetWrites is the datasets.allow_writes setting, which only the user's own settings can turn on.
// Callers hold mu (Settings would lock it again).
func (w *Workspace) allowDatasetWrites() bool {
	v, _ := settings.Resolve(w.schema, w.settingsLayers(Scope{})...).Get("datasets.allow_writes")
	allowed, _ := v.Value.(bool)
	return allowed
}
