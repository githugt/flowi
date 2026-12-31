// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/internal/sendscope"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/vault"
)

// FlowTarget identifies a flow of a mounted collection.
type FlowTarget struct {
	Collection model.ID
	Flow       model.ID
}

// RunOptions configure Flows.Run.
type RunOptions struct {
	Env           string            // environment name; "" uses defaults.environment
	PreferVersion string            // beats the flow's prefer_version (design §4.4)
	Inputs        map[string]string // values for the flow's declared inputs, as templates
	Seed          uint64            // 0 picks a random seed (reported in the result)
	Grace         time.Duration     // 0 uses the run.grace setting
	Trigger       string            // what started the run, kept in its report ("app", "cli", "trigger")
	// Only runs just these top-level nodes, with Prior as the outputs of
	// the others (see engine.RunInput). nil runs the whole flow.
	Only  []string
	Prior map[string]map[string]any
	// PriorVars are the flow's variables as an earlier run ended (see
	// engine.RunInput.PriorVars).
	PriorVars map[string]any
	// Skip lists node ids that do not run this time (see engine.RunInput.Skip).
	Skip []string
	// Overlay is a flowi overlay (or a stack, "vip+slow") laid over every request step that names none of its
	// own. An unknown name is FLW-OVL-002 and nothing runs.
	Overlay string
	// Purpose says the run is made for something other than running the flow (an engine.Purpose* value): its report
	// is saved, but it is kept out of the flow's trend, "last passed" and run count.
	Purpose string
	// NoReport keeps the run from saving its report: see engine.RunInput.NoReport.
	NoReport bool
	// SkipSchemas stops the run from checking and learning response schemas, so it leaves the stored ones exactly
	// as they are (a drift check compares against them).
	SkipSchemas bool
	// ValidateResponses (off, warn or error) overrides the validate_responses setting for this run: what a response
	// that strays from the OpenAPI description of its request does. "" leaves it to the setting.
	ValidateResponses string
	// Transport, when set, sends every HTTP call instead of the network: a run played back from a recording
	// (see Runs.OpenBundle).
	Transport http.RoundTripper
	// Offline, set for a replay, connects to nothing: calls are answered from Transport, and one with no answer fails
	// (see engine.Deps.Offline).
	Offline bool
	// Before holds the flow's steps for a debugger (see engine.Deps.Before).
	Before func(ctx context.Context, at engine.StepPoint) engine.StepChange
	// Kept are values an earlier run's requests kept, handed to a try of only some of its steps so they can still read
	// them. Only a try takes them: it keeps nothing of its own, where a saved flow's run reads what is kept already.
	Kept map[string]any
	// Secrets gives values for the environment's secrets by name, in place of the vault and of
	// FLOWI_SECRET_* variables. A replay passes the mask for each, so no vault is opened.
	Secrets map[string]string
	// Draft runs this flow in place of the saved one (an editor's unsaved edits): it keeps the saved flow's id and
	// file, so what the run reports belongs to the same flow. nil runs the file as saved.
	Draft *model.Flow
	// Reach lists collections, by id, whose requests and flows a draft may name by collection id although its own collection
	// does not depend on them, in Flows.Try only: the Runner puts requests of several collections in one run. Nothing is
	// declared in any file. A caller sets it only for requests a person chose; the command line never does.
	Reach []model.ID
	// DraftRequests stand in for the saved requests of the same id, in Flows.Try only: requests as the author of the
	// draft is about to write them. Nothing of them is written.
	DraftRequests []model.Request
	// Approve answers an approve step: whether the run goes on. It blocks until a person has answered or ctx is done
	// (the step's timeout ends ctx too). nil: nobody is there to ask, and every approve step fails the run.
	Approve func(ctx context.Context, a engine.Approval) (approved bool, reason string)

	replay *replayStores // set by asReplay: what the replay remembers between sends and runs
	// reportOf is engine.RunInput.ReportOf.
	reportOf *report.Run
}

// Find resolves a flow reference as users type it: an id, or a path
// ("user-creation", optionally with flows/ and .arazzo.yaml). collection
// narrows the search by name or id. Problems are *diag.ListError:
// FLW-FLOW-002 (no match), FLW-FLOW-003 (several collections match),
// FLW-WS-005 (unknown collection).
func (fa Flows) Find(ref, collection string) (FlowTarget, error) {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.findFlow(ref, collection)
}

// findFlow is Flows.Find for callers that hold mu.
func (w *Workspace) findFlow(ref, collection string) (FlowTarget, error) {
	candidates, err := w.collectionsNamed(collection)
	if err != nil {
		return FlowTarget{}, err
	}
	path := strings.TrimSuffix(strings.TrimPrefix(ref, "flows/"), ".arazzo.yaml")
	var found []FlowTarget
	for _, c := range candidates {
		if i := slices.IndexFunc(c.Flows, func(f model.Flow) bool { return string(f.ID) == ref || f.Path == path }); i >= 0 {
			found = append(found, FlowTarget{Collection: c.Manifest.ID, Flow: c.Flows[i].ID})
		}
	}
	switch len(found) {
	case 0:
		return FlowTarget{}, diagErr(diag.CodeFlowNotFound, map[string]string{"ref": ref})
	case 1:
		return found[0], nil
	}
	return FlowTarget{}, diagErr(diag.CodeFlowAmbiguous, map[string]string{"ref": ref, "count": strconv.Itoa(len(found))})
}

// findFlowsTagged lists the flows that carry tag, from every collection or only the one collection names, in
// collection and file order. A tag nothing carries is FLW-FLOW-004, so a misspelt tag in CI fails instead of
// passing with nothing run.
func (w *Workspace) findFlowsTagged(tag, collection string) ([]FlowTarget, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	candidates, err := w.collectionsNamed(collection)
	if err != nil {
		return nil, err
	}
	var found []FlowTarget
	for _, c := range candidates {
		for _, f := range c.FlowsTagged(tag) {
			found = append(found, FlowTarget{Collection: c.Manifest.ID, Flow: f.ID})
		}
	}
	if len(found) == 0 {
		return nil, diagErr(diag.CodeFlowTagEmpty, map[string]string{"tag": tag})
	}
	return found, nil
}

// findAllFlows lists every saved flow, from every collection or only the one collection names, in file order. It
// fails with FLW-FLOW-005 when there is none, so "run everything" never passes by running nothing.
func (w *Workspace) findAllFlows(collection string) ([]FlowTarget, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	candidates, err := w.collectionsNamed(collection)
	if err != nil {
		return nil, err
	}
	var found []FlowTarget
	for _, c := range candidates {
		for _, f := range c.Flows {
			found = append(found, FlowTarget{Collection: c.Manifest.ID, Flow: f.ID})
		}
	}
	if len(found) == 0 {
		return nil, diagErr(diag.CodeFlowNone, nil)
	}
	return found, nil
}

// Run starts running a flow. The flow's collection (and the
// collections it depends on) must validate without errors, the
// environment must exist and the inputs must match the flow's declared
// inputs (FLW-RUN-009, FLW-RUN-010); otherwise a *diag.ListError is
// returned and nothing runs. The run's report is saved in the workspace
// data dir. The run goes on until its Events are drained and Wait returns.
func (fa Flows) Run(ctx context.Context, t FlowTarget, o RunOptions) (*engine.Run, error) {
	w := fa.w

	c, f, err := w.flowFor(t)
	if err != nil {
		return nil, err
	}
	if o.Draft != nil {
		draft := *o.Draft
		draft.ID, draft.File, draft.Path = f.ID, f.File, f.Path
		f = draft
	}
	o = w.asReplay(t.Collection, o)
	o = w.withDocumentEnv(t.Collection, o)
	if _, missing := flowioverlay.Resolve(c.Overlays, o.Overlay, ""); o.Overlay != "" && missing != "" {
		return nil, diagErr(diag.CodeOverlayNotFound, map[string]string{"name": missing})
	}
	if err := w.sendable(c, o.Env, sendscope.OfFlow(w.Collections().List(), f)); err != nil {
		return nil, err
	}
	if err := checkInputs(f, o.Inputs); err != nil {
		return nil, err
	}
	environ := w.runEnviron(c, o)
	if !o.Offline { // a replay reads no vault, so it must not ask for its passphrase
		if err := w.unlockWith(c, o.Env, environ); err != nil {
			return nil, err
		}
	}
	in := engine.RunInput{Collection: c, Flow: f, Env: o.Env, PreferVersion: o.PreferVersion, Inputs: o.Inputs, Seed: o.Seed, Grace: o.Grace, Only: o.Only, Prior: o.Prior, PriorVars: o.PriorVars, Skip: o.Skip, Overlay: o.Overlay, Trigger: o.Trigger, Purpose: o.Purpose, NoReport: o.NoReport}
	deps := w.confine(w.engineDeps(), o, environ)
	if o.SkipSchemas {
		deps.Schemas = nil
	}
	deps.ValidateResponses = o.ValidateResponses
	deps.OnRun = w.onRun(t, f.File)
	deps.Approve = o.Approve
	return engine.StartRun(ctx, deps, in), nil
}

// runEnviron is the process environment a run sees: the workspace's, with a FLOWI_SECRET_* entry for each
// secret the options give.
func (w *Workspace) runEnviron(c model.Collection, o RunOptions) []string {
	environ := slices.Clone(w.opts.Environ)
	env := o.Env
	if env == "" {
		v, _ := w.Settings().Resolved(Scope{Collection: c.Manifest.ID}).Get("defaults.environment")
		env, _ = v.Value.(string)
	}
	for _, name := range slices.Sorted(maps.Keys(o.Secrets)) {
		environ = append(environ, vault.OverrideName(env, name)+"="+o.Secrets[name])
	}
	return environ
}

func (w *Workspace) flowFor(t FlowTarget) (model.Collection, model.Flow, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	c, ok := w.collection(t.Collection)
	if !ok {
		return model.Collection{}, model.Flow{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(t.Collection)})
	}
	i := slices.IndexFunc(c.Flows, func(f model.Flow) bool { return f.ID == t.Flow })
	if i < 0 {
		return model.Collection{}, model.Flow{}, diagErr(diag.CodeFlowNotFound, map[string]string{"ref": string(t.Flow)})
	}
	return c, c.Flows[i], nil
}

// checkInputs applies the engine's input rules before anything runs, so
// a wrong --input is a usage error rather than a failed run.
func checkInputs(f model.Flow, given map[string]string) error {
	var problems diag.List
	for _, name := range slices.Sorted(maps.Keys(given)) {
		if !slices.ContainsFunc(f.Inputs, func(in model.Input) bool { return in.Name == name }) {
			problems = append(problems, diag.New(diag.CodeRunInputUnknown, diag.Location{}, map[string]string{"name": name, "flow": f.Label()}))
		}
	}
	for _, in := range f.Inputs {
		if _, ok := given[in.Name]; !ok && in.Default == "" {
			problems = append(problems, diag.New(diag.CodeRunInputMissing, diag.Location{}, map[string]string{"name": in.Name, "flow": f.Label()}))
		}
	}
	return problems.Err()
}

// CheckSkips says what skipping the steps in skip would break: one
// FLW-RUN-022 for each step that reads something a skipped step would have
// made. It is an error when the read has no default and a warning when it has.
// Holding the skipped steps' last values (RunOptions.Prior with Skip) makes the
// reads work again; this check does not know whether the caller will.
func (fa Flows) CheckSkips(t FlowTarget, skip []string) (diag.List, error) {
	w := fa.w

	_, f, err := w.flowFor(t)
	if err != nil {
		return nil, err
	}
	var out diag.List
	for _, r := range analysis.SkipReaders(f, skip) {
		reader, skipped := r.Named()
		d := diag.New(diag.CodeRunSkipRead, diag.Location{File: f.File}, map[string]string{"reader": reader, "reads": r.Reads, "skipped": skipped})
		if !r.Required {
			d.Severity = diag.SeverityWarning
		}
		out = append(out, d)
	}
	return out, nil
}

// withDocumentEnv gives a run in a collection opened from an Arazzo document that chose no environment the
// document's own, so its flows reach the server the document names.
func (w *Workspace) withDocumentEnv(collection model.ID, o RunOptions) RunOptions {
	w.mu.RLock()
	env := w.documentEnvs[collection]
	w.mu.RUnlock()
	if o.Env == "" && env != "" {
		o.Env = env
	}
	return o
}
