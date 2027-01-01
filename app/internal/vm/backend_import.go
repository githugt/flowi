// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// ImportBackend is the import wizard. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type ImportBackend interface {
	PreviewImportSource(src flowi.ImportSource, collection model.ID) (flowi.ImportPlan, error)
	// ApplyImportReport writes a plan and says what it did with each file (written, replaced, kept).
	ApplyImportReport(p flowi.ImportPlan, o flowi.ApplyOptions) (flowi.ImportReport, error)
	// PreviewImportActions says what the actions chosen for duplicates would change in the requests the collection has.
	PreviewImportActions(p flowi.ImportPlan, actions map[string]string) []flowi.ChangePreview
	// UndoImportActions puts back what an import replaced, and takes away the versions it added.
	UndoImportActions(collection model.ID, applied flowi.AppliedChanges) error
}
