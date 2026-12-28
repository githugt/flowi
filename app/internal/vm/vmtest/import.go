// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.ImportBackend, over the state in Backend.

func (f *Backend) PreviewImportSource(src flowi.ImportSource, collection model.ID) (flowi.ImportPlan, error) {
	f.record("PreviewImport " + string(src.Kind) + " " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Previewed = append(f.Previewed, src.Data)
	f.PreviewedSources = append(f.PreviewedSources, src)
	return f.Plan, f.PreviewErr
}

func (f *Backend) ApplyImportReport(p flowi.ImportPlan, o flowi.ApplyOptions) (flowi.ImportReport, error) {
	f.record("ApplyImport " + string(p.Collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.ApplyOpts = append(f.ApplyOpts, o)
	if f.ApplyErr != nil {
		return flowi.ImportReport{}, f.ApplyErr
	}
	// What the real one does with the plan's files: new ones are written, existing ones replaced, kept or
	// found the same, by the options.
	var r flowi.ImportReport
	for _, file := range p.Files {
		if a := o.Actions[file.Rel]; a != "" && a != "separate" {
			switch a {
			case "leave":
				r.Left = append(r.Left, file)
			case "overwrite":
				r.Applied.Overwritten = append(r.Applied.Overwritten, flowi.ChangedBefore{Path: file.Rel})
			case "version":
				r.Applied.AddedVersions = append(r.Applied.AddedVersions, flowi.AddedVersion{Path: file.Rel, Label: "2"})
			case "scenario":
				r.Applied.Scenarios = append(r.Applied.Scenarios, file.Name)
			}
			continue
		}
		switch {
		case !file.Exists:
			r.Written = append(r.Written, file)
		case o.SkipExisting && !o.Overwrite:
			r.Kept = append(r.Kept, file)
		case file.Same:
			r.Unchanged = append(r.Unchanged, file)
		default:
			r.Replaced = append(r.Replaced, file)
		}
	}
	return r, nil
}

// PreviewImportActions says each action chosen for a duplicate would do what ChangeLines says.
func (f *Backend) PreviewImportActions(p flowi.ImportPlan, actions map[string]string) []flowi.ChangePreview {
	f.record("PreviewImportActions " + string(p.Collection))
	var out []flowi.ChangePreview
	for _, d := range p.Duplicates {
		if a := actions[d.Rel]; a == "overwrite" || a == "version" || a == "scenario" {
			out = append(out, flowi.ChangePreview{Request: d.BaseName, Action: a, Lines: f.ChangeLines})
		}
	}
	return out
}

// UndoImportActions records the call.
func (f *Backend) UndoImportActions(collection model.ID, applied flowi.AppliedChanges) error {
	f.record("UndoImportActions " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.UndoneRecordings = append(f.UndoneRecordings, applied)
	return f.UndoErr
}

// DuplicateOf answers with DuplicateFound, the request the collection is said to have for what is saved.
func (f *Backend) DuplicateOf(collection model.ID, _ model.Request, path string) (flowi.Duplicate, bool) {
	f.record("DuplicateOf " + string(collection) + " " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.DuplicateFound, f.DuplicateFound.Base != ""
}

// ApplyChange records the change and says it added a version (or what the change was), to the request DuplicateFound names.
func (f *Backend) ApplyChange(collection model.ID, ch importers.Change) (flowi.AppliedChanges, model.ID) {
	f.record("ApplyChange " + string(collection) + " " + ch.Action + " " + ch.Base)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.AppliedSaves = append(f.AppliedSaves, ch)
	var a flowi.AppliedChanges
	switch ch.Action {
	case importers.ChangeOverwrite:
		a.Overwritten = []flowi.ChangedBefore{{Path: ch.Base}}
	case importers.ChangeVersion:
		a.AddedVersions = []flowi.AddedVersion{{Path: ch.Base, Label: "2"}}
	case importers.ChangeScenario:
		a.Scenarios = []string{ch.Title}
	}
	return a, f.DuplicateID
}
