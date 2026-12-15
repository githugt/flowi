// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.ImportBackend = (*Workspace)(nil)

func (b *Workspace) PreviewImportSource(src flowi.ImportSource, collection model.ID) (flowi.ImportPlan, error) {
	b.guard.Check("PreviewImportSource")
	return b.w().Imports().Preview(src, collection)
}

func (b *Workspace) ApplyImportReport(p flowi.ImportPlan, o flowi.ApplyOptions) (flowi.ImportReport, error) {
	b.guard.Check("ApplyImportReport")
	return b.w().Imports().ApplyReport(p, o)
}
