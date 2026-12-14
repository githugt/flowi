// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// ChangesBackend is what a change touches: impact, callers and the review of a git change. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type ChangesBackend interface {
	Impact(t flowi.RequestTarget, version string) (analysis.Report, diag.List, error)
	// Callers lists the flow steps that run each request: what deleting it would leave pointing at nothing.
	Callers(ts []flowi.RequestTarget) map[flowi.RequestTarget][]analysis.Caller
	// FlowCallers lists what runs each flow, a subflow step or a hook: what deleting it would leave failing.
	FlowCallers(ts []flowi.FlowTarget) map[flowi.FlowTarget][]analysis.Caller
	// ImpactOfDraft is Impact for the request as it would be once the edited copy is saved.
	ImpactOfDraft(t flowi.RequestTarget, draft model.Request) (analysis.Report, diag.List, error)
	// CollectionImpact reports, for each request of the collection something uses, whether what uses it still fits its contract.
	CollectionImpact(collection model.ID) ([]analysis.Report, error)
	// ReviewChanges compares a collection with the last git commit: what changed in the app's terms, who uses it, what it
	// breaks and which new text looks like a credential. changes.ErrNotRepository and changes.ErrGitUnavailable say there
	// is nothing to review. It reads git and writes nothing.
	ReviewChanges(ctx context.Context, collection model.ID) (changes.Report, error)
}
