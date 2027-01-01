// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.ImportBackend = (*Workspace)(nil)

func (b *Workspace) PreviewImportSource(src flowi.ImportSource, collection model.ID) (flowi.ImportPlan, error) {
	b.guard.Check("PreviewImportSource")
	return b.w().Imports().Preview(src, collection)
}

func (b *Workspace) PreviewImportActions(p flowi.ImportPlan, actions map[string]string) []flowi.ChangePreview {
	b.guard.Check("PreviewImportActions")
	return b.w().Imports().PreviewActions(p, actions)
}

func (b *Workspace) UndoImportActions(collection model.ID, applied flowi.AppliedChanges) error {
	b.guard.Check("UndoImportActions")
	return b.w().Imports().UndoActions(collection, applied)
}

func (b *Workspace) ApplyImportReport(p flowi.ImportPlan, o flowi.ApplyOptions) (flowi.ImportReport, error) {
	b.guard.Check("ApplyImportReport")
	return b.w().Imports().ApplyReport(p, o)
}

// DuplicateOf says whether the collection has a request that does what req does.
func (b *Workspace) DuplicateOf(collection model.ID, req model.Request, path string) (flowi.Duplicate, bool) {
	b.guard.Check("DuplicateOf")
	return b.w().DuplicateOf(collection, req, path)
}

// ApplyChange does one change to a request the collection has.
func (b *Workspace) ApplyChange(collection model.ID, ch importers.Change) (flowi.AppliedChanges, model.ID) {
	b.guard.Check("ApplyChange")
	return b.w().ApplyChange(collection, ch)
}
