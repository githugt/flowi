// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/sendscope"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/validate"
)

// TryRun is a run of a flow that has no file, in progress. It is what engine.Run is, with the report the engine always
// writes already gone by the time Wait returns.
type TryRun struct {
	run *engine.Run
}

// Events streams the run's events; it is closed when the run ends. Like engine.Run's, it must be drained.
func (r *TryRun) Events() <-chan engine.Event { return r.run.Events() }

// Wait blocks until the run has ended and returns its result. ReportFile and Saved are empty: the files they name were
// in a folder that was removed when the run ended. Report, the masked report in memory, is whole.
func (r *TryRun) Wait() engine.RunResult {
	res := r.run.Wait()
	res.ReportFile, res.Saved = "", nil
	return res
}

// Try runs draft, a flow that has no file (one a program built and nobody has saved), against env, and sends its
// requests for real. It is what "try it before creating it" needs, and it leaves nothing of the flow behind: no flow
// in the collection, no run in any flow's history, no activity, no schedule, nothing learned about response schemas
// and no value kept for later sends.
//
// The engine runs a flow definition handed to it (engine.RunInput.Flow) without asking the workspace for the flow, so
// the draft runs as it is; what it cannot skip is writing the run's report under the data folder, named by the flow's
// id. So the run gets a data folder of its own, a new temporary one that is removed when the run ends (also when it is
// cancelled), and the report, the cookies and anything the requests save go there. The flow is given an id nobody
// else has. Cancelling ctx stops the run as for Flows.Run.
//
// o.Only, o.Prior and o.PriorVars work as for Flows.Run: the run covers just those top-level steps and reads the others'
// outputs and the flow's variables from an earlier try (the chain builder's "run the cleanup anyway").
//
// Like Flows.Run, it refuses with a *diag.ListError before anything is sent when the collection has errors, the
// environment does not exist, an input is missing or the draft itself does not validate (the same checks as
// Flows.PreviewNew's problems, errors only).
//
// Before: Flows.Run needed a saved flow, so a flow built by a program could only be tried after it was created, and a
// wrong value then sat in a file and in the flow's history.
func (fa Flows) Try(ctx context.Context, collection model.ID, draft model.Flow, o RunOptions) (*TryRun, error) {
	w := fa.w

	c, f, err := w.draftIn(collection, draft)
	if err != nil {
		return nil, err
	}
	o = w.asReplay(collection, o) // before: a try in a bundle's collection sent for real
	o = w.withDocumentEnv(collection, o)
	c = withRequests(w.reaching(c, o.Reach), o.DraftRequests)
	if _, missing := flowioverlay.Resolve(c.Overlays, o.Overlay, ""); o.Overlay != "" && missing != "" {
		return nil, diagErr(diag.CodeOverlayNotFound, map[string]string{"name": missing})
	}
	if err := w.sendable(c, o.Env, sendscope.OfFlow(w.Collections().List(), f)); err != nil {
		return nil, err
	}
	if err := w.draftErrors(c, f); err != nil {
		return nil, err
	}
	if err := checkInputs(f, o.Inputs); err != nil {
		return nil, err
	}
	environ := w.runEnviron(c, o)
	if !o.Offline {
		if err := w.unlockWith(c, o.Env, environ); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp("", "flowi-try-")
	if err != nil {
		return nil, fmt.Errorf("making a folder for the run: %w", err)
	}
	in := engine.RunInput{Collection: c, Flow: f, Env: o.Env, PreferVersion: o.PreferVersion, Inputs: o.Inputs, Seed: o.Seed, Grace: o.Grace, Overlay: o.Overlay, Trigger: o.Trigger, Purpose: o.Purpose,
		Only: o.Only, Prior: o.Prior, PriorVars: o.PriorVars, ReportOf: o.reportOf}
	deps := w.confine(w.engineDeps(), o, environ) // Before: a try of a replay could still ask the person's secret providers
	if len(o.Reach) > 0 {
		deps.Lookup = reachLookup{Lookup: deps.Lookup, reach: o.Reach}
	}
	if len(o.DraftRequests) > 0 {
		deps.Lookup = draftLookup{Lookup: deps.Lookup, collection: collection, drafts: o.DraftRequests}
	}
	deps.DataDir = func(model.ID) string { return dir }
	deps.CookieStore = nil // the jar is a file in dir: the real one is neither read nor changed
	deps.Schemas = nil     // a try must not learn or check response schemas: that would move what the links rest on
	deps.Saved = nil       // and no value it extracts outlives it
	if len(o.Kept) > 0 {
		deps.Saved = engine.NewSaved() // the run's own, holding what the steps left out would have kept
		for name, v := range o.Kept {
			deps.Saved.Keep(model.KeepGlobal, "", "", name, v)
		}
	}
	deps.OnRun = func(engine.RunResult) {
		// The folder is ours (made above) and holds only this run's files. A failure to remove it leaves a temporary
		// folder behind, which the operating system clears; there is nobody to tell.
		_ = os.RemoveAll(dir)
	}
	return &TryRun{run: engine.StartRun(ctx, deps, in)}, nil
}

// withRequests is c with each of drafts in place of its request of the same id. The collection given is not changed.
func withRequests(c model.Collection, drafts []model.Request) model.Collection {
	if len(drafts) == 0 {
		return c
	}
	c.Requests = slices.Clone(c.Requests)
	for _, d := range drafts {
		if i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == d.ID }); i >= 0 {
			c.Requests[i] = d
		}
	}
	return c
}

// draftLookup is the engine's view of the workspace with a try's draft requests in the collection they belong to: a
// step resolves its request through the lookup, not through the collection the run was handed.
type draftLookup struct {
	engine.Lookup
	collection model.ID
	drafts     []model.Request
}

func (l draftLookup) Collection(id model.ID) (model.Collection, bool) {
	c, ok := l.Lookup.Collection(id)
	if ok && id == l.collection {
		c = withRequests(c, l.drafts)
	}
	return c, ok
}

func (l draftLookup) Request(ref model.Ref, from model.ID) (model.Collection, model.Request, bool) {
	c, r, ok := l.Lookup.Request(ref, from)
	if !ok || c.Manifest.ID != l.collection {
		return c, r, ok
	}
	c = withRequests(c, l.drafts)
	if i := slices.IndexFunc(l.drafts, func(d model.Request) bool { return d.ID == r.ID }); i >= 0 {
		r = l.drafts[i]
	}
	return c, r, true
}

// DraftWrites lists the steps of draft, a flow that has no file, that send something that changes data, as
// Flows.Writes does for a saved flow: the question before a try in a protected environment.
func (fa Flows) DraftWrites(collection model.ID, draft model.Flow) ([]FlowWrite, error) {
	w := fa.w

	c, f, err := w.draftIn(collection, draft)
	if err != nil {
		return nil, err
	}
	return w.writesOfFlow(c, f), nil
}

// draftIn finds the collection and gives the draft the identity of a flow that is not there: an id of its own, a path
// no flow has and a file that is never written.
func (w *Workspace) draftIn(collection model.ID, draft model.Flow) (model.Collection, model.Flow, error) {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return model.Collection{}, model.Flow{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	draft.ID = w.newID()
	draft.Path = "try-" + strings.ToLower(string(draft.ID))
	draft.File = filepath.Join(c.Root, "flows", draft.Path+flowSuffix)
	return c, draft, nil
}

// draftErrors is the error-level problems validation finds in f once it is among c's flows, or nil.
func (w *Workspace) draftErrors(c model.Collection, f model.Flow) error {
	c.Flows = append(slices.Clone(c.Flows), f)
	w.mu.RLock()
	all := validate.Validate(validate.Target{Collections: withCollection(w.collections, c), AllowDatasetWrites: w.allowDatasetWrites(), DatasetReadOnly: w.datasetReadOnly()})
	problems := w.positioned(slices.DeleteFunc(all, func(d diag.Diagnostic) bool { return d.File != f.File || d.Severity != diag.SeverityError }))
	w.mu.RUnlock()
	return problems.Err()
}
