// SPDX-License-Identifier: AGPL-3.0-or-later

// Package vmtest has test doubles for view-model and screen tests.
package vmtest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/announce"
	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/graphqlx"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
	"github.com/githugt/flowi/lib/serve/replay"
	"github.com/githugt/flowi/lib/serve/scheduler"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/vm"
)

// StoredEdit is one StoreEdit call.
type StoredEdit struct {
	Target  flowi.RequestTarget
	Base    string
	Overlay string
	Version model.RequestVersion
}

// Backend is an in-memory vm.Backend. Tests set its fields; Calls are
// recorded in Calls. mu guards every field: the worker Calls it from other
// goroutines.
type Backend struct {
	Mu                sync.Mutex         // guards every field; tests lock it to change state mid-test
	FieldList         []flowi.Completion // what ResponseFields returns
	KeptList          []flowi.KeptName   // what KeptNames returns
	SavedList         []flowi.SavedValue // what SavedValues returns; ForgetSaved and ClearSaved drop from it
	Name              string             // the workspace name; "default-workspace" when empty
	Cols              []model.Collection
	Fresh             map[model.ID]bool // requests the real backend would call fresh (never touched): a delete removes them with no trash item
	MissingIDs        []model.ID
	Paths             map[model.ID]string
	Diags             diag.List
	Ignored           []flowi.IgnoreRule   // what IgnoreProblem was told; Validate leaves those problems out
	Links             []flowi.LinkDecision // what DecideLink was told
	Records           []engine.Record      // what StoredRecords returns
	Values            map[string]any       // user settings layer
	ResetErr          error                // ResetUserSetting fails with it
	SetErr            error                // SetUserSetting fails with it
	Session           string               // SessionDir
	SecretList        []flowi.SecretInfo
	Vault             flowi.VaultState // what VaultState answers
	VaultIdledOut     bool             // AutoLockVault locks an unlocked vault
	SecretsReads      int              // how often Secrets was called
	SaveErr           error
	SaveFlowErr       error // fails SaveFlow alone, so the requests saved before it are saved
	ForwardTargetList []flowi.ForwardTarget
	ActivityResult    flowi.Activity // what RequestActivity and FlowActivity return
	NextSend          *Sending
	TakenExamples     map[string]bool   // example names ExampleTaken says are taken
	SharedEnvs        map[model.ID]bool // collections whose environments folder already holds the shared environment
	ShareNotes        []string          // what ShareEnvironment says to tell the person
	EnvGroups         []string          // the groups made on their own, as workspace.yaml lists them; the environments' own come on top
	// SendFor, when set, answers each Send from its options (a request matrix needs a different outcome per cell).
	SendFor      func(flowi.SendOptions) (*Sending, error)
	SendErr      error
	Changes      chan flowi.Change
	WatchErr     error // Watch fails with it
	Calls        []string
	Saved        []model.Request
	SavedRecord  *engine.Record             // what LastResponse and StoredRecord return
	Stored       []flowi.StoredResponse     // what StoredResponses returns
	Trash        []flowi.TrashedItem        // what ListTrash returns
	StaleDrafts  []flowi.TrashedItem        // what the next TrashStaleDrafts moves (an item's Name is the id open is asked about)
	trashedReqs  map[string]model.Request   // requests deleted into Trash, by item id, for RestoreFromTrash
	trashedFlows map[string]model.Flow      // flows deleted into Trash, by item id
	RunList      []flowi.RunSummary         // what FlowRuns returns
	RunDetails   map[string]flowi.RunDetail // what FlowRunDetail returns, by run id
	RunStepList  map[string]flowi.RunSteps  // what FlowRunSteps returns, by run id
	Compat       diag.List                  // what FlowCompatibility returns
	SchemaStore  Schemas                    // what the schema calls work on
	Examples     ExampleFake                // what the Examples tab's calls work on
	SavedEnvs    []model.Environment
	CollEnvs     map[model.ID][]model.Environment // what CollectionEnvironments returns, by collection
	SendOpts     []flowi.SendOptions
	// Flowi overlays: OverlayList is what Overlays returns, SavedOverlays what SaveAsOverlay was
	// given, OverlayFiles the text OverlayText returns and WriteOverlayText keeps, and OverlayErr
	// makes the writes fail.
	OverlayList    []model.Overlay
	SavedOverlays  []flowi.SaveOverlayInput
	OverlayFiles   map[string]string
	OverlayErr     error
	OverlayExports map[string]flowi.OverlayExport // what ExportOverlayAsSpec returns, by overlay name
	// SecretsGate, when set, makes Secrets wait for a receive: tests use it
	// to change state while a call is in flight.
	SecretsGate    chan struct{}
	SavedFlows     []model.Flow
	Layout         model.Layout
	CompletionList []flowi.Completion
	NextRun        *Running
	Check          Checks // canned answers for coverage, spec impact, access and drift
	// RunFor, when set, answers each RunFlow from its options (a matrix needs a different outcome per cell).
	RunFor         func(flowi.RunOptions) (*Running, error)
	LastRunOptions flowi.RunOptions   // the options of the latest RunFlow
	LastRunContext context.Context    // the context of the latest RunFlow: a test can see whether the run was cancelled
	RunOptionsLog  []flowi.RunOptions // the options of every RunFlow, in order
	ImpactReport   analysis.Report
	// SaveGate, when set, makes SaveFlow wait for it to close.
	SaveGate chan struct{}
	// DiskSum is what FlowSum reports; SaveFlow refuses a save whose expected sum differs from it (when both are set).
	DiskSum string
	// MountErr is what Mount fails with.
	MountErr error
	// Tokens is what AuthTokens lists; ForgottenTokens collects the ids ForgetAuthToken was given, and ForgetTokenErr is
	// what it fails with.
	Tokens          []flowi.AuthToken
	ForgottenTokens []string
	ForgetTokenErr  error
	// FlowWritesOf is what FlowWrites reports.
	FlowWritesOf []flowi.FlowWrite
	// LastTryDraft, LastTryOptions and LastTryContext are what the latest TryFlow (or DraftFlowWrites, for the draft) was
	// given; TryErr is what TryFlow fails with.
	LastTryDraft   model.Flow
	LastTryOptions flowi.RunOptions
	LastTryContext context.Context
	TryErr         error
	// Needs is what PreflightFlow reports the environment lacks.
	Needs []flowi.Need
	// Tables and TablesErr are what DataFileTables answers.
	// Uses is what SecretUses answers.
	Uses      map[string][]flowi.SecretUse
	Tables    []dataset.TableInfo
	TablesErr error
	// Plan is what PreviewImport returns (with PreviewErr); ApplyErr is
	// ApplyImport's result and ApplyOpts records its options.
	Plan       flowi.ImportPlan
	PreviewErr error
	ApplyErr   error
	ApplyOpts  []flowi.ApplyOptions
	Previewed  [][]byte
	// PreviewedSources records every source PreviewImportSource saw.
	PreviewedSources []flowi.ImportSource

	ServeLog   *replay.Log // the fake server's traffic; a new log when nil
	ServeErr   error
	News       announce.Result // what Announcements returns
	NewsErr    error
	ServedWith []flowi.ServeOptions
	ServeWait  error // what the fake server's Wait returns after its context ends

	// StoreEdit and PreviewRequest: Edits records the slot writes, EditErr
	// fails them; PreviewResult is what previews return.
	Edits           []StoredEdit
	Moves           [][2]string // MoveRequest calls: \"collection/request\" to \"collection/path\"
	EditErr         error
	PreviewResult   engine.Preview
	PreviewOpts     []flowi.SendOptions
	PreviewVersions []model.RequestVersion
	// PreviewRequestErr fails PreviewRequest.
	PreviewRequestErr error
	// PreviewRealErr fails only the previews that ask for real secret values.
	PreviewRealErr error

	DraftIDs map[model.ID]bool
	NewErr   error // NewRequest, NewFlow and NewScratchRequest fail with it
	// BlueprintText is the text of the blueprint being edited; BlueprintDiags are the problems a save reports.
	BlueprintText  string
	BlueprintDiags diag.List
	SeedErr        error // SeedRequestHooks fails with it

	GRPCMethodList  []grpcx.Method       // what GRPCMethods returns
	GRPCMethodsErr  error                // GRPCMethods fails with it
	SchemaOf        graphqlx.Schema      // what GraphQLSchema returns
	SchemaErr       error                // GraphQLSchema fails with it
	KeptConn        *engine.Kept         // what OpenConnection returns
	KeptErr         error                // OpenConnection fails with it
	GeneratedGRPC   flowi.GeneratedGRPC  // what GenerateGRPCRequests returns
	FlowTrial       engine.FlowAuthTrial // what TryFlowAuth returns
	ConnectionProbe engine.Probe         // what TestConnection returns
	ConnectionErr   error                // TestConnection fails with it

	ScheduleList []model.Schedule        // Schedules lists these; the schedule calls change them
	ScheduleErr  error                   // AddSchedule, SaveSchedule and RemoveSchedule fail with it
	TriggerSet   bool                    // a trigger token exists
	TokenErr     error                   // NewTriggerToken fails with it
	ArazzoNotes  diag.List               // ExportArazzo lists these as what had no Arazzo equivalent
	ArazzoErr    error                   // ExportArazzo fails with it
	Kept         map[model.ID]model.Flow // KeepFlowEdits stores here, by flow
	ParsedFlow   *model.Flow             // ParseFlowSource returns this flow (else the stored flow, unchanged)
	// SourcedFlow is the flow FlowSource was last asked to write: what a copy put on the clipboard.
	SourcedFlow   model.Flow
	SourceDiags   diag.List                                 // ParseFlowSource reports these
	EnvImpacts    map[string]flowi.EnvImpact                // EnvironmentImpact answers with this, by environment file
	SpecFindings  diag.List                                 // LintSpecs answers with this
	CallersOf     map[flowi.RequestTarget][]analysis.Caller // Callers answers with this, by request
	FlowCallersOf map[flowi.FlowTarget][]analysis.Caller    // FlowCallers answers with this, by flow
	DraftDiags    diag.List                                 // CheckFlowDraft reports these
	SecretErr     error                                     // SetSecret and UnsetSecret fail with it
	SecretValues  map[string]string                         // RevealSecret answers from these, by "env/name"; others are FLW-SEC-001
	Reads         []flowi.VariableRead                      // VariableReads lists these
	CookieJar     []flowi.CookieInfo                        // Cookies lists these; DeleteCookie removes from them
	CookiesErr    error                                     // Cookies fails with it
	// PreviewDiags are the problems PreviewNewFlow reports for the draft, PreviewFailure what it fails with (a name that is
	// taken, say) and PreviewedFlow the flow it was last asked to show.
	PreviewDiags   diag.List
	PreviewFailure error
	PreviewedFlow  model.Flow
	// FailDeleteAt makes the nth (1-based) Delete* call fail with it, the others succeed.
	FailDeleteAt int
	// OnDelete, when set, runs inside every Delete* call (before it changes anything).
	OnDelete func()
	deletes  int
}

func (f *Backend) record(call string) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Calls = append(f.Calls, call)
}

// CallLog is a copy of the calls made so far. Tests read the calls through it: the workspace's watch goroutine records
// its own call while a test reads, so reading Calls unlocked is a data race (seen on the Windows runner under -race).
func (f *Backend) CallLog() []string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Calls)
}

// Called reports whether call was made.
func (f *Backend) Called(call string) bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Contains(f.Calls, call)
}

// SessionDir is empty unless a test sets Session.
func (f *Backend) SessionDir() string { return f.Session }

// WorkspaceName is "default-workspace" unless the test sets Name.
func (f *Backend) WorkspaceName() string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Name == "" {
		return "default-workspace"
	}
	return f.Name
}

func (f *Backend) Collections() []model.Collection {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Cols)
}

func (f *Backend) Missing() []model.ID {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.MissingIDs
}

func (f *Backend) MountedPaths() map[model.ID]string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Paths
}

func (f *Backend) Validate() diag.List {
	f.record("Validate")
	f.Mu.Lock()
	diags := f.Diags
	f.Mu.Unlock()
	return f.WithoutIgnored(diags)
}

// WithoutIgnored is l without the problems IgnoreProblem was told to leave out, as the real workspace does.
func (f *Backend) WithoutIgnored(l diag.List) diag.List {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if len(f.Ignored) == 0 {
		return l
	}
	return slices.DeleteFunc(slices.Clone(l), func(d diag.Diagnostic) bool {
		for _, c := range f.Cols {
			for _, r := range f.Ignored {
				if c.Root != "" && strings.HasPrefix(d.File, c.Root) && r.Matches(c.Root, d) {
					return true
				}
			}
		}
		return false
	})
}

func (f *Backend) Settings(model.ID) settings.Resolved {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return settings.Resolve(settings.Schema(), settings.LayerValues{Layer: settings.LayerUser, Source: "settings.yaml", Values: f.Values})
}

func (f *Backend) SetUserSetting(key, raw string) error {
	f.record("SetUserSetting " + key + "=" + raw)
	if f.SetErr != nil {
		return f.SetErr
	}
	k, _ := settings.Lookup(settings.Schema(), key)
	v, err := settings.ParseValue(k, raw)
	if err != nil {
		return err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Values == nil {
		f.Values = map[string]any{}
	}
	f.Values[key] = v
	return nil
}

func (f *Backend) ResetUserSetting(key string) error {
	f.record("ResetUserSetting " + key)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ResetErr != nil {
		return f.ResetErr
	}
	delete(f.Values, key)
	return nil
}

func (f *Backend) SaveRequest(t flowi.RequestTarget, r model.Request, drop bool) error {
	f.record("SaveRequest")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SaveErr != nil && !drop {
		return f.SaveErr
	}
	f.Saved = append(f.Saved, r)
	for ci := range f.Cols {
		for ri := range f.Cols[ci].Requests {
			if f.Cols[ci].Requests[ri].ID == t.Request {
				f.Cols[ci].Requests[ri] = r
			}
		}
	}
	return nil
}

func (f *Backend) StoreEdit(t flowi.RequestTarget, base, overlay string, v model.RequestVersion) error {
	f.record("StoreEdit")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.EditErr != nil {
		return f.EditErr
	}
	f.Edits = append(f.Edits, StoredEdit{Target: t, Base: base, Overlay: overlay, Version: v})
	f.setEdit(t, &v, base)
	f.setEditOverlay(t, overlay)
	return nil
}

func (f *Backend) DiscardEdit(t flowi.RequestTarget) error {
	f.record("DiscardEdit")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.setEdit(t, nil, "")
	f.setEditOverlay(t, "")
	return nil
}

// setEditOverlay sets the overlay name of the edit slot of the request t; callers hold Mu.
func (f *Backend) setEditOverlay(t flowi.RequestTarget, overlay string) {
	for ci := range f.Cols {
		for ri := range f.Cols[ci].Requests {
			if f.Cols[ci].Requests[ri].ID == t.Request {
				f.Cols[ci].Requests[ri].EditOverlay = overlay
			}
		}
	}
}

// setEdit sets the edit slot of the request t; callers hold Mu.
func (f *Backend) setEdit(t flowi.RequestTarget, v *model.RequestVersion, base string) {
	for ci := range f.Cols {
		for ri := range f.Cols[ci].Requests {
			if f.Cols[ci].Requests[ri].ID == t.Request {
				f.Cols[ci].Requests[ri].Edit, f.Cols[ci].Requests[ri].EditBase = v, base
			}
		}
	}
}

func (f *Backend) PreviewRequest(_ flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, include bool) (engine.Preview, error) {
	f.record("PreviewRequest")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.PreviewOpts = append(f.PreviewOpts, o)
	f.PreviewVersions = append(f.PreviewVersions, v)
	if f.PreviewRequestErr != nil {
		return engine.Preview{}, f.PreviewRequestErr
	}
	if include && f.PreviewRealErr != nil {
		return engine.Preview{}, f.PreviewRealErr
	}
	out := f.PreviewResult
	if !include {
		out.Real = nil
	}
	return out, nil
}

// MoveRequest moves the request between the fake's collections.
func (f *Backend) MoveRequest(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	f.record("MoveRequest")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	f.Moves = append(f.Moves, [2]string{string(t.Collection) + "/" + string(t.Request), string(to) + "/" + path})
	var moved model.Request
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for ri, r := range f.Cols[ci].Requests {
			if r.ID == t.Request {
				moved = r
				f.Cols[ci].Requests = slices.Delete(slices.Clone(f.Cols[ci].Requests), ri, ri+1)
				break
			}
		}
	}
	moved.Path = path
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == to {
			f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), moved)
		}
	}
	return flowi.RequestTarget{Collection: to, Request: t.Request}, nil
}

// DuplicateRequest adds a copy of the request to the fake's collection.
func (f *Backend) DuplicateRequest(t flowi.RequestTarget, path string) (flowi.RequestTarget, error) {
	f.record("DuplicateRequest " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	copyID := t.Request + "-copy"
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, r := range f.Cols[ci].Requests {
			if r.ID == t.Request {
				r.ID, r.Path, r.Name = copyID, path, path
				f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), r)
				break
			}
		}
	}
	return flowi.RequestTarget{Collection: t.Collection, Request: copyID}, nil
}

// DuplicateRequestTo records the call and adds the copy to the destination collection.
func (f *Backend) DuplicateRequestTo(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	f.record("DuplicateRequestTo " + string(to) + " " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	copyID := t.Request + "-copy"
	var source model.Request
	for _, c := range f.Cols {
		if c.Manifest.ID != t.Collection {
			continue
		}
		for _, r := range c.Requests {
			if r.ID == t.Request {
				source = r
			}
		}
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == to {
			source.ID, source.Path, source.Name = copyID, path, path
			f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), source)
		}
	}
	return flowi.RequestTarget{Collection: to, Request: copyID}, nil
}

// deleteFailure counts a Delete* call and fails it when NewErr is set or it is
// the FailDeleteAt-th. Callers hold Mu.
func (f *Backend) deleteFailure() error {
	f.deletes++
	if f.OnDelete != nil {
		f.OnDelete()
	}
	if f.NewErr != nil || (f.FailDeleteAt > 0 && f.deletes == f.FailDeleteAt) {
		return errors.New("delete failed")
	}
	return nil
}

// DeleteRequest removes the request from the fake's collection.
func (f *Backend) DeleteRequest(t flowi.RequestTarget) error {
	f.record("DeleteRequest " + string(t.Request))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return err
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == t.Collection {
			f.Cols[ci].Requests = slices.DeleteFunc(slices.Clone(f.Cols[ci].Requests), func(r model.Request) bool { return r.ID == t.Request })
		}
	}
	return nil
}

// DeleteRequestToTrash removes the request and keeps it in Trash, as the real backend does.
func (f *Backend) DeleteRequestToTrash(t flowi.RequestTarget) (flowi.TrashedItem, error) {
	f.record("DeleteRequestToTrash " + string(t.Request))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return flowi.TrashedItem{}, err
	}
	var item flowi.TrashedItem
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, r := range f.Cols[ci].Requests {
			if r.ID == t.Request && !f.Fresh[r.ID] {
				item = flowi.TrashedItem{ID: "trash-" + string(r.ID), Kind: flowi.TrashRequest, Name: r.Name, Path: r.Path, Collection: t.Collection}
				f.Trash = append(f.Trash, item)
				if f.trashedReqs == nil {
					f.trashedReqs = map[string]model.Request{}
				}
				f.trashedReqs[item.ID] = r
			}
		}
		f.Cols[ci].Requests = slices.DeleteFunc(slices.Clone(f.Cols[ci].Requests), func(r model.Request) bool { return r.ID == t.Request })
	}
	return item, nil
}

// DeleteFlowToTrash removes the flow and keeps it in Trash, as the real backend does.
func (f *Backend) DeleteFlowToTrash(t flowi.FlowTarget) (flowi.TrashedItem, error) {
	f.record("DeleteFlowToTrash " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return flowi.TrashedItem{}, err
	}
	var item flowi.TrashedItem
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, fl := range f.Cols[ci].Flows {
			if fl.ID == t.Flow {
				item = flowi.TrashedItem{ID: "trash-" + string(fl.ID), Kind: flowi.TrashFlow, Name: fl.Name, Path: fl.Path, Collection: t.Collection}
				f.Trash = append(f.Trash, item)
				if f.trashedFlows == nil {
					f.trashedFlows = map[string]model.Flow{}
				}
				f.trashedFlows[item.ID] = fl
			}
		}
		f.Cols[ci].Flows = slices.DeleteFunc(slices.Clone(f.Cols[ci].Flows), func(fl model.Flow) bool { return fl.ID == t.Flow })
	}
	return item, nil
}

// DuplicateFlow adds a copy of the flow to the fake's collection.
func (f *Backend) DuplicateFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	f.record("DuplicateFlow " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	copyID := t.Flow + "-copy"
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, fl := range f.Cols[ci].Flows {
			if fl.ID == t.Flow {
				fl.ID, fl.Path = copyID, path
				f.Cols[ci].Flows = append(slices.Clone(f.Cols[ci].Flows), fl)
				break
			}
		}
	}
	return flowi.FlowTarget{Collection: t.Collection, Flow: copyID}, nil
}

// MoveFlow gives the flow its new path in the fake's collection; it keeps its id.
func (f *Backend) MoveFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	f.record("MoveFlow " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		flows := slices.Clone(f.Cols[ci].Flows)
		for i := range flows {
			if flows[i].ID == t.Flow {
				flows[i].Path = path
			}
		}
		f.Cols[ci].Flows = flows
	}
	return t, nil
}

// SetCollectionDetails sets the name and description of the fake's collection.
func (f *Backend) SetCollectionDetails(collection model.ID, name, description string, _ flowi.SaveOptions) error {
	f.record("SetCollectionDetails " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == collection {
			f.Cols[ci].Manifest.Name, f.Cols[ci].Manifest.Description = name, description
		}
	}
	return nil
}

// DeleteFlow removes the flow from the fake's collection.
func (f *Backend) DeleteFlow(t flowi.FlowTarget) error {
	f.record("DeleteFlow " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return err
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == t.Collection {
			f.Cols[ci].Flows = slices.DeleteFunc(slices.Clone(f.Cols[ci].Flows), func(fl model.Flow) bool { return fl.ID == t.Flow })
		}
	}
	return nil
}

// NewFolder records the call and adds the folder to the fake's collection.
func (f *Backend) NewFolder(collection model.ID, tree, path string) error {
	f.record("NewFolder " + tree + "/" + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return f.NewErr
	}
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == collection {
			f.Cols[i].Folders = append(f.Cols[i].Folders, model.Folder{Dir: tree + "/" + path})
		}
	}
	return nil
}

// SetFolderOrder records the call and keeps the order in the fake's folder.
func (f *Backend) SetFolderOrder(collection model.ID, tree, dir string, order []string, _ bool) error {
	f.record("SetFolderOrder " + strings.Trim(tree+"/"+dir, "/") + " " + strings.Join(order, ","))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	rel := strings.Trim(tree+"/"+dir, "/")
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID != collection {
			continue
		}
		at := slices.IndexFunc(f.Cols[i].Folders, func(fo model.Folder) bool { return fo.Dir == rel })
		if at < 0 {
			f.Cols[i].Folders = append(f.Cols[i].Folders, model.Folder{Dir: rel})
			at = len(f.Cols[i].Folders) - 1
		}
		f.Cols[i].Folders[at].Order = slices.Clone(order)
	}
	return nil
}

// labelError is the error a status the fake's collection does not have gets, as the library gives it.
func labelError(c model.Collection, status string) error {
	if status == "" {
		return nil
	}
	if _, ok := c.StatusNamed(status); ok {
		return nil
	}
	return diag.List{diag.New(diag.CodeStatusUnknown, diag.Location{}, map[string]string{"status": status, "where": "an item", "known": "planning, in-development, review, testing, production"})}.Err()
}

// SetRequestLabels records the call and keeps the tags and status in the fake's request.
func (f *Backend) SetRequestLabels(t flowi.RequestTarget, tags []string, status string, _ bool) error {
	f.record("SetRequestLabels " + string(t.Request) + " " + strings.Join(tags, ",") + " " + status)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		if err := labelError(f.Cols[ci], status); err != nil {
			return err
		}
		for ri := range f.Cols[ci].Requests {
			if f.Cols[ci].Requests[ri].ID == t.Request {
				f.Cols[ci].Requests[ri].Tags, f.Cols[ci].Requests[ri].Status = model.CleanTags(tags), status
			}
		}
	}
	return nil
}

// SetFlowLabels records the call and keeps the tags and status in the fake's flow.
func (f *Backend) SetFlowLabels(t flowi.FlowTarget, tags []string, status string, _ bool) error {
	f.record("SetFlowLabels " + string(t.Flow) + " " + strings.Join(tags, ",") + " " + status)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		if err := labelError(f.Cols[ci], status); err != nil {
			return err
		}
		for fi := range f.Cols[ci].Flows {
			if f.Cols[ci].Flows[fi].ID == t.Flow {
				f.Cols[ci].Flows[fi].Tags, f.Cols[ci].Flows[fi].Status = model.CleanTags(tags), status
			}
		}
	}
	return nil
}

// SetFolderLabels records the call and keeps the tags and status in the fake's folder, adding it when it is not there.
func (f *Backend) SetFolderLabels(collection model.ID, tree, dir string, tags []string, status string, _ bool) error {
	f.record("SetFolderLabels " + tree + "/" + dir + " " + strings.Join(tags, ",") + " " + status)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	rel := tree + "/" + dir
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID != collection {
			continue
		}
		if err := labelError(f.Cols[i], status); err != nil {
			return err
		}
		at := slices.IndexFunc(f.Cols[i].Folders, func(fo model.Folder) bool { return fo.Dir == rel })
		if at < 0 {
			f.Cols[i].Folders = append(f.Cols[i].Folders, model.Folder{Dir: rel})
			at = len(f.Cols[i].Folders) - 1
		}
		f.Cols[i].Folders[at].Tags, f.Cols[i].Folders[at].Status = model.CleanTags(tags), status
	}
	return nil
}

// SaveStatuses records the call and keeps the statuses in the fake's manifest, refusing what the library refuses.
func (f *Backend) SaveStatuses(collection model.ID, statuses []model.Status, _ bool) error {
	f.record("SaveStatuses " + strconv.Itoa(len(statuses)))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	seen := map[string]bool{}
	for _, s := range statuses {
		err := model.CheckStatus(s)
		if err == nil && seen[s.Name] {
			err = fmt.Errorf("it is defined twice")
		}
		if err != nil {
			return diag.List{diag.New(diag.CodeStatusInvalid, diag.Location{}, map[string]string{"name": s.Name, "detail": err.Error()})}.Err()
		}
		seen[s.Name] = true
	}
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == collection {
			f.Cols[i].Manifest.Statuses = slices.Clone(statuses)
		}
	}
	return nil
}

// MoveFolder records the call.
func (f *Backend) MoveFolder(_ model.ID, tree, from, to string) error {
	f.record("MoveFolder " + tree + "/" + from + " -> " + to)
	return f.NewErr
}

// DeleteFolderToTrash records the call and keeps a trash item for the folder, as the real backend does.
func (f *Backend) DeleteFolderToTrash(c model.ID, tree, path string) (flowi.TrashedItem, error) {
	f.record("DeleteFolderToTrash " + tree + "/" + path)
	if f.NewErr != nil {
		return flowi.TrashedItem{}, f.NewErr
	}
	item := flowi.TrashedItem{ID: "trash-folder-" + tree + "-" + path, Kind: flowi.TrashFolder, Name: path, Path: path, Tree: tree, Collection: c}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = append(f.Trash, item)
	return item, nil
}

// Schemas is what ListSchemas, SchemaFor and DeleteSchema work on, by part.
type Schemas = map[flowi.SchemaPart]schemainfer.Schema

// ListSchemas lists the parts of SchemaStore in a fixed order (request first).
func (f *Backend) ListSchemas(flowi.RequestTarget, string) []flowi.SchemaPart {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var parts []flowi.SchemaPart
	for p := range f.SchemaStore {
		parts = append(parts, p)
	}
	slices.SortFunc(parts, func(a, b flowi.SchemaPart) int {
		if (a.Kind == "request") != (b.Kind == "request") {
			if a.Kind == "request" {
				return -1
			}
			return 1
		}
		return a.Status - b.Status
	})
	return parts
}

// SchemaFor returns a part of SchemaStore as an inferred schema.
func (f *Backend) SchemaFor(_ flowi.RequestTarget, _ string, part flowi.SchemaPart) (schemainfer.Schema, flowi.SchemaSource, bool) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	s, ok := f.SchemaStore[part]
	if f.Examples.User[part] {
		return s, flowi.SchemaUser, ok
	}
	return s, flowi.SchemaInferred, ok
}

// DeleteSchema records the call and removes the part.
func (f *Backend) DeleteSchema(_ flowi.RequestTarget, _ string, part flowi.SchemaPart) error {
	f.record("DeleteSchema " + part.Kind + " " + strconv.Itoa(part.Status))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	delete(f.SchemaStore, part)
	return f.NewErr
}

// FlowCompatibility returns Compat.
func (f *Backend) FlowCompatibility(flowi.FlowTarget) diag.List {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Compat
}

// FlowRunDetail returns the entry of RunDetails for the run id.
func (f *Backend) FlowRunDetail(_ flowi.FlowTarget, id string) (flowi.RunDetail, error) {
	f.record("FlowRunDetail " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	d, ok := f.RunDetails[id]
	if !ok {
		return flowi.RunDetail{}, errors.New("no run " + id)
	}
	return d, nil
}

// FlowRunSteps returns the entry of RunStepList for the run id.
func (f *Backend) FlowRunSteps(_ flowi.FlowTarget, id string) (flowi.RunSteps, error) {
	f.record("FlowRunSteps " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	s, ok := f.RunStepList[id]
	if !ok {
		return flowi.RunSteps{}, errors.New("no run " + id)
	}
	return s, nil
}

// DeleteFlowRun takes the run id out of RunList.
func (f *Backend) DeleteFlowRun(_ flowi.FlowTarget, id string) error {
	f.record("DeleteFlowRun " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.RunList = slices.DeleteFunc(f.RunList, func(r flowi.RunSummary) bool { return r.ID == id })
	return f.NewErr
}

// ClearFlowRuns empties RunList and says how many it held.
func (f *Backend) ClearFlowRuns(flowi.FlowTarget) (int, error) {
	f.record("ClearFlowRuns")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := len(f.RunList)
	f.RunList = nil
	return n, f.NewErr
}

// FlowRuns returns RunList.
func (f *Backend) FlowRuns(flowi.FlowTarget, int) []flowi.RunSummary {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.RunList)
}

// TrashStaleDrafts records the call and moves Trash-able drafts: those of the fake's Stale list.
func (f *Backend) TrashStaleDrafts(olderThan time.Duration, open func(string, model.ID) bool) ([]flowi.TrashedItem, error) {
	f.record("TrashStaleDrafts " + olderThan.String())
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var moved []flowi.TrashedItem
	for _, item := range f.StaleDrafts {
		if open != nil && open(item.Kind, model.ID(item.Name)) {
			continue
		}
		moved = append(moved, item)
		f.Trash = append(f.Trash, item)
	}
	f.StaleDrafts = nil
	return moved, nil
}

// ListTrash returns Trash.
func (f *Backend) ListTrash() ([]flowi.TrashedItem, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return append([]flowi.TrashedItem(nil), f.Trash...), nil
}

// RestoreFromTrash removes the item from Trash and returns its path.
func (f *Backend) RestoreFromTrash(id string) (string, error) {
	f.record("RestoreFromTrash " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i, item := range f.Trash {
		if item.ID == id {
			f.Trash = slices.Delete(f.Trash, i, i+1)
			for ci := range f.Cols {
				if f.Cols[ci].Manifest.ID != item.Collection {
					continue
				}
				if r, ok := f.trashedReqs[id]; ok {
					f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), r)
				}
				if fl, ok := f.trashedFlows[id]; ok {
					f.Cols[ci].Flows = append(slices.Clone(f.Cols[ci].Flows), fl)
				}
			}
			return item.Path, nil
		}
	}
	return "", errors.New("not in the trash")
}

// DeleteFromTrash removes the item from Trash.
func (f *Backend) DeleteFromTrash(id string) error {
	f.record("DeleteFromTrash " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = slices.DeleteFunc(f.Trash, func(i flowi.TrashedItem) bool { return i.ID == id })
	return nil
}

// TrashExcessDrafts records the call and moves the first StaleDrafts items beyond limit, as the real backend does for
// the oldest drafts: the fake's Stale list holds the drafts in Scratch, oldest first.
func (f *Backend) TrashExcessDrafts(limit int, open func(string, model.ID) bool) ([]flowi.TrashedItem, error) {
	f.record("TrashExcessDrafts " + strconv.Itoa(limit))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	excess := len(f.StaleDrafts) - limit
	var moved []flowi.TrashedItem
	for _, item := range f.StaleDrafts {
		if len(moved) >= excess {
			break
		}
		if open != nil && open(item.Kind, model.ID(item.Name)) {
			continue
		}
		moved = append(moved, item)
		f.Trash = append(f.Trash, item)
	}
	f.StaleDrafts = slices.DeleteFunc(f.StaleDrafts, func(i flowi.TrashedItem) bool {
		return slices.ContainsFunc(moved, func(m flowi.TrashedItem) bool { return m.ID == i.ID })
	})
	return moved, nil
}

// PurgeTrashOlderThan records the call and removes the items of Trash moved before now minus age.
func (f *Backend) PurgeTrashOlderThan(age time.Duration) (int, error) {
	f.record("PurgeTrashOlderThan " + age.String())
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if age <= 0 {
		return 0, nil
	}
	before := len(f.Trash)
	cutoff := time.Now().Add(-age)
	f.Trash = slices.DeleteFunc(f.Trash, func(i flowi.TrashedItem) bool { return !i.TrashedAt.IsZero() && i.TrashedAt.Before(cutoff) })
	return before - len(f.Trash), nil
}

// EmptyTrash empties Trash.
func (f *Backend) EmptyTrash() error {
	f.record("EmptyTrash")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = nil
	return nil
}

// StoredResponses returns Stored.
func (f *Backend) StoredResponses(flowi.RequestTarget) ([]flowi.StoredResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return append([]flowi.StoredResponse(nil), f.Stored...), nil
}

// DeleteStoredResponse removes the response from Stored and remembers the call.
func (f *Backend) DeleteStoredResponse(_ flowi.RequestTarget, kind, version, name string) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Calls = append(f.Calls, "DeleteStoredResponse "+kind+" "+version+" "+name)
	f.Stored = slices.DeleteFunc(f.Stored, func(s flowi.StoredResponse) bool { return s.Kind == kind && s.Version == version && s.Name == name })
	if kind == flowi.StoredExample {
		delete(f.Examples.Files, name)
		f.Examples.Order = slices.DeleteFunc(f.Examples.Order, func(n string) bool { return n == name })
	}
	return nil
}

// StoredRecord returns SavedRecord, when set.
func (f *Backend) StoredRecord(flowi.RequestTarget, string, string) (engine.Record, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SavedRecord == nil {
		return engine.Record{}, errors.New("no such saved response")
	}
	return *f.SavedRecord, nil
}

// LastResponse returns SavedRecord, when set.
func (f *Backend) LastResponse(flowi.RequestTarget, string) (engine.Record, bool) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SavedRecord == nil {
		return engine.Record{}, false
	}
	return *f.SavedRecord, true
}

// DeleteEnvironment removes the environment file from the fake's workspace.
func (f *Backend) DeleteEnvironment(file string) error {
	f.record("DeleteEnvironment " + file)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return err
	}
	for ci := range f.Cols {
		f.Cols[ci].Environments = slices.DeleteFunc(slices.Clone(f.Cols[ci].Environments), func(e model.Environment) bool { return e.File == file })
	}
	return nil
}

// EnvironmentImpact returns what EnvImpacts holds for the file: nothing named when it holds nothing.
func (f *Backend) EnvironmentImpact(file string) (flowi.EnvImpact, error) {
	f.record("EnvironmentImpact " + file)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.EnvImpacts[file], nil
}

// Environments are the environments of the fake's collections, each file
// once (the real workspace shares one set between all collections).
func (f *Backend) Environments() []model.Environment {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var out []model.Environment
	for _, c := range f.Cols {
		for _, e := range c.Environments {
			if !slices.ContainsFunc(out, func(x model.Environment) bool { return x.File == e.File }) {
				out = append(out, e)
			}
		}
	}
	return out
}

// ExportMermaid returns a fixed chart for any flow.
func (f *Backend) ExportMermaid(t flowi.FlowTarget) (string, error) {
	f.record("ExportMermaid " + string(t.Flow))
	return "flowchart TD\n", nil
}

// ExportArazzo returns a fixed document, with ArazzoNotes as what had no equivalent.
func (f *Backend) ExportArazzo(t flowi.FlowTarget) ([]byte, diag.List, error) {
	f.record("ExportArazzo " + string(t.Flow))
	return []byte("arazzo: 1.0.1\n"), f.ArazzoNotes, f.ArazzoErr
}

// FlowSource shows a flow as "nodes: <count>"; its Arazzo file is a fixed document.
func (f *Backend) FlowSource(t flowi.FlowTarget, fl model.Flow) (flowi.FlowText, error) {
	f.record("FlowSource " + string(t.Flow))
	f.SourcedFlow = fl
	return flowi.FlowText{Flow: fmt.Sprintf("nodes: %d\n", len(fl.Nodes)), File: "arazzo: 1.1.0\n"}, nil
}

// CheckFlowDraft reports DraftDiags.
func (f *Backend) CheckFlowDraft(t flowi.FlowTarget, _ model.Flow) diag.List {
	f.record("CheckFlowDraft " + string(t.Flow))
	return f.DraftDiags
}

// ParseFlowSource returns ParsedFlow, with SourceDiags as what is wrong with the text.
func (f *Backend) ParseFlowSource(t flowi.FlowTarget, _ string) (model.Flow, diag.List, error) {
	f.record("ParseFlowSource " + string(t.Flow))
	if f.ParsedFlow != nil {
		return *f.ParsedFlow, f.SourceDiags, nil
	}
	return model.Flow{}, f.SourceDiags, nil
}

// ParseFlowSnippet answers as ParseFlowSource does.
func (f *Backend) ParseFlowSnippet(t flowi.FlowTarget, _ string) (model.Flow, diag.List, error) {
	f.record("ParseFlowSnippet " + string(t.Flow))
	if f.ParsedFlow != nil {
		return *f.ParsedFlow, f.SourceDiags, nil
	}
	return model.Flow{}, f.SourceDiags, nil
}

func (f *Backend) NewRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	f.record("NewRequest " + path)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewAsyncRequest records the call and fails like NewRequest.
func (f *Backend) NewAsyncRequest(collection model.ID, path, protocol string) (flowi.RequestTarget, error) {
	f.record("NewAsyncRequest " + path + " " + protocol)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewGraphQLRequest records the call and fails like NewRequest.
func (f *Backend) NewGraphQLRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	f.record("NewGraphQLRequest " + path)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewGRPCRequest records the call and fails like NewRequest.
func (f *Backend) NewGRPCRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	f.record("NewGRPCRequest " + path)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewFileRequest records the call and fails like NewRequest.
func (f *Backend) NewFileRequest(collection model.ID, path, format string) (flowi.RequestTarget, error) {
	f.record("NewFileRequest " + path + " " + format)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewDatasetRequest records the call and fails like NewRequest.
func (f *Backend) NewDatasetRequest(collection model.ID, path, driver string) (flowi.RequestTarget, error) {
	f.record("NewDatasetRequest " + path + " " + driver)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// GenerateGRPCRequests records the call and returns GeneratedGRPC.
func (f *Backend) GenerateGRPCRequests(_ model.ID, base model.GRPC, methods []grpcx.Method) (flowi.GeneratedGRPC, error) {
	f.record("GenerateGRPCRequests " + base.Server + " " + strconv.Itoa(len(methods)))
	return f.GeneratedGRPC, f.NewErr
}

// GRPCMethods returns GRPCMethods, or GRPCMethodsErr when it is set.
func (f *Backend) GRPCMethods(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) ([]grpcx.Method, error) {
	f.record("GRPCMethods")
	if f.GRPCMethodsErr != nil {
		return nil, f.GRPCMethodsErr
	}
	return f.GRPCMethodList, nil
}

// OpenConnection returns KeptConn, or KeptErr when it is set.
func (f *Backend) OpenConnection(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) (*engine.Kept, error) {
	f.record("OpenConnection")
	return f.KeptConn, f.KeptErr
}

// GraphQLSchema returns SchemaOf, or SchemaErr when it is set.
func (f *Backend) GraphQLSchema(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) (graphqlx.Schema, error) {
	f.record("GraphQLSchema")
	return f.SchemaOf, f.SchemaErr
}

// TryFlowAuth records the call and returns FlowTrial.
func (f *Backend) TryFlowAuth(_ context.Context, _ model.ID, _, _ string) (engine.FlowAuthTrial, error) {
	f.record("TryFlowAuth")
	return f.FlowTrial, nil
}

// TestConnection records the call and returns ConnectionProbe, or ConnectionErr when it is set.
func (f *Backend) TestConnection(_ context.Context, _ flowi.RequestTarget, _ model.RequestVersion, _ flowi.SendOptions) (engine.Probe, error) {
	f.record("TestConnection")
	return f.ConnectionProbe, f.ConnectionErr
}

// SeedRequestHooks records the call and fails with SeedErr when it is set.
func (f *Backend) SeedRequestHooks(t flowi.RequestTarget) error {
	f.record("SeedRequestHooks " + string(t.Request))
	return f.SeedErr
}

func (f *Backend) NewEnvironment(name string) (string, error) {
	f.record("NewEnvironment " + name)
	if f.NewErr != nil {
		return "", f.NewErr
	}
	return "/d/" + name + ".yaml", nil
}

func (f *Backend) SaveEnvironment(e model.Environment, _ bool) error {
	f.record("SaveEnvironment")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SavedEnvs = append(f.SavedEnvs, e)
	return f.SaveErr
}

// SetEnvironmentGroups makes groups the groups of the environments of the fake's collections that files name, as the
// real workspace does: a file the fake does not hold is an error and nothing changes. SaveErr is returned in its place
// when set.
func (f *Backend) SetEnvironmentGroups(files []string, groups []string, _ bool) error {
	f.record("SetEnvironmentGroups " + strings.Join(groups, "+"))
	return f.editEnvironments(files, func(e *model.Environment) { e.Groups = model.NormaliseGroups(groups) })
}

// SetEnvironmentColour marks the environments that files name with colour, as SetEnvironmentGroups does for groups.
func (f *Backend) SetEnvironmentColour(files []string, colour string, _ bool) error {
	f.record("SetEnvironmentColour " + colour)
	return f.editEnvironments(files, func(e *model.Environment) { e.Colour = colour })
}

// editEnvironments applies edit to the environments in files, all or none.
func (f *Backend) editEnvironments(files []string, edit func(*model.Environment)) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SaveErr != nil {
		return f.SaveErr
	}
	for _, file := range files {
		if !slices.ContainsFunc(f.Cols, func(c model.Collection) bool {
			return slices.ContainsFunc(c.Environments, func(e model.Environment) bool { return e.File == file })
		}) {
			return fmt.Errorf("environment file %s not found", file)
		}
	}
	for ci := range f.Cols {
		f.Cols[ci].Environments = slices.Clone(f.Cols[ci].Environments)
		for ei := range f.Cols[ci].Environments {
			if slices.Contains(files, f.Cols[ci].Environments[ei].File) {
				edit(&f.Cols[ci].Environments[ei])
			}
		}
	}
	return nil
}

// environmentGroups is EnvironmentGroups for a caller that holds Mu.
func (f *Backend) environmentGroups() []string {
	var envs []model.Environment
	for _, c := range f.Cols {
		envs = append(envs, c.Environments...)
	}
	all := model.EnvironmentGroups(envs)
	for _, g := range f.EnvGroups {
		if !slices.Contains(all, g) {
			all = append(all, g)
		}
	}
	slices.Sort(all)
	return all
}

// EnvironmentGroups are the groups made on their own and the ones the fake's environments name.
func (f *Backend) EnvironmentGroups() []string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.environmentGroups()
}

// AddEnvironmentGroup makes an empty group, refusing a name that cannot be one or that is taken.
func (f *Backend) AddEnvironmentGroup(name string) error {
	f.record("AddEnvironmentGroup " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.checkNewGroup(name); err != nil {
		return err
	}
	f.EnvGroups = append(f.EnvGroups, name)
	return nil
}

func (f *Backend) checkNewGroup(name string) error {
	switch {
	case name == "":
		return errors.New("give the group a name")
	case model.CheckGroup(name) != nil:
		return model.CheckGroup(name)
	case slices.Contains(f.environmentGroups(), name):
		return errors.New("there is already a group with this name")
	}
	return nil
}

// RenameEnvironmentGroup renames a group and moves its environments, as the real workspace does.
func (f *Backend) RenameEnvironmentGroup(from, to string, _ bool) error {
	f.record("RenameEnvironmentGroup " + from + " " + to)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if from == "" || !slices.Contains(f.environmentGroups(), from) {
		return errors.New("there is no such group")
	}
	if err := f.checkNewGroup(to); err != nil {
		return err
	}
	f.regroup(from, func(groups []string) []string {
		return append(slices.DeleteFunc(groups, func(g string) bool { return g == from }), to)
	})
	f.EnvGroups = append(slices.DeleteFunc(f.EnvGroups, func(g string) bool { return g == from }), to)
	return nil
}

// DeleteEnvironmentGroup removes a group and puts its environments in the default group.
func (f *Backend) DeleteEnvironmentGroup(name string, _ bool) error {
	f.record("DeleteEnvironmentGroup " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if name == "" || !slices.Contains(f.environmentGroups(), name) {
		return errors.New("there is no such group")
	}
	f.regroup(name, func(groups []string) []string {
		return slices.DeleteFunc(groups, func(g string) bool { return g == name })
	})
	f.EnvGroups = slices.DeleteFunc(f.EnvGroups, func(g string) bool { return g == name })
	return nil
}

// regroup changes the groups of the environments that are in group from, as change says. The caller holds Mu.
func (f *Backend) regroup(from string, change func([]string) []string) {
	for ci := range f.Cols {
		f.Cols[ci].Environments = slices.Clone(f.Cols[ci].Environments)
		for ei := range f.Cols[ci].Environments {
			e := &f.Cols[ci].Environments[ei]
			if slices.Contains(e.Groups, from) {
				e.Groups = model.NormaliseGroups(change(slices.Clone(e.Groups)))
			}
		}
	}
}

func (f *Backend) CollectionEnvironments(collection model.ID) ([]model.Environment, diag.List, error) {
	f.record("CollectionEnvironments " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.CollEnvs[collection]), nil, nil
}

func (f *Backend) Send(_ context.Context, _ flowi.RequestTarget, o flowi.SendOptions) (vm.Sending, error) {
	f.record("Send")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SendOpts = append(f.SendOpts, o)
	if f.SendFor != nil {
		s, err := f.SendFor(o)
		if err != nil {
			return nil, err
		}
		return s, nil
	}
	if f.SendErr != nil {
		return nil, f.SendErr
	}
	return f.NextSend, nil
}

// ExampleTaken says the names in TakenExamples are taken.
func (f *Backend) ExampleTaken(_ engine.Record, name string) (bool, error) {
	f.record("ExampleTaken " + name)
	return f.TakenExamples[name], nil
}

// ShareEnvironment says the collections in SharedEnvs already hold the environment.
func (f *Backend) ShareEnvironment(collection model.ID, name string, overwrite bool) (string, bool, []string, error) {
	f.record(fmt.Sprintf("ShareEnvironment %s %s %t", collection, name, overwrite))
	file := "/c/environments/" + name + ".yaml"
	if f.SharedEnvs[collection] && !overwrite {
		return file, true, nil, nil
	}
	return file, false, f.ShareNotes, nil
}

func (f *Backend) PinExample(_ engine.Record, name string) (string, error) {
	f.record("PinExample " + name)
	return "/c/requests/x.examples/" + name + ".json", nil
}

// Overlays returns the flowi overlays the test set up (OverlayList).
func (f *Backend) Overlays(model.ID) ([]model.Overlay, error) {
	f.record("Overlays")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.OverlayList), nil
}

// ApplyOverlay lays an overlay of OverlayList over v with the real rules.
func (f *Backend) ApplyOverlay(t flowi.RequestTarget, name string, v model.RequestVersion) (model.RequestVersion, []flowioverlay.Problem, error) {
	f.record("ApplyOverlay " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	ops, missing := flowioverlay.Resolve(f.OverlayList, name, t.Request)
	if missing != "" {
		return v, nil, errors.New("no flowi overlay named " + missing)
	}
	out, problems := flowioverlay.Apply(v, ops)
	return out, problems, nil
}

// DiffForOverlay diffs against the saved version of the request the test set up.
func (f *Backend) DiffForOverlay(_ flowi.RequestTarget, base string, edited model.RequestVersion) (flowi.OverlayDiff, error) {
	f.record("DiffForOverlay " + base)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for _, c := range f.Cols {
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				if v.Label == base {
					ops, unsupported := flowioverlay.Diff(v, edited)
					return flowi.OverlayDiff{Ops: ops, Unsupported: unsupported}, nil
				}
			}
		}
	}
	return flowi.OverlayDiff{}, errors.New("no version " + base)
}

// SaveAsOverlay records the call.
func (f *Backend) SaveAsOverlay(_ flowi.RequestTarget, in flowi.SaveOverlayInput, _ bool) error {
	f.record("SaveAsOverlay " + in.Name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SavedOverlays = append(f.SavedOverlays, in)
	return f.OverlayErr
}

// DeleteOverlay records the call.
func (f *Backend) DeleteOverlay(_ model.ID, name string) error {
	f.record("DeleteOverlay " + name)
	return nil
}

// OverlayText returns the overlay's file as OverlayFiles holds it.
func (f *Backend) OverlayText(_ model.ID, name string) (string, error) {
	f.record("OverlayText " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.OverlayFiles[name], nil
}

// ExportOverlayAsSpec returns the export in OverlayExports under the overlay's name.
func (f *Backend) ExportOverlayAsSpec(_ model.ID, name string) (flowi.OverlayExport, error) {
	f.record("ExportOverlayAsSpec " + name)
	return f.OverlayExports[name], f.OverlayErr
}

// WriteOverlayText keeps the text in OverlayFiles.
func (f *Backend) WriteOverlayText(_ model.ID, name, text string) error {
	f.record("WriteOverlayText " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.OverlayErr != nil {
		return f.OverlayErr
	}
	if f.OverlayFiles == nil {
		f.OverlayFiles = map[string]string{}
	}
	f.OverlayFiles[name] = text
	return nil
}

func (f *Backend) ClearCookies(collection string) error {
	f.record("ClearCookies " + collection)
	return nil
}

func (f *Backend) Cookies(collection string) ([]flowi.CookieInfo, error) {
	f.record("Cookies " + collection)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.CookieJar), f.CookiesErr
}

func (f *Backend) DeleteCookie(_, key string) error {
	f.record("DeleteCookie " + key)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.CookieJar = slices.DeleteFunc(f.CookieJar, func(c flowi.CookieInfo) bool { return c.Key == key })
	return nil
}

func (f *Backend) Schedules() []model.Schedule {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.ScheduleList)
}

func (f *Backend) AddSchedule(s model.Schedule) error {
	f.record("AddSchedule " + s.Name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ScheduleErr != nil {
		return f.ScheduleErr
	}
	f.ScheduleList = append(f.ScheduleList, s)
	return nil
}

func (f *Backend) SaveSchedule(old string, s model.Schedule) error {
	f.record("SaveSchedule " + old + " " + s.Name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ScheduleErr != nil {
		return f.ScheduleErr
	}
	if i := slices.IndexFunc(f.ScheduleList, func(x model.Schedule) bool { return x.Name == old }); i >= 0 {
		f.ScheduleList[i] = s
	}
	return nil
}

func (f *Backend) RemoveSchedule(name string) error {
	f.record("RemoveSchedule " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ScheduleErr != nil {
		return f.ScheduleErr
	}
	f.ScheduleList = slices.DeleteFunc(f.ScheduleList, func(x model.Schedule) bool { return x.Name == name })
	return nil
}

func (f *Backend) HasTriggerToken() (bool, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.TriggerSet, nil
}

func (f *Backend) NewTriggerToken() (string, error) {
	f.record("NewTriggerToken")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.TokenErr != nil {
		return "", f.TokenErr
	}
	f.TriggerSet = true
	return "tok-123", nil
}

func (f *Backend) Impact(flowi.RequestTarget, string) (analysis.Report, diag.List, error) {
	f.record("Impact")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.ImpactReport, nil, nil
}

// LintSpecs answers with SpecFindings: the spec findings of every collection, notes included.
func (f *Backend) LintSpecs(model.ID) (diag.List, error) {
	f.record("LintSpecs")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.SpecFindings, nil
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

func (f *Backend) Secrets() ([]flowi.SecretInfo, error) {
	if f.SecretsGate != nil {
		<-f.SecretsGate
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SecretsReads++
	return slices.Clone(f.SecretList), nil
}

func (f *Backend) VaultState() flowi.VaultState {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Vault
}

func (f *Backend) LockVault() {
	f.record("LockVault")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Vault.Unlocked, f.Vault.LocksIn = false, 0
}

// AutoLockVault locks the vault when the test says it has idled out (VaultIdledOut), like the library does.
func (f *Backend) AutoLockVault() bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if !f.Vault.Unlocked || !f.VaultIdledOut {
		return false
	}
	f.Vault.Unlocked, f.Vault.LocksIn = false, 0
	return true
}

func (f *Backend) DeclareSecret(env, name, _ string) error {
	f.record("DeclareSecret " + env + "/" + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SecretErr != nil {
		return f.SecretErr
	}
	for i, s := range f.SecretList {
		if s.Environment == env && s.Name == name {
			f.SecretList[i].Set = true
			return nil
		}
	}
	f.SecretList = append(f.SecretList, flowi.SecretInfo{Environment: env, Name: name, Set: true})
	return nil
}

func (f *Backend) SetSecret(env, name, _ string) error {
	f.record("SetSecret " + env + "/" + name)
	return f.markSecret(env, name, true)
}

func (f *Backend) RevealSecret(env, name string) (string, error) {
	f.record("RevealSecret " + env + "/" + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SecretErr != nil {
		return "", f.SecretErr
	}
	value, ok := f.SecretValues[env+"/"+name]
	if !ok {
		return "", diag.List{diag.New(diag.CodeSecretMissing, diag.Location{}, map[string]string{"name": name, "env": env})}.Err()
	}
	return value, nil
}

func (f *Backend) DiscardSecret(env, name string) error {
	f.record("DiscardSecret " + env + "/" + name)
	return f.markSecret(env, name, false)
}

func (f *Backend) UnsetSecret(env, name string) error {
	f.record("UnsetSecret " + env + "/" + name)
	return f.markSecret(env, name, false)
}

// markSecret stores or clears the listed secret, and fails with SecretErr
// when that is set.
func (f *Backend) markSecret(env, name string, set bool) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SecretErr != nil {
		return f.SecretErr
	}
	for i, s := range f.SecretList {
		if s.Environment == env && s.Name == name {
			f.SecretList[i].Set = set
		}
	}
	return nil
}

func (f *Backend) Mount(dir string) (model.Manifest, error) {
	f.record("Mount " + dir)
	return model.Manifest{}, f.MountErr
}

// Checks are the canned answers the fake gives for coverage, spec impact, access and drift.
type Checks struct {
	Coverage analysis.Coverage
	Impact   flowi.SpecImpact
	Specs    []string
	Files    []string           // what DescriptionFiles returns
	Counts   map[string]int     // what DescriptionRequests returns
	Exports  []flowi.ExportItem // what ExportItems lists
	Exported map[string]string  // the text ExportDescription returns, by id
	Impacts  []analysis.Report  // what CollectionImpact returns
	Rules    []flowi.SpecRule   // what SpecLintRules returns
	Access   flowi.AccessReport
	Saved    *flowi.SavedAccess // what LastAccess finds; nil: no check kept
	Drift    flowi.DriftReport
	Accepted []flowi.SchemaChange // what AcceptDrift says it changed
	Err      error
	// Review is what ReviewChanges returns, and ReviewErr the error it returns instead.
	Review    changes.Report
	ReviewErr error
}

func (f *Backend) OpenArazzo(_ context.Context, ref string) error {
	f.record("OpenArazzo " + ref)
	return f.Check.Err
}

func (f *Backend) OpenExample() error {
	f.record("OpenExample")
	return f.Check.Err
}

func (f *Backend) AllowSecretHost(host string) error {
	f.record("AllowSecretHost " + host)
	return f.Check.Err
}

func (f *Backend) Coverage(collection model.ID) (analysis.Coverage, error) {
	f.record("Coverage " + string(collection))
	return f.Check.Coverage, f.Check.Err
}

func (f *Backend) ImpactAgainst(collection model.ID, name string, spec []byte) (flowi.SpecImpact, error) {
	f.record("ImpactAgainst " + string(collection) + " " + name + " " + string(spec))
	return f.Check.Impact, f.Check.Err
}

func (f *Backend) SpecNames(model.ID) []string { return f.Check.Specs }

func (f *Backend) DescriptionFiles(model.ID) []string { return f.Check.Files }

func (f *Backend) DescriptionRequests(model.ID) map[string]int { return f.Check.Counts }

func (f *Backend) RemoveDescription(collection model.ID, file string) error {
	f.record("RemoveDescription " + string(collection) + " " + file)
	return f.Check.Err
}

func (f *Backend) ExportItems(model.ID) ([]flowi.ExportItem, error) {
	return f.Check.Exports, f.Check.Err
}

func (f *Backend) ExportDescription(collection model.ID, id string) ([]byte, error) {
	f.record("ExportDescription " + string(collection) + " " + id)
	text, ok := f.Check.Exported[id]
	if !ok {
		return nil, flowi.ErrNoExport
	}
	return []byte(text), f.Check.Err
}

func (f *Backend) CollectionImpact(collection model.ID) ([]analysis.Report, error) {
	f.record("CollectionImpact " + string(collection))
	return f.Check.Impacts, f.Check.Err
}

func (f *Backend) ReviewChanges(_ context.Context, collection model.ID) (changes.Report, error) {
	f.record("ReviewChanges " + string(collection))
	return f.Check.Review, f.Check.ReviewErr
}

func (f *Backend) MoveValueToSecret(m flowi.MoveToSecret) (flowi.SecretMoved, error) {
	f.record("MoveValueToSecret " + string(m.Request) + " " + m.List + " " + m.Name + " " + m.Secret + " " + m.Environment)
	if f.Check.Err != nil {
		return flowi.SecretMoved{}, f.Check.Err
	}
	return flowi.SecretMoved{Secret: m.Secret, Environment: m.Environment, Reference: "{{secret." + m.Secret + "}}"}, nil
}

func (f *Backend) SpecLintRules(collection model.ID) ([]flowi.SpecRule, error) {
	f.record("SpecLintRules " + string(collection))
	return f.Check.Rules, f.Check.Err
}

func (f *Backend) SetSpecLintRule(collection model.ID, rule, level string) error {
	f.record("SetSpecLintRule " + string(collection) + " " + rule + " " + level)
	return f.Check.Err
}

func (f *Backend) IgnoredProblems(collection model.ID) ([]flowi.IgnoreRule, error) {
	f.record("IgnoredProblems " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Ignored), f.Check.Err
}

func (f *Backend) StoredRecords(collection model.ID) ([]engine.Record, error) {
	f.record("StoredRecords " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Records), f.Check.Err
}

func (f *Backend) LinkDecisions(collection model.ID) ([]flowi.LinkDecision, error) {
	f.record("LinkDecisions " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Links), f.Check.Err
}

func (f *Backend) DecideLink(collection model.ID, d flowi.LinkDecision) error {
	f.record("DecideLink " + string(collection) + " " + d.Request + " " + d.Input + " " + d.From + " " + d.Field + " " + fmt.Sprint(d.Rejected))
	if f.Check.Err != nil {
		return f.Check.Err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Links = slices.DeleteFunc(f.Links, func(x flowi.LinkDecision) bool {
		return x.Request == d.Request && x.Input == d.Input && x.From == d.From && x.Field == d.Field
	})
	f.Links = append(f.Links, d)
	return nil
}

func (f *Backend) ForgetLinkDecision(collection model.ID, d flowi.LinkDecision) error {
	f.record("ForgetLinkDecision " + string(collection) + " " + d.Request + " " + d.Input + " " + d.From + " " + d.Field)
	if f.Check.Err != nil {
		return f.Check.Err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Links = slices.DeleteFunc(f.Links, func(x flowi.LinkDecision) bool {
		return x.Request == d.Request && x.Input == d.Input && x.From == d.From && x.Field == d.Field
	})
	return nil
}

func (f *Backend) IgnoreProblem(collection model.ID, rule flowi.IgnoreRule) error {
	f.record("IgnoreProblem " + string(collection) + " " + string(rule.Code) + " " + rule.File + " " + rule.Host)
	if f.Check.Err != nil {
		return f.Check.Err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if !slices.Contains(f.Ignored, rule) {
		f.Ignored = append(f.Ignored, rule)
	}
	return nil
}

func (f *Backend) StopIgnoringProblem(collection model.ID, rule flowi.IgnoreRule) error {
	f.record("StopIgnoringProblem " + string(collection) + " " + string(rule.Code) + " " + rule.File + " " + rule.Host)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Ignored = slices.DeleteFunc(f.Ignored, func(r flowi.IgnoreRule) bool { return r == rule })
	return f.Check.Err
}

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

func (f *Backend) OpenBundle(path string) error {
	f.record("OpenBundle " + path)
	return nil
}

func (f *Backend) Unmount(id model.ID) error {
	f.record("Unmount " + string(id))
	return nil
}

func (f *Backend) Relocate(id model.ID, dir string) error {
	f.record("Relocate " + string(id) + " " + dir)
	return nil
}

func (f *Backend) InitCollection(dir, name string) (model.Manifest, error) {
	f.record("InitCollection " + dir + " " + name)
	return model.Manifest{}, nil
}

func (f *Backend) PreviewImportSource(src flowi.ImportSource, collection model.ID) (flowi.ImportPlan, error) {
	f.record("PreviewImport " + string(src.Kind) + " " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Previewed = append(f.Previewed, src.Data)
	f.PreviewedSources = append(f.PreviewedSources, src)
	return f.Plan, f.PreviewErr
}

func (f *Backend) ApplyImportReport(p flowi.ImportPlan, o flowi.ApplyOptions) (flowi.ImportReport, error) {
	f.record("ApplyImport " + string(p.Collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.ApplyOpts = append(f.ApplyOpts, o)
	if f.ApplyErr != nil {
		return flowi.ImportReport{}, f.ApplyErr
	}
	// What the real one does with the plan's files: new ones are written, existing ones replaced, kept or
	// found the same, by the options.
	var r flowi.ImportReport
	for _, file := range p.Files {
		switch {
		case !file.Exists:
			r.Written = append(r.Written, file)
		case o.SkipExisting && !o.Overwrite:
			r.Kept = append(r.Kept, file)
		case file.Same:
			r.Unchanged = append(r.Unchanged, file)
		default:
			r.Replaced = append(r.Replaced, file)
		}
	}
	return r, nil
}

func (f *Backend) Watch(ctx context.Context) (<-chan flowi.Change, error) {
	f.record("Watch")
	if f.WatchErr != nil {
		return nil, f.WatchErr
	}
	if f.Changes == nil {
		return nil, nil
	}
	// Each watch gets its own channel fed from Changes until ctx ends.
	out := make(chan flowi.Change)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case ch, ok := <-f.Changes:
				if !ok {
					return
				}
				select {
				case out <- ch:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, nil
}

// WatchCalls counts started watches.
func (f *Backend) WatchCalls() int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := 0
	for _, c := range f.Calls {
		if c == "Watch" {
			n++
		}
	}
	return n
}

func (f *Backend) Reload(flowi.Change) (diag.List, error) {
	f.record("Reload")
	return nil, nil
}

// VariableReads answers with Reads.
func (f *Backend) VariableReads(model.ID) ([]flowi.VariableRead, error) {
	f.record("VariableReads")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Reads, nil
}

// SecretUses answers with Uses.
func (f *Backend) SecretUses() map[string][]flowi.SecretUse {
	f.record("SecretUses")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Uses
}

// DataFileTables answers with Tables, or TablesErr.
func (f *Backend) DataFileTables(context.Context, model.ID, string, string) ([]dataset.TableInfo, error) {
	f.record("DataFileTables")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Tables, f.TablesErr
}

// PreflightFlow answers with Needs.
func (f *Backend) PreflightFlow(flowi.FlowTarget, string, *model.Flow) ([]flowi.Need, error) {
	f.record("PreflightFlow")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Needs, nil
}

// AuthTokens answers with Tokens.
func (f *Backend) AuthTokens() []flowi.AuthToken {
	f.record("AuthTokens")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Tokens
}

// ForgetAuthToken records the id and drops the token from Tokens.
func (f *Backend) ForgetAuthToken(id string) error {
	f.record("ForgetAuthToken")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ForgetTokenErr != nil {
		return f.ForgetTokenErr
	}
	f.ForgottenTokens = append(f.ForgottenTokens, id)
	f.Tokens = slices.DeleteFunc(slices.Clone(f.Tokens), func(t flowi.AuthToken) bool { return strings.HasPrefix(t.ID, id) })
	return nil
}

// FlowWrites answers with FlowWritesOf.
func (f *Backend) FlowWrites(flowi.FlowTarget, *model.Flow) ([]flowi.FlowWrite, error) {
	f.record("FlowWrites")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.FlowWritesOf, nil
}

// DraftFlowWrites answers with FlowWritesOf, as FlowWrites does, and keeps the draft it was asked about.
func (f *Backend) DraftFlowWrites(_ model.ID, draft model.Flow) ([]flowi.FlowWrite, error) {
	f.record("DraftFlowWrites")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.LastTryDraft = draft
	return f.FlowWritesOf, nil
}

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

// FlowSum is DiskSum: set it to stand for the flow's file being changed by someone else.
func (f *Backend) FlowSum(flowi.FlowTarget) (string, error) {
	f.record("FlowSum")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.DiskSum, nil
}

// SaveFlow records the flow and replaces it in Cols.
func (f *Backend) SaveFlow(t flowi.FlowTarget, fl model.Flow, drop bool, expect string) error {
	f.record("SaveFlow")
	if f.SaveGate != nil {
		<-f.SaveGate
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SaveErr != nil && !drop {
		return f.SaveErr
	}
	if f.SaveFlowErr != nil {
		return f.SaveFlowErr
	}
	if expect != "" && f.DiskSum != "" && expect != f.DiskSum {
		return diag.List{diag.New(diag.CodeWriteChangedOnDisk, diag.Location{File: "flow.arazzo.yaml"}, map[string]string{"file": "flow.arazzo.yaml"})}.Err()
	}
	f.SavedFlows = append(f.SavedFlows, fl)
	if f.DiskSum != "" {
		f.DiskSum = fmt.Sprintf("saved-%d", len(f.SavedFlows)) // the file now holds what this save wrote
	}
	for ci := range f.Cols {
		for fi := range f.Cols[ci].Flows {
			if f.Cols[ci].Flows[fi].ID == t.Flow {
				f.Cols[ci].Flows[fi] = fl
			}
		}
	}
	return nil
}

func (f *Backend) NewFlow(collection model.ID, path string) (flowi.FlowTarget, error) {
	f.record("NewFlow " + path)
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	return flowi.FlowTarget{Collection: collection, Flow: "new"}, nil
}

// PreviewNewFlow shows the flow as a few lines of its own (id, request, with), not as the library writes it; Problems
// are PreviewDiags.
func (f *Backend) PreviewNewFlow(_ model.ID, path string, fl model.Flow) (flowi.FlowPreview, error) {
	f.record("PreviewNewFlow " + path)
	f.PreviewedFlow = fl
	if f.PreviewFailure != nil {
		return flowi.FlowPreview{}, f.PreviewFailure
	}
	var text strings.Builder
	text.WriteString("nodes:\n")
	for _, n := range fl.Nodes {
		text.WriteString("  - id: " + n.ID + "\n")
		if n.Request != nil {
			text.WriteString("    request: " + n.Request.Request.Path + "\n")
			for _, kv := range n.Request.With {
				text.WriteString("    with " + kv.Key + ": " + kv.Value + "\n")
			}
		}
	}
	return flowi.FlowPreview{Path: path, Name: path, File: "flows/" + path + ".arazzo.yaml", Text: flowi.FlowText{Flow: text.String(), File: "arazzo: 1.1.0\n" + text.String()}, Problems: f.PreviewDiags}, nil
}

func (f *Backend) NewUntitledFlow(collection model.ID) (flowi.FlowTarget, error) {
	f.record("NewUntitledFlow " + string(collection))
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	return flowi.FlowTarget{Collection: collection, Flow: "new"}, nil
}

func (f *Backend) NewFlowFromBlueprint(bp flowi.BlueprintTarget, collection model.ID, path string, values map[string]string) (flowi.FlowTarget, error) {
	call := "NewFlowFromBlueprint " + string(bp.Blueprint) + " " + path
	for _, k := range slices.Sorted(maps.Keys(values)) {
		call += " " + k + "=" + values[k]
	}
	f.record(call)
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	return flowi.FlowTarget{Collection: collection, Flow: "new"}, nil
}

func (f *Backend) CreateBlueprint(flow flowi.FlowTarget, path, name string) (flowi.BlueprintTarget, error) {
	f.record("CreateBlueprint " + string(flow.Flow) + " " + path + " " + name)
	if f.NewErr != nil {
		return flowi.BlueprintTarget{}, f.NewErr
	}
	return flowi.BlueprintTarget{Collection: flow.Collection, Blueprint: "new"}, nil
}

func (f *Backend) CreateHookBlueprint(collection model.ID, path, name, phase string, nodes []model.Node) (flowi.BlueprintTarget, error) {
	f.record(fmt.Sprintf("CreateHookBlueprint %s %s %s %s %d", collection, path, name, phase, len(nodes)))
	if f.NewErr != nil {
		return flowi.BlueprintTarget{}, f.NewErr
	}
	return flowi.BlueprintTarget{Collection: collection, Blueprint: "new"}, nil
}

// CustomizeDefault records the call and returns a target named after the default.
func (f *Backend) CustomizeDefault(collection model.ID, kind, phase string) (flowi.BlueprintTarget, error) {
	f.record(fmt.Sprintf("CustomizeDefault %s %s %s", collection, kind, phase))
	return flowi.BlueprintTarget{Collection: collection, Blueprint: model.ID(kind + "-" + phase)}, f.NewErr
}

// BlueprintSource returns BlueprintText, the text SaveBlueprintSource last stored.
func (f *Backend) BlueprintSource(t flowi.BlueprintTarget) (string, error) {
	f.record("BlueprintSource " + string(t.Blueprint))
	return f.BlueprintText, f.NewErr
}

// SaveBlueprintSource stores text as BlueprintText, or returns BlueprintDiags when they hold errors.
func (f *Backend) SaveBlueprintSource(t flowi.BlueprintTarget, text string) (diag.List, error) {
	f.record("SaveBlueprintSource " + string(t.Blueprint))
	if f.BlueprintDiags.HasErrors() || f.NewErr != nil {
		return f.BlueprintDiags, f.NewErr
	}
	f.BlueprintText = text
	return nil, nil
}

// NewNamedAuth adds the authentication to the fake's collection, so the
// screens that list them see it after the reload.
func (f *Backend) NewNamedAuth(collection model.ID, name, description string, auth model.Auth) (flowi.AuthTarget, error) {
	f.record("NewNamedAuth " + name + " " + auth.Type)
	if f.NewErr != nil {
		return flowi.AuthTarget{}, f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	id := model.ID("AUTH-" + name)
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == collection {
			f.Cols[i].Auths = append(slices.Clone(f.Cols[i].Auths), model.NamedAuth{Meta: model.Meta{ID: id, Name: name, Description: description}, Auth: auth})
		}
	}
	return flowi.AuthTarget{Collection: collection, Auth: id}, nil
}

func (f *Backend) SaveNamedAuth(t flowi.AuthTarget, a model.NamedAuth) error {
	f.record("SaveNamedAuth " + string(t.Auth) + " " + a.Auth.Type)
	if f.NewErr != nil {
		return f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i := range f.Cols {
		auths := slices.Clone(f.Cols[i].Auths)
		for j := range auths {
			if f.Cols[i].Manifest.ID == t.Collection && auths[j].ID == t.Auth {
				auths[j].Description, auths[j].Auth = a.Description, a.Auth
			}
		}
		f.Cols[i].Auths = auths
	}
	return nil
}

func (f *Backend) RenameNamedAuth(t flowi.AuthTarget, name string) error {
	f.record("RenameNamedAuth " + string(t.Auth) + " " + name)
	if f.NewErr != nil {
		return f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i := range f.Cols {
		auths := slices.Clone(f.Cols[i].Auths)
		for j := range auths {
			if f.Cols[i].Manifest.ID == t.Collection && auths[j].ID == t.Auth {
				auths[j].Name = name
			}
		}
		f.Cols[i].Auths = auths
	}
	return nil
}

func (f *Backend) DeleteNamedAuth(t flowi.AuthTarget) error {
	f.record("DeleteNamedAuth " + string(t.Auth))
	if f.NewErr != nil {
		return f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == t.Collection {
			f.Cols[i].Auths = slices.DeleteFunc(slices.Clone(f.Cols[i].Auths), func(a model.NamedAuth) bool { return a.ID == t.Auth })
		}
	}
	return nil
}

func (f *Backend) DeleteBlueprint(t flowi.BlueprintTarget) error {
	f.record("DeleteBlueprint " + string(t.Blueprint))
	return f.NewErr
}

func (f *Backend) Announcements(context.Context, bool) (announce.Result, error) {
	f.record("Announcements")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.News, f.NewsErr
}

// RequestActivity returns ActivityResult.
func (f *Backend) RequestActivity(_ flowi.RequestTarget) (flowi.Activity, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.ActivityResult, nil
}

// FlowActivity returns ActivityResult.
func (f *Backend) FlowActivity(_ flowi.FlowTarget) (flowi.Activity, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.ActivityResult, nil
}

// ForwardTargets returns the targets the test set up (ForwardTargetList).
func (f *Backend) ForwardTargets(env string) []flowi.ForwardTarget {
	f.record("ForwardTargets " + env)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.ForwardTargetList)
}

func (f *Backend) ServeDefaults() flowi.ServeOptions {
	return flowi.ServeOptions{ReplayAddr: "127.0.0.1:8525", TriggerAddr: "127.0.0.1:8526", ShutdownTimeout: 30 * time.Second, MaxRuns: 4, TrafficLog: 1000}
}

func (f *Backend) Serve(ctx context.Context, o flowi.ServeOptions) (vm.Serving, error) {
	f.record("Serve " + o.ReplayAddr)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.ServedWith = append(f.ServedWith, o)
	if f.ServeErr != nil {
		return nil, f.ServeErr
	}
	if f.ServeLog == nil {
		f.ServeLog = replay.NewLog(100)
	}
	s := &Serving{addr: o.ReplayAddr, log: f.ServeLog, err: f.ServeWait, done: make(chan struct{})}
	go func() { <-ctx.Done(); close(s.done) }() // the fake server stops with its context
	return s, nil
}

// Serving is the fake server Backend.Serve returns.
type Serving struct {
	addr string
	log  *replay.Log
	err  error
	done chan struct{}
}

func (s *Serving) ReplayAddr() string  { return s.addr }
func (s *Serving) TriggerAddr() string { return "127.0.0.1:8526" }
func (s *Serving) Upcoming() []scheduler.Upcoming {
	return []scheduler.Upcoming{{Name: "nightly", At: time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)}}
}
func (s *Serving) Notes() []string      { return []string{"a note"} }
func (s *Serving) Traffic() *replay.Log { return s.log }
func (s *Serving) Wait() error          { <-s.done; return s.err }

// ScratchID is the collection the fake's Scratch and NewScratchRequest use.
const ScratchID model.ID = "SCRATCH"

func (f *Backend) NewDraft(name string) (model.Manifest, error) {
	f.record("NewDraft " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return model.Manifest{}, f.NewErr
	}
	m := model.Manifest{Meta: model.Meta{ID: model.ID("D-" + name), Name: name}, File: "/drafts/" + name + "/flowi.yaml"}
	f.Cols = append(slices.Clone(f.Cols), model.Collection{Root: "/drafts/" + name, Manifest: m})
	return m, nil
}

func (f *Backend) Scratch() (model.Manifest, error) {
	f.record("Scratch")
	return model.Manifest{Meta: model.Meta{ID: ScratchID, Name: "Scratch"}}, nil
}

func (f *Backend) NewScratchRequest() (flowi.RequestTarget, error) {
	f.record("NewScratchRequest")
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: ScratchID, Request: "new"}, nil
}

func (f *Backend) IsDraft(id model.ID) bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.DraftIDs[id]
}

func (f *Backend) SaveDraft(id model.ID, dir string) error {
	f.record("SaveDraft " + string(id) + " " + dir)
	return nil
}

func (f *Backend) TrashDraft(id model.ID) (flowi.TrashedItem, error) {
	f.record("TrashDraft " + string(id))
	if f.NewErr != nil {
		return flowi.TrashedItem{}, f.NewErr
	}
	item := flowi.TrashedItem{ID: "trash-draft-" + string(id), Kind: flowi.TrashCollection, Name: string(id), Path: string(id), Collection: id, DraftDir: string(id)}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = append(f.Trash, item)
	return item, nil
}

func (f *Backend) FlowLayout(t flowi.FlowTarget) (model.Layout, diag.List, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Layout.Nodes == nil {
		return model.Layout{Flow: t.Flow, Nodes: map[string]model.Point{}}, nil, nil
	}
	return f.Layout, nil, nil
}

func (f *Backend) SaveFlowLayout(_ flowi.FlowTarget, l model.Layout) error {
	f.record("SaveFlowLayout")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Layout = l
	return nil
}

func (f *Backend) KeptNames(flowi.RequestTarget) []flowi.KeptName {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.KeptList)
}

func (f *Backend) SavedValues(flowi.RequestTarget) []flowi.SavedValue {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.SavedList)
}

func (f *Backend) ForgetSaved(scope string, _ flowi.RequestTarget, name string) bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	before := len(f.SavedList)
	f.SavedList = slices.DeleteFunc(f.SavedList, func(v flowi.SavedValue) bool { return v.Scope == scope && v.Name == name })
	return len(f.SavedList) != before
}

func (f *Backend) ClearSaved(model.ID) int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := len(f.SavedList)
	f.SavedList = nil
	return n
}

func (f *Backend) ResponseFields(flowi.RequestTarget, string) ([]flowi.Completion, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.FieldList), nil
}

func (f *Backend) Completions(model.ID, model.Flow, string) ([]flowi.Completion, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.CompletionList), nil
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

// Running replays EventList and then returns Result.
type Running struct {
	EventList []engine.Event
	Result    engine.RunResult
	Hold      chan struct{} // when set, the event channel stays open until Hold is closed (a run that is still going)
}

// Events replays the events and closes (after Hold, when it is set).
func (r *Running) Events() <-chan engine.Event {
	ch := make(chan engine.Event, len(r.EventList))
	for _, e := range r.EventList {
		ch <- e
	}
	if r.Hold != nil {
		go func() {
			<-r.Hold
			close(ch)
		}()
		return ch
	}
	close(ch)
	return ch
}

// Wait returns Result.
func (r *Running) Wait() engine.RunResult { return r.Result }

// Sending replays EventList and then returns Result.
type Sending struct {
	EventList []engine.Event
	Result    engine.SendResult
}

func (s *Sending) Events() <-chan engine.Event {
	ch := make(chan engine.Event, len(s.EventList))
	for _, e := range s.EventList {
		ch <- e
	}
	close(ch)
	return ch
}

func (s *Sending) Wait() engine.SendResult { return s.Result }

// SyncWorker runs calls inline on the test's goroutine: the test acts as
// the UI goroutine, so results must not arrive from another one.
func SyncWorker() *vm.Worker { return vm.NewInlineWorker() }

// SampleCollection is a collection with two requests in a folder, one at
// the root, two environments and one flow.
func SampleCollection() model.Collection {
	v := func(method, url string) []model.RequestVersion {
		return []model.RequestVersion{{Label: "1", Method: method, URL: url}}
	}
	return model.Collection{
		Root:     "/c",
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1", Name: "Shop"}, File: "/c/flowi.yaml"},
		Environments: []model.Environment{
			{Meta: model.Meta{Name: "staging"}, File: "/c/environments/staging.yaml", Vars: []model.EnvVar{{Name: "base_url", Value: "https://s"}, {Name: "password", Secret: true}}},
			{Meta: model.Meta{Name: "local"}, File: "/c/environments/local.yaml"},
		},
		Requests: []model.Request{
			{Meta: model.Meta{ID: "R1", Name: "Login"}, Path: "auth/login", File: "/c/requests/auth/login.req.yaml", Versions: v("POST", "{{env.base_url}}/login")},
			{Meta: model.Meta{ID: "R2", Name: "Verify"}, Path: "auth/verify", File: "/c/requests/auth/verify.req.yaml", Versions: v("POST", "{{env.base_url}}/verify")},
			{Meta: model.Meta{ID: "R3", Name: "Health"}, Path: "health", File: "/c/requests/health.req.yaml", Versions: v("GET", "{{env.base_url}}/health")},
		},
		Flows: []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.flow.yaml"}},
	}
}

// IdleScheduler never runs what it is given: tests of screens that edit
// requests must not leave a real 10-second autosave timer behind, which
// would fire into a later test.
type IdleScheduler struct{}

// After returns a stop that does nothing.
func (IdleScheduler) After(time.Duration, func()) func() { return func() {} }

// KeepFlowEdits remembers the flow in Kept; KeptFlowEdits returns it as "nodes: <count>" and forgets it.
func (f *Backend) KeepFlowEdits(t flowi.FlowTarget, fl model.Flow) error {
	f.record("KeepFlowEdits " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Kept == nil {
		f.Kept = map[model.ID]model.Flow{}
	}
	f.Kept[t.Flow] = fl
	return nil
}

func (f *Backend) KeptFlowEdits(t flowi.FlowTarget) (string, bool, error) {
	f.record("KeptFlowEdits " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	fl, ok := f.Kept[t.Flow]
	delete(f.Kept, t.Flow)
	return fmt.Sprintf("nodes: %d\n", len(fl.Nodes)), ok, nil
}
