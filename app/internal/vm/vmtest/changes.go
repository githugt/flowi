// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.ChangesBackend, over the state in Backend.

func (f *Backend) Impact(flowi.RequestTarget, string) (analysis.Report, diag.List, error) {
	f.record("Impact")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.ImpactReport, nil, nil
}

// Callers answers with what CallersOf holds for each requested request.
func (f *Backend) Callers(ts []flowi.RequestTarget) map[flowi.RequestTarget][]analysis.Caller {
	f.record("Callers")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	out := map[flowi.RequestTarget][]analysis.Caller{}
	for _, t := range ts {
		if c := f.CallersOf[t]; len(c) > 0 {
			out[t] = c
		}
	}
	return out
}

// FlowCallers answers with what FlowCallersOf holds for each requested flow.
func (f *Backend) FlowCallers(ts []flowi.FlowTarget) map[flowi.FlowTarget][]analysis.Caller {
	f.record("FlowCallers")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	out := map[flowi.FlowTarget][]analysis.Caller{}
	for _, t := range ts {
		if c := f.FlowCallersOf[t]; len(c) > 0 {
			out[t] = c
		}
	}
	return out
}

func (f *Backend) ImpactOfDraft(flowi.RequestTarget, model.Request) (analysis.Report, diag.List, error) {
	f.record("ImpactOfDraft")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.ImpactReport, nil, nil
}

func (f *Backend) CollectionImpact(collection model.ID) ([]analysis.Report, error) {
	f.record("CollectionImpact " + string(collection))
	return f.Check.Impacts, f.Check.Err
}

func (f *Backend) ReviewChanges(_ context.Context, collection model.ID) (changes.Report, error) {
	f.record("ReviewChanges " + string(collection))
	return f.Check.Review, f.Check.ReviewErr
}
