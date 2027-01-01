// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"errors"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// The calls of vm.RunnerBackend, over the state in Backend.

// TryFlow answers like RunFlow (RunFor, else NextRun) and keeps the draft, the options and the context of the latest try.
func (f *Backend) TryFlow(ctx context.Context, _ model.ID, draft model.Flow, o flowi.RunOptions) (vm.Running, error) {
	f.record("TryFlow")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.LastTryDraft, f.LastTryOptions, f.LastTryContext = draft, o, ctx
	if f.TryErr != nil {
		return nil, f.TryErr
	}
	if f.RunFor != nil {
		r, err := f.RunFor(o)
		if err != nil {
			return nil, err
		}
		return r, nil
	}
	if f.NextRun == nil {
		return nil, errors.New("no run prepared")
	}
	return f.NextRun, nil
}

func (f *Backend) RunFlow(ctx context.Context, _ flowi.FlowTarget, o flowi.RunOptions) (vm.Running, error) {
	f.record("RunFlow")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.LastRunOptions = o
	f.LastRunContext = ctx
	f.RunOptionsLog = append(f.RunOptionsLog, o)
	if f.RunFor != nil {
		r, err := f.RunFor(o)
		if err != nil {
			return nil, err
		}
		return r, nil
	}
	if f.NextRun == nil {
		return nil, errors.New("no run prepared")
	}
	return f.NextRun, nil
}

// LoadFlow answers with what LoadFor makes of the options; without it a load test is an error.
func (f *Backend) LoadFlow(ctx context.Context, _ flowi.FlowTarget, o flowi.LoadOptions) (flowi.LoadResult, error) {
	f.record("LoadFlow")
	f.Mu.Lock()
	f.LastLoadOptions, f.LastLoadContext = o, ctx
	load := f.LoadFor
	f.Mu.Unlock()
	if load == nil {
		return flowi.LoadResult{}, errors.New("no load test prepared")
	}
	return load(o)
}
