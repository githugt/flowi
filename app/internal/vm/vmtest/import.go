// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	flowi "github.com/githugt/flowi/lib"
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
