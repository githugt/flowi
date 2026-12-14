// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"strings"

	flowi "github.com/githugt/flowi/lib"
)

// The calls of vm.DriftBackend, over the state in Backend.

func (f *Backend) CheckAccess(_ context.Context, _ flowi.FlowTarget, o flowi.AccessOptions) (flowi.AccessReport, error) {
	f.record("CheckAccess " + o.Owner)
	return f.Check.Access, f.Check.Err
}

func (f *Backend) LastAccess(flowi.FlowTarget) (flowi.SavedAccess, bool) {
	f.record("LastAccess")
	if f.Check.Saved == nil {
		return flowi.SavedAccess{}, false
	}
	return *f.Check.Saved, true
}

func (f *Backend) AcceptDrift(_ flowi.DriftReport, requests []string) ([]flowi.SchemaChange, error) {
	f.record("AcceptDrift " + strings.Join(requests, ","))
	return f.Check.Accepted, f.Check.Err
}

func (f *Backend) CheckDrift(_ context.Context, _ flowi.FlowTarget, o flowi.DriftOptions) (flowi.DriftReport, error) {
	f.record("CheckDrift " + o.Env)
	return f.Check.Drift, f.Check.Err
}

func (f *Backend) CheckRequestDrift(_ context.Context, t flowi.RequestTarget, o flowi.SendOptions) (flowi.DriftReport, error) {
	f.record("CheckRequestDrift " + string(t.Request) + " " + o.Env)
	return f.Check.Drift, f.Check.Err
}
