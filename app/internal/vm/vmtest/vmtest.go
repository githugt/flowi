// SPDX-License-Identifier: AGPL-3.0-or-later

// Package vmtest has test doubles for view-model and screen tests.
package vmtest

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	"github.com/githugt/flowi/lib/graphqlx"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
	"github.com/githugt/flowi/lib/serve/recording"
	"github.com/githugt/flowi/lib/serve/replay"
	"github.com/githugt/flowi/lib/serve/scheduler"

	"github.com/githugt/flowi/app/internal/vm"
)

// StoredEdit is one StoreEdit call.
type StoredEdit struct {
	Target  flowi.RequestTarget
	Base    string
	Overlay string
	Version model.RequestVersion
}

// Backend is an in-memory vm.Backend. Tests set its fields; the calls made are
// recorded and read with CallLog. mu guards every field: the worker calls it from other
// goroutines.
type Backend struct {
	// SecurityList and SecurityFound are what the security check is answered with.
	SecurityList  []flowi.SecurityRequest
	SecurityFound *flowi.SecurityResult
	Streams       // saving and sending recorded messages (streams.go)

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
	Held              map[string]string // pasted values held in memory, by env/name
	Vault             flowi.VaultState  // what VaultState answers
	VaultIdledOut     bool              // AutoLockVault locks an unlocked vault
	SecretsReads      int               // how often Secrets was called
	SaveErr           error
	SaveFlowErr       error // fails SaveFlow alone, so the requests saved before it are saved
	ForwardTargetList []flowi.ForwardTarget
	// Recording: what KeepRecording was given (KeptRecordings), the error it returns, and the endpoints KnownEndpoints knows ("GET /orders").
	KeptRecordings    []importers.Result
	KeepErr           error
	KnownEndpointList []string
	// SavedEndpointList is the requests SavedEndpoints finds, by "GET /orders"; PathList the paths RequestPaths lists; KeptChanges
	// the changes each KeepRecording was given; ChangeLines what PreviewChanges says; UndoneRecordings what
	// UndoChanges was given, and UndoErr what it returns.
	SavedEndpointList map[string]recording.SavedRef
	PathList          []string
	KeptChanges       [][]importers.Change
	ChangeLines       []string
	// DuplicateFound is what DuplicateOf says the collection has (no Base: nothing), DuplicateID the request ApplyChange
	// reports changing, and AppliedSaves the changes it was given.
	DuplicateFound   flowi.Duplicate
	DuplicateID      model.ID
	AppliedSaves     []importers.Change
	UndoneRecordings []flowi.AppliedChanges
	UndoErr          error
	ActivityResult   flowi.Activity // what RequestActivity and FlowActivity return
	NextSend         *Sending
	TakenExamples    map[string]bool   // example names ExampleTaken says are taken
	SharedEnvs       map[model.ID]bool // collections whose environments folder already holds the shared environment
	ShareNotes       []string          // what ShareEnvironment says to tell the person
	EnvGroups        []string          // the groups made on their own, as workspace.yaml lists them; the environments' own come on top
	// SendFor, when set, answers each Send from its options (a request matrix needs a different outcome per cell).
	SendFor      func(flowi.SendOptions) (*Sending, error)
	SendErr      error
	Changes      chan flowi.Change
	WatchErr     error    // Watch fails with it
	calls        []string // read through CallLog or Called
	Saved        []model.Request
	SavedRecord  *engine.Record           // what LastResponse and StoredRecord return
	Stored       []flowi.StoredResponse   // what StoredResponses returns
	Trash        []flowi.TrashedItem      // what ListTrash returns
	StaleDrafts  []flowi.TrashedItem      // what the next TrashStaleDrafts moves (an item's Name is the id open is asked about)
	trashedReqs  map[string]model.Request // requests deleted into Trash, by item id, for RestoreFromTrash
	trashedFlows map[string]model.Flow    // flows deleted into Trash, by item id
	RunList      []flowi.RunSummary       // what FlowRuns returns
	// NotebookNames are what NotebookList lists, by collection; NotebookRunList what NotebookRuns returns, by notebook
	// name; RunNotebook records a run at the head of it with the status NotebookStatus ("" is passed).
	NotebookNames   map[model.ID][]string
	NotebookRunList map[string][]flowi.RunSummary
	NotebookStatus  string
	NotebookErr     error
	RunDetails      map[string]flowi.RunDetail // what FlowRunDetail returns, by run id
	RunStepList     map[string]flowi.RunSteps  // what FlowRunSteps returns, by run id
	Compat          diag.List                  // what FlowCompatibility returns
	SchemaStore     Schemas                    // what the schema calls work on
	Examples        ExampleFake                // what the Examples tab's calls work on
	SavedEnvs       []model.Environment
	CollEnvs        map[model.ID][]model.Environment // what CollectionEnvironments returns, by collection
	SendOpts        []flowi.SendOptions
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
	RunFor          func(flowi.RunOptions) (*Running, error)
	LoadFor         func(flowi.LoadOptions) (flowi.LoadResult, error)
	LastLoadOptions flowi.LoadOptions
	LastLoadContext context.Context    // the context of the latest LoadFlow: a test can see whether the load test was cancelled
	LastRunOptions  flowi.RunOptions   // the options of the latest RunFlow
	LastRunContext  context.Context    // the context of the latest RunFlow: a test can see whether the run was cancelled
	RunOptionsLog   []flowi.RunOptions // the options of every RunFlow, in order
	ImpactReport    analysis.Report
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
	ServeWait  error    // what the fake server's Wait returns after its context ends
	ServeNotes []string // more notes of the fake server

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

	ScheduleList []model.Schedule // Schedules lists these; the schedule calls change them
	ScheduleErr  error            // AddSchedule, SaveSchedule and RemoveSchedule fail with it
	TokenErr     error            // the trigger token calls fail with it
	// TriggerTokenList and TriggerCallList are the tokens of the HTTP trigger and the calls it answered.
	TriggerTokenList []flowi.TriggerTokenInfo
	TriggerCallList  []flowi.TriggerCall
	ArazzoNotes      diag.List               // ExportArazzo lists these as what had no Arazzo equivalent
	ArazzoErr        error                   // ExportArazzo fails with it
	Kept             map[model.ID]model.Flow // KeepFlowEdits stores here, by flow
	ParsedFlow       *model.Flow             // ParseFlowSource returns this flow (else the stored flow, unchanged)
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
	f.calls = append(f.calls, call)
}

// CallLog is a copy of the calls made so far. Tests read the calls through it: the workspace's watch goroutine records
// its own call while a test reads, so reading the slice unlocked is a data race. The field is private so that no test
// can: it was seen on the Windows runner, fixed in one test, and then seen again on the macOS one in another.
func (f *Backend) CallLog() []string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.calls)
}

// Called reports whether call was made.
func (f *Backend) Called(call string) bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Contains(f.calls, call)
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

// Schemas is what ListSchemas, SchemaFor and DeleteSchema work on, by part.
type Schemas = map[flowi.SchemaPart]schemainfer.Schema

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

// WatchCalls counts started watches.
func (f *Backend) WatchCalls() int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == "Watch" {
			n++
		}
	}
	return n
}

// Serving is the fake server Backend.Serve returns.
type Serving struct {
	notes []string // after "a note": Backend.ServeNotes
	addr  string
	log   *replay.Log
	err   error
	done  chan struct{}
}

func (s *Serving) ReplayAddr() string  { return s.addr }
func (s *Serving) TriggerAddr() string { return "127.0.0.1:8526" }
func (s *Serving) Upcoming() []scheduler.Upcoming {
	return []scheduler.Upcoming{{Name: "nightly", At: time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)}}
}
func (s *Serving) Notes() []string      { return append([]string{"a note"}, s.notes...) }
func (s *Serving) Traffic() *replay.Log { return s.log }
func (s *Serving) Wait() error          { <-s.done; return s.err }

// ScratchID is the collection the fake's Scratch and NewScratchRequest use.
const ScratchID model.ID = "SCRATCH"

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
