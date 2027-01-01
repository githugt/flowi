// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// cleanupTimeout bounds all the cleanups of a run together. They run once the flow is over, also when it was
// cancelled, so a request that never answers must not keep the run from finishing.
const cleanupTimeout = 60 * time.Second

// cleanupEntry is one thing a run registered for removal. with holds the real values: they are sent from memory,
// and the report only ever gets the masked text.
type cleanupEntry struct {
	res     report.Resource
	ref     model.Ref
	with    map[string]any
	headers map[string]string // never saved: they may be credentials
}

// ResolveRequest finds a request of this node's collection by its path or id.
func (rt *nodeRuntime) ResolveRequest(path string) (model.Ref, bool) {
	coll := rt.f.fs.collection
	i := slices.IndexFunc(coll.Requests, func(q model.Request) bool { return q.Path == path || string(q.ID) == path })
	if i < 0 {
		return model.Ref{}, false
	}
	return model.Ref{ID: coll.Requests[i].ID, Path: coll.Requests[i].Path}, true
}

// RegisterCleanup records how to remove something this run created; false when the collection has no such request.
func (rt *nodeRuntime) RegisterCleanup(c nodes.Cleanup) bool {
	ref, ok := rt.ResolveRequest(c.Request)
	if !ok {
		return false
	}
	e := &cleanupEntry{
		ref: ref, with: c.With, headers: c.Headers,
		res: report.Resource{Step: c.Step, Label: c.Label, Request: ref.Path, When: c.When, State: report.ResourcePending, Secret: c.Secret},
	}
	rt.r.mu.Lock()
	rt.r.cleanups = append(rt.r.cleanups, e)
	rt.r.mu.Unlock()
	return true
}

// runCleanups removes what the run registered, the last made first: a thing made from another goes before it. It runs
// when the flow is over, whatever the result, on a context that a cancel does not end. A cleanup that does not work
// leaves a warning and its entry as failed; it never changes the run's own result.
func (r *runner) runCleanups(ctx context.Context, status Status) {
	r.mu.Lock()
	entries := slices.Clone(r.cleanups)
	root := r.rootFrame
	r.mu.Unlock()
	if len(entries) == 0 || root == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	for _, e := range slices.Backward(entries) {
		if !cleanupWanted(e.res.When, status) {
			continue
		}
		r.removeOne(ctx, root, e)
	}
}

// cleanupWanted says whether a cleanup with this when runs after a run that ended with status.
func cleanupWanted(when string, status Status) bool {
	switch when {
	case "never":
		return false
	case "failed":
		return status != StatusPassed
	}
	return true
}

func (r *runner) removeOne(ctx context.Context, root *frame, e *cleanupEntry) {
	rt := &nodeRuntime{r: r, f: root, node: model.Node{ID: e.res.Step, Type: "cleanup"}, path: "cleanup/" + e.res.Step}
	out := rt.Request(ctx, nodes.RequestCall{Ref: e.ref, With: e.with, Headers: e.headers, Removal: true})
	r.mu.Lock()
	defer r.mu.Unlock()
	if out.Status == "" || out.Status == nodes.StatusPassed {
		e.res.State = report.ResourceCleaned
		return
	}
	e.res.State, e.res.Detail = report.ResourceFailed, strings.TrimSpace(firstMessage(out.Diags))
}

// resources is the report's list: every registered entry in the order it was made, with its state now. Values are the
// masked text.
func (r *runner) resources() []report.Resource {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cleanups) == 0 {
		return nil
	}
	m := r.secrets.current()
	out := make([]report.Resource, 0, len(r.cleanups))
	for _, e := range r.cleanups {
		res := e.res
		res.With = nodes.CleanupWith(e.with, m)
		// Before: a label or an error that named a secret was saved, and shown, as it was.
		res.Label, res.Detail = m.String(res.Label), m.String(res.Detail)
		out = append(out, res)
	}
	return out
}

// warnCleanups raises one warning for each cleanup that did not work.
func (r *runner) warnCleanups() {
	for _, res := range r.resources() {
		if res.State == report.ResourceFailed {
			r.warn(diag.New(diag.CodeRunCleanupFailed, diag.Location{}, map[string]string{"step": res.Step, "label": res.Label, "detail": res.Detail}))
		}
	}
}
