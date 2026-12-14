// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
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
)

// Backend is the part of the flowi-lib workspace the view-models use. Its
// methods block (disk, network, vault): call them only through a Worker.
type Backend interface {
	// ExamplesBackend is what the Examples tab and the replayer feed use.
	ExamplesBackend
	WorkspaceName() string
	// SessionDir is where what carries over between sessions is kept.
	SessionDir() string
	Collections() []model.Collection
	Missing() []model.ID
	MountedPaths() map[model.ID]string
	Validate() diag.List
	Settings(collection model.ID) settings.Resolved
	SetUserSetting(key, raw string) error
	ResetUserSetting(key string) error

	SaveRequest(t flowi.RequestTarget, r model.Request, dropComments bool) error
	// StoreEdit keeps v as the request's dirty edit of version base; overlay names the flowi overlay it was made with ("" for none).
	StoreEdit(t flowi.RequestTarget, base, overlay string, v model.RequestVersion) error
	DiscardEdit(t flowi.RequestTarget) error
	PreviewRequest(t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, includeSecrets bool) (engine.Preview, error)
	NewRequest(collection model.ID, path string) (flowi.RequestTarget, error)
	// NewAsyncRequest is NewRequest for an async request of a protocol.
	NewAsyncRequest(collection model.ID, path, protocol string) (flowi.RequestTarget, error)
	// NewGraphQLRequest is NewRequest for a GraphQL request.
	NewGraphQLRequest(collection model.ID, path string) (flowi.RequestTarget, error)
	// NewGRPCRequest is NewRequest for a gRPC request.
	NewGRPCRequest(collection model.ID, path string) (flowi.RequestTarget, error)
	// NewDatasetRequest is NewRequest for a dataset request of the given driver.
	NewDatasetRequest(collection model.ID, path, driver string) (flowi.RequestTarget, error)
	// NewFileRequest is NewRequest for a data file request of the given format.
	NewFileRequest(collection model.ID, path, format string) (flowi.RequestTarget, error)
	// GenerateGRPCRequests makes a gRPC request per method of base's schema.
	GenerateGRPCRequests(collection model.ID, base model.GRPC, methods []grpcx.Method) (flowi.GeneratedGRPC, error)
	// GRPCMethods lists the methods of the schema the gRPC version v would use.
	GRPCMethods(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) ([]grpcx.Method, error)
	// GraphQLSchema asks the server of the GraphQL version v for its schema (introspection).
	GraphQLSchema(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (graphqlx.Schema, error)
	// OpenConnection connects the message version v and keeps the connection open for the caller to drive and close.
	OpenConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (*engine.Kept, error)
	// TestConnection connects and signs in as the message or database version v would, sending and reading nothing.
	TestConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (engine.Probe, error)
	// NewFolder creates a folder under tree ("requests" or "flows").
	NewFolder(collection model.ID, tree, path string) error
	// SetFolderOrder sets the order the entries of a folder are shown in (dir "" is the top of the tree).
	SetFolderOrder(collection model.ID, tree, dir string, order []string, dropComments bool) error
	// SetRequestLabels, SetFlowLabels and SetFolderLabels set the tags and the development status ("" for none of its
	// own) of a request, a flow or a folder (dir under tree) in its file.
	SetRequestLabels(t flowi.RequestTarget, tags []string, status string, dropComments bool) error
	SetFlowLabels(t flowi.FlowTarget, tags []string, status string, dropComments bool) error
	SetFolderLabels(collection model.ID, tree, dir string, tags []string, status string, dropComments bool) error
	// SaveStatuses replaces the statuses a collection adds to the defaults.
	SaveStatuses(collection model.ID, statuses []model.Status, dropComments bool) error
	MoveFolder(collection model.ID, tree, from, to string) error
	// DeleteFolderToTrash takes a folder of requests or of flows, with everything in it, into the trash as one item.
	DeleteFolderToTrash(collection model.ID, tree, path string) (flowi.TrashedItem, error)
	SeedRequestHooks(t flowi.RequestTarget) error
	MoveRequest(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error)
	DuplicateRequest(t flowi.RequestTarget, path string) (flowi.RequestTarget, error)
	// DuplicateRequestTo copies a request to path in another (or the same) collection.
	DuplicateRequestTo(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error)
	DeleteRequest(t flowi.RequestTarget) error
	// DeleteRequestToTrash and DeleteFlowToTrash remove an item the way the tree does: into the trash, from where
	// RestoreFromTrash puts it back where it was.
	DeleteRequestToTrash(t flowi.RequestTarget) (flowi.TrashedItem, error)
	DeleteFlowToTrash(t flowi.FlowTarget) (flowi.TrashedItem, error)
	DuplicateFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error)
	// MoveFlow renames a flow or moves it to another folder of its collection, keeping its id and its saved runs.
	MoveFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error)
	// SetCollectionDetails writes the name and the description of a collection.
	SetCollectionDetails(collection model.ID, name, description string, o flowi.SaveOptions) error
	DeleteFlow(t flowi.FlowTarget) error
	// DeleteEnvironment removes the file and the secret values it declared from the vault.
	DeleteEnvironment(file string) error
	// EnvironmentImpact names the secrets deleting the environment file takes with it and the environments that build on it.
	EnvironmentImpact(file string) (flowi.EnvImpact, error)
	// Environments are the workspace's own: the same in every collection.
	Environments() []model.Environment
	// CollectionEnvironments are the environment files a collection ships in its own environments/ folder.
	CollectionEnvironments(collection model.ID) ([]model.Environment, diag.List, error)
	// ExportMermaid is the saved flow as a Mermaid flowchart.
	ExportMermaid(t flowi.FlowTarget) (string, error)
	ExportArazzo(t flowi.FlowTarget) ([]byte, diag.List, error)
	// FlowSource shows f (flow t with unsaved edits) as text; ParseFlowSource reads such text back.
	FlowSource(t flowi.FlowTarget, f model.Flow) (flowi.FlowText, error)
	ParseFlowSource(t flowi.FlowTarget, text string) (model.Flow, diag.List, error)
	// ParseFlowSnippet reads steps copied from a flow, whose requests may be named by path alone, as a portable copy writes.
	ParseFlowSnippet(t flowi.FlowTarget, text string) (model.Flow, diag.List, error)
	// CheckFlowDraft validates f in place of flow t and returns the problems in that flow.
	CheckFlowDraft(t flowi.FlowTarget, f model.Flow) diag.List
	// KeepFlowEdits stores a flow's unsaved edits for the next start; KeptFlowEdits returns them as source text and forgets them.
	KeepFlowEdits(t flowi.FlowTarget, f model.Flow) error
	KeptFlowEdits(t flowi.FlowTarget) (string, bool, error)
	SaveEnvironment(e model.Environment, dropComments bool) error
	// SetEnvironmentGroups makes groups the groups of the workspace environments in files; none is the default group.
	SetEnvironmentGroups(files []string, groups []string, dropComments bool) error
	// SetEnvironmentColour marks the workspace environments in files with a colour; "" is the default colour.
	SetEnvironmentColour(files []string, colour string, dropComments bool) error
	// EnvironmentGroups lists the named groups, sorted: the ones made on their own and the ones an environment names.
	EnvironmentGroups() []string
	// AddEnvironmentGroup makes a group with no environment in it; RenameEnvironmentGroup and DeleteEnvironmentGroup
	// change one together with its environments (deleting moves them to the default group).
	AddEnvironmentGroup(name string) error
	RenameEnvironmentGroup(from, to string, dropComments bool) error
	DeleteEnvironmentGroup(name string, dropComments bool) error
	// NewEnvironment creates an empty environment and returns its file.
	NewEnvironment(name string) (string, error)

	Send(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (Sending, error)
	// LastResponse is the response the last send of version saved on disk.
	LastResponse(t flowi.RequestTarget, version string) (engine.Record, bool)
	// FlowRuns lists the saved runs of a flow, newest first.
	FlowRuns(t flowi.FlowTarget, limit int) []flowi.RunSummary
	// FlowRunSteps reads a saved run step by step, for its list and timeline.
	FlowRunSteps(t flowi.FlowTarget, id string) (flowi.RunSteps, error)
	// DeleteFlowRun deletes one saved run of a flow; ClearFlowRuns deletes all of them and says how many files went.
	DeleteFlowRun(t flowi.FlowTarget, id string) error
	ClearFlowRuns(t flowi.FlowTarget) (int, error)
	// FlowRunDetail reads what one saved run did at each node and the variables it ended with.
	FlowRunDetail(t flowi.FlowTarget, id string) (flowi.RunDetail, error)
	// FlowCompatibility lists the steps of a flow only Flowi can run (FLW-ARAZZO-002).
	FlowCompatibility(t flowi.FlowTarget) diag.List
	// ListSchemas, SchemaFor and DeleteSchema are the schemas learned from
	// (or imported for) a request version.
	ListSchemas(t flowi.RequestTarget, version string) []flowi.SchemaPart
	SchemaFor(t flowi.RequestTarget, version string, part flowi.SchemaPart) (schemainfer.Schema, flowi.SchemaSource, bool)
	DeleteSchema(t flowi.RequestTarget, version string, part flowi.SchemaPart) error
	PinExample(rec engine.Record, name string) (string, error)
	// StoredRecords reads every response the collection's requests have stored, with the request as it was sent. The
	// values can be secrets: they are for comparing, never for showing.
	StoredRecords(collection model.ID) ([]engine.Record, error)
	// ShareEnvironment writes the workspace's environment name into the collection's own environments folder; a file
	// already there is kept unless overwrite is set (existed then says so). Notes are things to tell the person.
	ShareEnvironment(collection model.ID, name string, overwrite bool) (file string, existed bool, notes []string, err error)
	// ExampleTaken says whether pinning rec as name (empty: its status) would replace an example that is already there.
	ExampleTaken(rec engine.Record, name string) (bool, error)
	// TrashStaleDrafts moves old, unused try-out requests and flows of Scratch to the trash;
	// ListTrash, RestoreFromTrash, DeleteFromTrash and EmptyTrash are the rest of the trash.
	TrashStaleDrafts(olderThan time.Duration, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error)
	ListTrash() ([]flowi.TrashedItem, error)
	RestoreFromTrash(id string) (string, error)
	DeleteFromTrash(id string) error
	EmptyTrash() error
	// TrashExcessDrafts moves the oldest requests and flows of Scratch to the trash while it holds more than limit.
	// PurgeTrashOlderThan removes for good what has been in the trash longer than age and returns how many went.
	TrashExcessDrafts(limit int, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error)
	PurgeTrashOlderThan(age time.Duration) (int, error)
	// Overlays lists the flowi overlays of a collection; ApplyOverlay lays one over a version
	// as a send would; DiffForOverlay and SaveAsOverlay store an edit as one; OverlayText and
	// WriteOverlayText read and write an overlay's file for the overlay editor.
	Overlays(collection model.ID) ([]model.Overlay, error)
	ApplyOverlay(t flowi.RequestTarget, name string, v model.RequestVersion) (model.RequestVersion, []flowioverlay.Problem, error)
	DiffForOverlay(t flowi.RequestTarget, base string, edited model.RequestVersion) (flowi.OverlayDiff, error)
	SaveAsOverlay(t flowi.RequestTarget, in flowi.SaveOverlayInput, dropComments bool) error
	DeleteOverlay(collection model.ID, name string) error
	OverlayText(collection model.ID, name string) (string, error)
	ExportOverlayAsSpec(collection model.ID, name string) (flowi.OverlayExport, error)
	WriteOverlayText(collection model.ID, name, text string) error
	// StoredResponses lists what is kept for a request: pinned examples and saved responses.
	StoredResponses(t flowi.RequestTarget) ([]flowi.StoredResponse, error)
	DeleteStoredResponse(t flowi.RequestTarget, kind, version, name string) error
	// StoredRecord reads a saved response back, to show it.
	StoredRecord(t flowi.RequestTarget, version, name string) (engine.Record, error)
	ClearCookies(collection string) error
	Cookies(collection string) ([]flowi.CookieInfo, error)
	DeleteCookie(collection, key string) error
	Impact(t flowi.RequestTarget, version string) (analysis.Report, diag.List, error)
	// LintSpecs is what the spec linter finds in the descriptions a collection kept, notes included: the findings the
	// collection's page lists. Validate has the ones that are problems.
	LintSpecs(collection model.ID) (diag.List, error)
	// Callers lists the flow steps that run each request: what deleting it would leave pointing at nothing.
	Callers(ts []flowi.RequestTarget) map[flowi.RequestTarget][]analysis.Caller
	// FlowCallers lists what runs each flow, a subflow step or a hook: what deleting it would leave failing.
	FlowCallers(ts []flowi.FlowTarget) map[flowi.FlowTarget][]analysis.Caller
	// ImpactOfDraft is Impact for the request as it would be once the edited copy is saved.
	ImpactOfDraft(t flowi.RequestTarget, draft model.Request) (analysis.Report, diag.List, error)

	Secrets() ([]flowi.SecretInfo, error)
	// VaultState says whether the secrets vault is open and when it locks; it opens nothing and asks nothing.
	VaultState() flowi.VaultState
	// LockVault forgets the vault's key now.
	LockVault()
	// AutoLockVault locks the vault when vault.auto_lock says it was idle long enough, and says whether it did.
	AutoLockVault() bool
	SetSecret(env, name, value string) error
	// DeclareSecret adds name as a secret of the environment when it is not one, and stores its value.
	DeclareSecret(env, name, value string) error
	RevealSecret(env, name string) (string, error)
	DiscardSecret(env, name string) error
	UnsetSecret(env, name string) error

	Mount(dir string) (model.Manifest, error)
	// OpenBundle opens a run bundle file as a collection whose runs play the recording back. It lasts until
	// the app quits.
	OpenBundle(path string) error
	// OpenArazzo opens an Arazzo document (a file or URL) as a collection whose flows run against its own server.
	OpenArazzo(ctx context.Context, ref string) error
	// OpenExample copies the bundled example into a collection and starts a demo server for it to call, in this
	// process, on a free port; the "demo" environment holds that server's address. Asking again opens nothing new.
	OpenExample() error
	// AllowSecretHost adds host to the person's own list of hosts that may receive secrets (secrets.allowed_hosts).
	AllowSecretHost(host string) error
	// Coverage measures how much of the imported API descriptions the flows use ("" measures every collection).
	Coverage(collection model.ID) (analysis.Coverage, error)
	// ImpactAgainst says what a changed OpenAPI description would break; name picks a kept description ("" when
	// there is one).
	ImpactAgainst(collection model.ID, name string, spec []byte) (flowi.SpecImpact, error)
	// SpecNames are the OpenAPI descriptions a collection kept at import.
	SpecNames(collection model.ID) []string
	// DescriptionFiles are the API descriptions it kept and the linter reads (OpenAPI, Swagger, AsyncAPI, OpenRPC, .proto), relative to it.
	DescriptionFiles(collection model.ID) []string
	// DescriptionRequests says how many requests each kept OpenAPI or AsyncAPI description makes, by its file relative to
	// the collection; a description whose count is not known has no entry. RemoveDescription deletes one with its overlays.
	DescriptionRequests(collection model.ID) map[string]int
	RemoveDescription(collection model.ID, file string) error
	// ExportItems lists the API descriptions a collection can hand to others; ExportDescription returns the text of one.
	ExportItems(collection model.ID) ([]flowi.ExportItem, error)
	ExportDescription(collection model.ID, id string) ([]byte, error)
	// CollectionImpact reports, for each request of the collection something uses, whether what uses it still fits its contract.
	CollectionImpact(collection model.ID) ([]analysis.Report, error)
	// ReviewChanges compares a collection with the last git commit: what changed in the app's terms, who uses it, what it
	// breaks and which new text looks like a credential. changes.ErrNotRepository and changes.ErrGitUnavailable say there
	// is nothing to review. It reads git and writes nothing.
	ReviewChanges(ctx context.Context, collection model.ID) (changes.Report, error)
	// MoveValueToSecret moves one flagged value of a request into the vault and makes the request read it as {{secret.name}}.
	// It writes the request's file and the vault, and never stages or commits anything.
	MoveValueToSecret(m flowi.MoveToSecret) (flowi.SecretMoved, error)
	// SpecLintRules lists the spec linter's rules with the level the collection set; SetSpecLintRule changes one ("" for the default).
	SpecLintRules(collection model.ID) ([]flowi.SpecRule, error)
	SetSpecLintRule(collection model.ID, rule, level string) error
	// IgnoredProblems lists what the collection chose not to be told about; IgnoreProblem adds a choice and
	// StopIgnoringProblem takes one back.
	IgnoredProblems(collection model.ID) ([]flowi.IgnoreRule, error)
	IgnoreProblem(collection model.ID, rule flowi.IgnoreRule) error
	StopIgnoringProblem(collection model.ID, rule flowi.IgnoreRule) error
	// LinkDecisions lists what the collection's people decided about where a request's inputs come from; DecideLink
	// records one and ForgetLinkDecision takes it back.
	LinkDecisions(collection model.ID) ([]flowi.LinkDecision, error)
	DecideLink(collection model.ID, d flowi.LinkDecision) error
	ForgetLinkDecision(collection model.ID, d flowi.LinkDecision) error
	CheckAccess(ctx context.Context, t flowi.FlowTarget, o flowi.AccessOptions) (flowi.AccessReport, error)
	// LastAccess is the access check last run for the flow, kept in the data folder, if there is one.
	LastAccess(t flowi.FlowTarget) (flowi.SavedAccess, bool)
	CheckDrift(ctx context.Context, t flowi.FlowTarget, o flowi.DriftOptions) (flowi.DriftReport, error)
	// CheckRequestDrift sends one request for real, storing nothing, and compares its response with the stored
	// schema: the drift check for a request no flow calls.
	CheckRequestDrift(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (flowi.DriftReport, error)
	// AcceptDrift makes the stored schemas agree with the responses a drift report saw (requests: the paths to
	// accept, none for all) and returns what it changed in schemas that existed.
	AcceptDrift(rep flowi.DriftReport, requests []string) ([]flowi.SchemaChange, error)
	Unmount(id model.ID) error
	Relocate(id model.ID, dir string) error
	InitCollection(dir, name string) (model.Manifest, error)
	NewDraft(name string) (model.Manifest, error)
	Scratch() (model.Manifest, error)
	NewScratchRequest() (flowi.RequestTarget, error)
	IsDraft(id model.ID) bool
	SaveDraft(id model.ID, dir string) error
	// TrashDraft takes a draft collection and its data into the trash; RestoreFromTrash mounts it again.
	TrashDraft(id model.ID) (flowi.TrashedItem, error)
	PreviewImportSource(src flowi.ImportSource, collection model.ID) (flowi.ImportPlan, error)
	// ApplyImportReport writes a plan and says what it did with each file (written, replaced, kept).
	ApplyImportReport(p flowi.ImportPlan, o flowi.ApplyOptions) (flowi.ImportReport, error)

	// SaveFlow writes f. expect is the FlowSum from when the flow was loaded: when the file has changed since, the
	// save is refused with FLW-WRITE-005; "" saves over whatever is there.
	SaveFlow(t flowi.FlowTarget, f model.Flow, dropComments bool, expect string) error
	// FlowSum fingerprints the flow's file as it is on disk now, for SaveFlow's expect.
	FlowSum(t flowi.FlowTarget) (string, error)
	// SecretUses says which requests, flows and authentications write {{secret.name}}, by secret name. It reads the
	// collections' text, so call it off the UI goroutine.
	SecretUses() map[string][]flowi.SecretUse
	VariableReads(collection model.ID) ([]flowi.VariableRead, error)
	// DataFileTables lists the tables of the data files a request over files would read (blocking: it reads them).
	DataFileTables(ctx context.Context, collection model.ID, driver, server string) ([]dataset.TableInfo, error)
	// PreflightFlow lists what a run of the flow (the draft, when given) reads from env that env does not have.
	PreflightFlow(t flowi.FlowTarget, env string, draft *model.Flow) ([]flowi.Need, error)
	// AuthTokens lists the OAuth tokens the workspace holds, never the tokens themselves.
	AuthTokens() []flowi.AuthToken
	// TryFlowAuth runs the flow of a flow authentication of the collection (model.AuthFlow) and says what it would put on a
	// request, masked, sending nothing and keeping nothing. It makes the calls the flow makes, so call it off the UI goroutine.
	TryFlowAuth(ctx context.Context, collection model.ID, name, env string) (engine.FlowAuthTrial, error)
	// ForgetAuthToken drops the token with that id (or the start of it), so the next send signs in again.
	ForgetAuthToken(id string) error
	// FlowWrites lists the steps of the flow (the draft, when given) that change data, subflows included.
	FlowWrites(t flowi.FlowTarget, draft *model.Flow) ([]flowi.FlowWrite, error)
	// DraftFlowWrites is FlowWrites for a flow that has no file yet (the chain builder's draft).
	DraftFlowWrites(collection model.ID, draft model.Flow) ([]flowi.FlowWrite, error)
	// TryFlow runs a flow that has no file, for real, and leaves nothing of it behind: no flow, no saved run, no activity.
	TryFlow(ctx context.Context, collection model.ID, draft model.Flow, o flowi.RunOptions) (Running, error)
	NewFlow(collection model.ID, path string) (flowi.FlowTarget, error)
	// PreviewNewFlow shows f as NewFlow and SaveFlow would write it at path, with what validation says, writing nothing.
	PreviewNewFlow(collection model.ID, path string, f model.Flow) (flowi.FlowPreview, error)
	NewUntitledFlow(collection model.ID) (flowi.FlowTarget, error)
	NewFlowFromBlueprint(bp flowi.BlueprintTarget, collection model.ID, path string, values map[string]string) (flowi.FlowTarget, error)
	CreateBlueprint(flow flowi.FlowTarget, path, name string) (flowi.BlueprintTarget, error)
	DeleteBlueprint(t flowi.BlueprintTarget) error
	BlueprintSource(t flowi.BlueprintTarget) (string, error)
	CustomizeDefault(collection model.ID, kind, phase string) (flowi.BlueprintTarget, error)
	SaveBlueprintSource(t flowi.BlueprintTarget, text string) (diag.List, error)
	NewNamedAuth(collection model.ID, name, description string, auth model.Auth) (flowi.AuthTarget, error)
	SaveNamedAuth(t flowi.AuthTarget, a model.NamedAuth) error
	RenameNamedAuth(t flowi.AuthTarget, name string) error
	DeleteNamedAuth(t flowi.AuthTarget) error
	CreateHookBlueprint(collection model.ID, path, name, phase string, nodes []model.Node) (flowi.BlueprintTarget, error)
	FlowLayout(t flowi.FlowTarget) (model.Layout, diag.List, error)
	SaveFlowLayout(t flowi.FlowTarget, l model.Layout) error
	Completions(collection model.ID, f model.Flow, nodePath string) ([]flowi.Completion, error)
	// ResponseFields lists the body fields a request version is known to return (body.user.id).
	ResponseFields(t flowi.RequestTarget, version string) ([]flowi.Completion, error)
	// KeptNames lists the names other sends and runs keep for this request to read (extract and set steps with keep:).
	KeptNames(t flowi.RequestTarget) []flowi.KeptName
	// SavedValues lists the values kept so far that this request can read; ForgetSaved drops one and ClearSaved drops
	// a collection's (every one when the collection is empty).
	SavedValues(t flowi.RequestTarget) []flowi.SavedValue
	ForgetSaved(scope string, t flowi.RequestTarget, name string) bool
	ClearSaved(collection model.ID) int
	RunFlow(ctx context.Context, t flowi.FlowTarget, o flowi.RunOptions) (Running, error)

	ServeDefaults() flowi.ServeOptions
	// ForwardTargets lists the APIs the saved requests call in environment env, for the replayer's preview.
	ForwardTargets(env string) []flowi.ForwardTarget
	// RequestActivity and FlowActivity say where a request or flow came from and how its runs went, as this client
	// knows it (started on first look for what arrived with the files).
	RequestActivity(t flowi.RequestTarget) (flowi.Activity, error)
	FlowActivity(t flowi.FlowTarget) (flowi.Activity, error)
	Schedules() []model.Schedule
	AddSchedule(s model.Schedule) error
	SaveSchedule(old string, s model.Schedule) error
	RemoveSchedule(name string) error
	HasTriggerToken() (bool, error)
	NewTriggerToken() (string, error)
	Announcements(ctx context.Context, refresh bool) (announce.Result, error)
	Serve(ctx context.Context, o flowi.ServeOptions) (Serving, error)

	Watch(ctx context.Context) (<-chan flowi.Change, error)
	Reload(ch flowi.Change) (diag.List, error)
}

// Sending is a send in progress (engine.Send).
type Sending interface {
	Events() <-chan engine.Event
	Wait() engine.SendResult
}

// Running is a flow run in progress (engine.Run).
type Running interface {
	Events() <-chan engine.Event
	Wait() engine.RunResult
}

// Serving is a running `flowi serve` (flowi.Server).
type Serving interface {
	ReplayAddr() string
	TriggerAddr() string
	// Upcoming is when each enabled schedule fires next, soonest first.
	Upcoming() []scheduler.Upcoming
	Notes() []string
	Traffic() *replay.Log
	// Wait returns once the context given to Serve has ended and the
	// server has shut down.
	Wait() error
}
