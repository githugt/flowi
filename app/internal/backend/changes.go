// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.ChangesBackend = (*Workspace)(nil)

func (b *Workspace) Impact(t flowi.RequestTarget, version string) (analysis.Report, diag.List, error) {
	b.guard.Check("Impact")
	return b.w().Analysis().Impact(t, version)
}

func (b *Workspace) Callers(ts []flowi.RequestTarget) map[flowi.RequestTarget][]analysis.Caller {
	b.guard.Check("Callers")
	return b.w().Analysis().Callers(ts)
}

func (b *Workspace) FlowCallers(ts []flowi.FlowTarget) map[flowi.FlowTarget][]analysis.Caller {
	b.guard.Check("FlowCallers")
	return b.w().Analysis().FlowCallers(ts)
}

func (b *Workspace) ImpactOfDraft(t flowi.RequestTarget, draft model.Request) (analysis.Report, diag.List, error) {
	b.guard.Check("ImpactOfDraft")
	return b.w().Analysis().ImpactOfDraft(t, draft)
}

func (b *Workspace) CollectionImpact(collection model.ID) ([]analysis.Report, error) {
	b.guard.Check("CollectionImpact")
	return b.w().Analysis().CollectionImpact(collection)
}

func (b *Workspace) ReviewChanges(ctx context.Context, collection model.ID) (changes.Report, error) {
	b.guard.Check("ReviewChanges")
	return b.w().Changes().Review(ctx, collection)
}
