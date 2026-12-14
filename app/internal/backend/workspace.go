// SPDX-License-Identifier: AGPL-3.0-or-later

// Package backend adapts the flowi-lib workspace to vm.Backend. Every call
// first checks that it is not on the UI goroutine (see uithread).
package backend

import (
	"context"
	"fmt"
	"os"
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
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/uithread"
	"github.com/githugt/flowi/app/internal/vm"
)

// Workspace is vm.Backend over an open flowi-lib workspace.
type Workspace struct {
	open  *Opening
	guard *uithread.Guard
}

// New wraps ws; guard checks every call.
func New(ws *flowi.Workspace, guard *uithread.Guard) *Workspace {
	return &Workspace{open: Opened(ws), guard: guard}
}

// NewOver wraps a workspace that is still being opened: a call waits for it, on the worker it runs on.
func NewOver(o *Opening, guard *uithread.Guard) *Workspace {
	return &Workspace{open: o, guard: guard}
}

// w is the workspace, waiting for it to be open.
func (b *Workspace) w() *flowi.Workspace { return b.open.Workspace() }

var _ vm.Backend = (*Workspace)(nil)

func (b *Workspace) Collections() []model.Collection {
	b.guard.Check("Collections")
	return b.w().Collections()
}

func (b *Workspace) Missing() []model.ID {
	b.guard.Check("Missing")
	return b.w().Missing()
}

// MountedPaths maps each mounted collection id to its path as written in
// workspace.yaml (missing ones included).
func (b *Workspace) MountedPaths() map[model.ID]string {
	b.guard.Check("MountedPaths")
	out := map[model.ID]string{}
	for _, m := range b.w().Model().Collections {
		out[m.ID] = m.Path
	}
	return out
}

func (b *Workspace) Validate() diag.List {
	b.guard.Check("Validate")
	return b.w().Validate()
}

func (b *Workspace) Settings(collection model.ID) settings.Resolved {
	b.guard.Check("Settings")
	return b.w().Settings(flowi.Scope{Collection: collection})
}

func (b *Workspace) SetUserSetting(key, raw string) error {
	b.guard.Check("SetSetting")
	return b.w().SetSetting(settings.LayerUser, key, raw)
}

func (b *Workspace) ResetUserSetting(key string) error {
	b.guard.Check("ResetSetting")
	return b.w().ResetSetting(settings.LayerUser, key)
}

// WorkspaceName is the open workspace's display name.
//
// It never waits (the tree view asks for it on the UI goroutine): until the workspace is open it is "".
func (b *Workspace) WorkspaceName() string {
	if ws := b.open.Peek(); ws != nil {
		return ws.Model().Name
	}
	return ""
}

func (b *Workspace) SaveRequest(t flowi.RequestTarget, r model.Request, dropComments bool) error {
	b.guard.Check("SaveRequest")
	return b.w().SaveRequest(t, r, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) StoreEdit(t flowi.RequestTarget, base, overlay string, v model.RequestVersion) error {
	b.guard.Check("StoreEdit")
	return b.w().StoreEditUnder(t, base, overlay, v, flowi.SaveOptions{}) // autosave never drops comments
}

func (b *Workspace) DiscardEdit(t flowi.RequestTarget) error {
	b.guard.Check("DiscardEdit")
	return b.w().DiscardEdit(t, flowi.SaveOptions{DropComments: true}) // clearing the slot is the user's explicit choice
}

func (b *Workspace) PreviewRequest(t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, includeSecrets bool) (engine.Preview, error) {
	b.guard.Check("PreviewRequest")
	return b.w().PreviewRequest(t, v, o, includeSecrets)
}

func (b *Workspace) MoveRequest(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("MoveRequest")
	return b.w().MoveRequest(t, to, path)
}

func (b *Workspace) SessionDir() string {
	b.guard.Check("SessionDir")
	if b.open.sessionDir != "" {
		return b.open.sessionDir // known without the workspace: the window's first calls do not wait for it
	}
	return b.w().SessionDir()
}

func (b *Workspace) DuplicateRequest(t flowi.RequestTarget, path string) (flowi.RequestTarget, error) {
	b.guard.Check("DuplicateRequest")
	return b.w().DuplicateRequest(t, path)
}

func (b *Workspace) DuplicateRequestTo(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("DuplicateRequestTo")
	return b.w().DuplicateRequestTo(t, to, path)
}

func (b *Workspace) DeleteRequest(t flowi.RequestTarget) error {
	b.guard.Check("DeleteRequest")
	return b.w().DeleteRequest(t)
}

// DeleteRequestToTrash and DeleteFlowToTrash take the item out of its collection into the trash, where
// RestoreFromTrash puts it back.
func (b *Workspace) DeleteRequestToTrash(t flowi.RequestTarget) (flowi.TrashedItem, error) {
	b.guard.Check("DeleteRequestToTrash")
	return b.w().DeleteRequestToTrash(t)
}

func (b *Workspace) DeleteFlowToTrash(t flowi.FlowTarget) (flowi.TrashedItem, error) {
	b.guard.Check("DeleteFlowToTrash")
	return b.w().DeleteFlowToTrash(t)
}

func (b *Workspace) MoveFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	b.guard.Check("MoveFlow")
	return b.w().MoveFlow(t, path)
}

func (b *Workspace) SetCollectionDetails(collection model.ID, name, description string, o flowi.SaveOptions) error {
	b.guard.Check("SetCollectionDetails")
	return b.w().SetCollectionDetails(collection, name, description, o)
}

func (b *Workspace) DuplicateFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	b.guard.Check("DuplicateFlow")
	return b.w().DuplicateFlow(t, path)
}

func (b *Workspace) DeleteFlow(t flowi.FlowTarget) error {
	b.guard.Check("DeleteFlow")
	return b.w().DeleteFlow(t)
}

func (b *Workspace) DeleteEnvironment(file string) error {
	b.guard.Check("DeleteEnvironment")
	return b.w().DeleteEnvironment(file)
}

func (b *Workspace) EnvironmentImpact(file string) (flowi.EnvImpact, error) {
	b.guard.Check("EnvironmentImpact")
	return b.w().EnvironmentImpact(file)
}

func (b *Workspace) ExportMermaid(t flowi.FlowTarget) (string, error) {
	b.guard.Check("ExportMermaid")
	return b.w().ExportMermaid(t)
}

func (b *Workspace) NewRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewRequest")
	return b.w().NewRequest(collection, path)
}

// NewAsyncRequest creates an async request of the given protocol.
func (b *Workspace) NewAsyncRequest(collection model.ID, path, protocol string) (flowi.RequestTarget, error) {
	b.guard.Check("NewAsyncRequest")
	return b.w().NewAsyncRequest(collection, path, protocol)
}

// NewGraphQLRequest creates a GraphQL request.
func (b *Workspace) NewGraphQLRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewGraphQLRequest")
	return b.w().NewGraphQLRequest(collection, path)
}

// NewGRPCRequest creates a gRPC request.
func (b *Workspace) NewGRPCRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	b.guard.Check("NewGRPCRequest")
	return b.w().NewGRPCRequest(collection, path)
}

// NewFileRequest creates a data file request of the given format.
func (b *Workspace) NewFileRequest(collection model.ID, path, format string) (flowi.RequestTarget, error) {
	b.guard.Check("NewFileRequest")
	return b.w().NewFileRequest(collection, path, format)
}

// NewDatasetRequest creates a dataset request of the given driver.
func (b *Workspace) NewDatasetRequest(collection model.ID, path, driver string) (flowi.RequestTarget, error) {
	b.guard.Check("NewDatasetRequest")
	return b.w().NewDatasetRequest(collection, path, driver)
}

// GenerateGRPCRequests creates a gRPC request for each method.
func (b *Workspace) GenerateGRPCRequests(collection model.ID, base model.GRPC, methods []grpcx.Method) (flowi.GeneratedGRPC, error) {
	b.guard.Check("GenerateGRPCRequests")
	return b.w().GenerateGRPCRequests(collection, base, methods)
}

// GRPCMethods lists the methods of the schema a gRPC version would use.
func (b *Workspace) GRPCMethods(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) ([]grpcx.Method, error) {
	b.guard.Check("GRPCMethods")
	return b.w().GRPCMethods(ctx, t, v, o)
}

// GraphQLSchema asks the server of a GraphQL version for its schema.
func (b *Workspace) GraphQLSchema(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (graphqlx.Schema, error) {
	b.guard.Check("GraphQLSchema")
	return b.w().GraphQLSchema(ctx, t, v, o)
}

// OpenConnection connects a message version and keeps it open.
func (b *Workspace) OpenConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (*engine.Kept, error) {
	b.guard.Check("OpenConnection")
	return b.w().OpenConnection(ctx, t, v, o)
}

// TestConnection tests the connection of a version of any kind of request.
func (b *Workspace) TestConnection(ctx context.Context, t flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions) (engine.Probe, error) {
	b.guard.Check("TestConnection")
	return b.w().TestConnection(ctx, t, v, o)
}

func (b *Workspace) SeedRequestHooks(t flowi.RequestTarget) error {
	b.guard.Check("SeedRequestHooks")
	return b.w().SeedRequestHooks(t)
}

func (b *Workspace) SaveEnvironment(e model.Environment, dropComments bool) error {
	b.guard.Check("SaveEnvironment")
	return b.w().SaveEnvironment(e, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) SetEnvironmentGroups(files []string, groups []string, dropComments bool) error {
	b.guard.Check("SetEnvironmentGroups")
	return b.w().SetEnvironmentGroups(files, groups, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) SetEnvironmentColour(files []string, colour string, dropComments bool) error {
	b.guard.Check("SetEnvironmentColour")
	return b.w().SetEnvironmentColour(files, colour, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) EnvironmentGroups() []string {
	b.guard.Check("EnvironmentGroups")
	return b.w().EnvironmentGroups()
}

func (b *Workspace) AddEnvironmentGroup(name string) error {
	b.guard.Check("AddEnvironmentGroup")
	return b.w().AddEnvironmentGroup(name)
}

func (b *Workspace) RenameEnvironmentGroup(from, to string, dropComments bool) error {
	b.guard.Check("RenameEnvironmentGroup")
	return b.w().RenameEnvironmentGroup(from, to, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) DeleteEnvironmentGroup(name string, dropComments bool) error {
	b.guard.Check("DeleteEnvironmentGroup")
	return b.w().DeleteEnvironmentGroup(name, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) ShareEnvironment(collection model.ID, name string, overwrite bool) (string, bool, []string, error) {
	b.guard.Check("ShareEnvironment")
	return b.w().ShareEnvironment(collection, name, overwrite)
}

func (b *Workspace) CollectionEnvironments(collection model.ID) ([]model.Environment, diag.List, error) {
	b.guard.Check("CollectionEnvironments")
	return b.w().CollectionEnvironments(collection)
}

func (b *Workspace) Send(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (vm.Sending, error) {
	b.guard.Check("SendRequest")
	s, err := b.w().SendRequest(ctx, t, o)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (b *Workspace) ExampleTaken(rec engine.Record, name string) (bool, error) {
	b.guard.Check("ExampleTaken")
	return b.w().ExampleTaken(rec, name)
}

func (b *Workspace) PinExample(rec engine.Record, name string) (string, error) {
	b.guard.Check("PinExample")
	return b.w().PinExample(rec, name)
}

// Overlays lists the flowi overlays of a collection.
func (b *Workspace) Overlays(collection model.ID) ([]model.Overlay, error) {
	b.guard.Check("Overlays")
	return b.w().Overlays(collection)
}

// ApplyOverlay lays a flowi overlay over a version, as a send would.
func (b *Workspace) ApplyOverlay(t flowi.RequestTarget, name string, v model.RequestVersion) (model.RequestVersion, []flowioverlay.Problem, error) {
	b.guard.Check("ApplyOverlay")
	return b.w().ApplyOverlay(t, name, v)
}

// DiffForOverlay works out what saving an edit as an overlay would store.
func (b *Workspace) DiffForOverlay(t flowi.RequestTarget, base string, edited model.RequestVersion) (flowi.OverlayDiff, error) {
	b.guard.Check("DiffForOverlay")
	return b.w().DiffForOverlay(t, base, edited)
}

// SaveAsOverlay stores an edit as a flowi overlay.
func (b *Workspace) SaveAsOverlay(t flowi.RequestTarget, in flowi.SaveOverlayInput, dropComments bool) error {
	b.guard.Check("SaveAsOverlay")
	return b.w().SaveAsOverlay(t, in, flowi.SaveOptions{DropComments: dropComments})
}

// DeleteOverlay removes a flowi overlay's file.
func (b *Workspace) DeleteOverlay(collection model.ID, name string) error {
	b.guard.Check("DeleteOverlay")
	return b.w().DeleteOverlay(collection, name)
}

// OverlayText reads a flowi overlay's file.
func (b *Workspace) OverlayText(collection model.ID, name string) (string, error) {
	b.guard.Check("OverlayText")
	return b.w().OverlayText(collection, name)
}

// ExportOverlayAsSpec writes a flowi overlay as OpenAPI Overlays for the specs the collection keeps.
func (b *Workspace) ExportOverlayAsSpec(collection model.ID, name string) (flowi.OverlayExport, error) {
	b.guard.Check("ExportOverlayAsSpec")
	return b.w().ExportOverlayAsSpec(collection, name)
}

// WriteOverlayText saves text as the flowi overlay name.
func (b *Workspace) WriteOverlayText(collection model.ID, name, text string) error {
	b.guard.Check("WriteOverlayText")
	return b.w().WriteOverlayText(collection, name, text)
}

func (b *Workspace) ClearCookies(collection string) error {
	b.guard.Check("ClearCookies")
	return b.w().ClearCookies(collection)
}

func (b *Workspace) Cookies(collection string) ([]flowi.CookieInfo, error) {
	b.guard.Check("Cookies")
	return b.w().Cookies(collection)
}

func (b *Workspace) DeleteCookie(collection, key string) error {
	b.guard.Check("DeleteCookie")
	return b.w().DeleteCookie(collection, key)
}

func (b *Workspace) Schedules() []model.Schedule {
	b.guard.Check("Schedules")
	return b.w().Schedules()
}

func (b *Workspace) AddSchedule(s model.Schedule) error {
	b.guard.Check("AddSchedule")
	return b.w().AddSchedule(s)
}

func (b *Workspace) SaveSchedule(old string, s model.Schedule) error {
	b.guard.Check("SaveSchedule")
	return b.w().SaveSchedule(old, s)
}

func (b *Workspace) RemoveSchedule(name string) error {
	b.guard.Check("RemoveSchedule")
	return b.w().RemoveSchedule(name)
}

func (b *Workspace) HasTriggerToken() (bool, error) {
	b.guard.Check("HasTriggerToken")
	return b.w().HasTriggerToken()
}

func (b *Workspace) NewTriggerToken() (string, error) {
	b.guard.Check("NewTriggerToken")
	return b.w().NewTriggerToken()
}

// CustomizeDefault gives a collection its own copy of a built-in default blueprint.
func (b *Workspace) CustomizeDefault(collection model.ID, kind, phase string) (flowi.BlueprintTarget, error) {
	b.guard.Check("CustomizeDefault")
	return b.w().CustomizeDefault(collection, kind, phase)
}

// BlueprintSource is the text of a blueprint, for an editor.
func (b *Workspace) BlueprintSource(t flowi.BlueprintTarget) (string, error) {
	b.guard.Check("BlueprintSource")
	return b.w().BlueprintSource(t)
}

// SaveBlueprintSource writes the edited text of a blueprint, or returns its problems.
func (b *Workspace) SaveBlueprintSource(t flowi.BlueprintTarget, text string) (diag.List, error) {
	b.guard.Check("SaveBlueprintSource")
	return b.w().SaveBlueprintSource(t, text)
}

func (b *Workspace) NewNamedAuth(collection model.ID, name, description string, auth model.Auth) (flowi.AuthTarget, error) {
	b.guard.Check("NewNamedAuth")
	return b.w().NewNamedAuth(collection, name, description, auth)
}

// SaveNamedAuth writes a named authentication. The app's form holds every
// field of the file, so comments in it are dropped rather than asked about.
func (b *Workspace) SaveNamedAuth(t flowi.AuthTarget, a model.NamedAuth) error {
	b.guard.Check("SaveNamedAuth")
	return b.w().SaveNamedAuth(t, a, flowi.SaveOptions{DropComments: true})
}

// RenameNamedAuth gives a named authentication another name; the requests that use it follow. The app's screen has
// said so, so a request file with comments is rewritten.
func (b *Workspace) RenameNamedAuth(t flowi.AuthTarget, name string) error {
	b.guard.Check("RenameNamedAuth")
	return b.w().RenameNamedAuth(t, name, flowi.SaveOptions{DropComments: true})
}

func (b *Workspace) DeleteNamedAuth(t flowi.AuthTarget) error {
	b.guard.Check("DeleteNamedAuth")
	return b.w().DeleteNamedAuth(t)
}

func (b *Workspace) DeleteBlueprint(t flowi.BlueprintTarget) error {
	b.guard.Check("DeleteBlueprint")
	return b.w().DeleteBlueprint(t)
}

func (b *Workspace) ExportArazzo(t flowi.FlowTarget) ([]byte, diag.List, error) {
	b.guard.Check("ExportArazzo")
	return b.w().ExportArazzo(t)
}

func (b *Workspace) FlowSource(t flowi.FlowTarget, f model.Flow) (flowi.FlowText, error) {
	b.guard.Check("FlowSource")
	return b.w().FlowSource(t, f)
}

func (b *Workspace) CheckFlowDraft(t flowi.FlowTarget, f model.Flow) diag.List {
	b.guard.Check("CheckFlowDraft")
	return b.w().CheckFlowDraft(t, f)
}

// ParseFlowSnippet reads copied steps, which may name their requests by path alone.
func (b *Workspace) ParseFlowSnippet(t flowi.FlowTarget, text string) (model.Flow, diag.List, error) {
	b.guard.Check("ParseFlowSnippet")
	return b.w().ParseFlowSnippet(t, text)
}

func (b *Workspace) ParseFlowSource(t flowi.FlowTarget, text string) (model.Flow, diag.List, error) {
	b.guard.Check("ParseFlowSource")
	return b.w().ParseFlowSource(t, text)
}

func (b *Workspace) Impact(t flowi.RequestTarget, version string) (analysis.Report, diag.List, error) {
	b.guard.Check("Impact")
	return b.w().Impact(t, version)
}

func (b *Workspace) Secrets() ([]flowi.SecretInfo, error) {
	b.guard.Check("Secrets")
	return b.w().Secrets()
}

func (b *Workspace) VaultState() flowi.VaultState {
	b.guard.Check("VaultState")
	return b.w().VaultState()
}

func (b *Workspace) LockVault() {
	b.guard.Check("LockVault")
	b.w().LockVault()
}

func (b *Workspace) AutoLockVault() bool {
	b.guard.Check("AutoLockVault")
	return b.w().AutoLockVault()
}

func (b *Workspace) DeclareSecret(env, name, value string) error {
	b.guard.Check("DeclareSecret")
	return b.w().DeclareSecret(env, name, value)
}

func (b *Workspace) LintSpecs(collection model.ID) (diag.List, error) {
	b.guard.Check("LintSpecs")
	return b.w().LintSpecs(collection)
}

func (b *Workspace) Callers(ts []flowi.RequestTarget) map[flowi.RequestTarget][]analysis.Caller {
	b.guard.Check("Callers")
	return b.w().Callers(ts)
}

func (b *Workspace) FlowCallers(ts []flowi.FlowTarget) map[flowi.FlowTarget][]analysis.Caller {
	b.guard.Check("FlowCallers")
	return b.w().FlowCallers(ts)
}

func (b *Workspace) ImpactOfDraft(t flowi.RequestTarget, draft model.Request) (analysis.Report, diag.List, error) {
	b.guard.Check("ImpactOfDraft")
	return b.w().ImpactOfDraft(t, draft)
}

func (b *Workspace) SetSecret(env, name, value string) error {
	b.guard.Check("SetSecret")
	return b.w().SetSecret(env, name, value)
}

func (b *Workspace) RevealSecret(env, name string) (string, error) {
	b.guard.Check("RevealSecret")
	return b.w().RevealSecret(env, name)
}

func (b *Workspace) DiscardSecret(env, name string) error {
	b.guard.Check("DiscardSecret")
	return b.w().DiscardSecret(env, name)
}

func (b *Workspace) UnsetSecret(env, name string) error {
	b.guard.Check("UnsetSecret")
	return b.w().UnsetSecret(env, name)
}

func (b *Workspace) Mount(dir string) (model.Manifest, error) {
	b.guard.Check("Mount")
	return b.w().Mount(dir)
}

// OpenArazzo opens an Arazzo document as a collection of flows that lasts until the app quits.
func (b *Workspace) OpenArazzo(ctx context.Context, ref string) error {
	b.guard.Check("OpenArazzo")
	_, err := b.w().KeepArazzo(ctx, ref)
	return err
}

// OpenExample opens the bundled example collection with its own demo server, until the app quits.
func (b *Workspace) OpenExample() error {
	b.guard.Check("OpenExample")
	_, err := b.w().OpenExample()
	return err
}

// AllowSecretHost lets secrets be sent to host, in the person's own settings.
func (b *Workspace) AllowSecretHost(host string) error {
	b.guard.Check("AllowSecretHost")
	_, err := b.w().AllowSecretHost(host)
	return err
}

func (b *Workspace) Coverage(collection model.ID) (analysis.Coverage, error) {
	b.guard.Check("Coverage")
	cov, _, err := b.w().Coverage(collection)
	return cov, err
}

func (b *Workspace) ImpactAgainst(collection model.ID, name string, spec []byte) (flowi.SpecImpact, error) {
	b.guard.Check("ImpactAgainst")
	res, _, err := b.w().ImpactAgainst(collection, name, spec)
	return res, err
}

func (b *Workspace) SpecLintRules(collection model.ID) ([]flowi.SpecRule, error) {
	b.guard.Check("SpecLintRules")
	return b.w().SpecLintRules(collection)
}

func (b *Workspace) SetSpecLintRule(collection model.ID, rule, level string) error {
	b.guard.Check("SetSpecLintRule")
	return b.w().SetSpecLintRule(collection, rule, level)
}

func (b *Workspace) IgnoredProblems(collection model.ID) ([]flowi.IgnoreRule, error) {
	b.guard.Check("IgnoredProblems")
	return b.w().IgnoredProblems(collection)
}

func (b *Workspace) IgnoreProblem(collection model.ID, rule flowi.IgnoreRule) error {
	b.guard.Check("IgnoreProblem")
	return b.w().IgnoreProblem(collection, rule)
}

func (b *Workspace) LinkDecisions(collection model.ID) ([]flowi.LinkDecision, error) {
	b.guard.Check("LinkDecisions")
	return b.w().LinkDecisions(collection)
}

func (b *Workspace) DecideLink(collection model.ID, d flowi.LinkDecision) error {
	b.guard.Check("DecideLink")
	return b.w().DecideLink(collection, d)
}

func (b *Workspace) ForgetLinkDecision(collection model.ID, d flowi.LinkDecision) error {
	b.guard.Check("ForgetLinkDecision")
	return b.w().ForgetLinkDecision(collection, d)
}

func (b *Workspace) StopIgnoringProblem(collection model.ID, rule flowi.IgnoreRule) error {
	b.guard.Check("StopIgnoringProblem")
	return b.w().StopIgnoringProblem(collection, rule)
}

func (b *Workspace) SpecNames(collection model.ID) []string {
	b.guard.Check("SpecNames")
	specs, err := b.w().KeptSpecs(collection)
	if err != nil {
		return nil
	}
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.Name
	}
	return out
}

func (b *Workspace) DescriptionFiles(collection model.ID) []string {
	b.guard.Check("DescriptionFiles")
	files, _ := b.w().DescriptionFiles(collection)
	return files
}

func (b *Workspace) DescriptionRequests(collection model.ID) map[string]int {
	b.guard.Check("DescriptionRequests")
	counts, _ := b.w().DescriptionRequests(collection)
	return counts
}

func (b *Workspace) RemoveDescription(collection model.ID, file string) error {
	b.guard.Check("RemoveDescription")
	return b.w().RemoveDescription(collection, file)
}

func (b *Workspace) ExportItems(collection model.ID) ([]flowi.ExportItem, error) {
	b.guard.Check("ExportItems")
	return b.w().ExportItems(collection)
}

func (b *Workspace) ExportDescription(collection model.ID, id string) ([]byte, error) {
	b.guard.Check("ExportDescription")
	return b.w().ExportDescription(collection, id)
}

func (b *Workspace) CollectionImpact(collection model.ID) ([]analysis.Report, error) {
	b.guard.Check("CollectionImpact")
	return b.w().CollectionImpact(collection)
}

func (b *Workspace) ReviewChanges(ctx context.Context, collection model.ID) (changes.Report, error) {
	b.guard.Check("ReviewChanges")
	return b.w().ReviewChanges(ctx, collection)
}

func (b *Workspace) MoveValueToSecret(m flowi.MoveToSecret) (flowi.SecretMoved, error) {
	b.guard.Check("MoveValueToSecret")
	return b.w().MoveValueToSecret(m)
}

func (b *Workspace) LastAccess(t flowi.FlowTarget) (flowi.SavedAccess, bool) {
	b.guard.Check("LastAccess")
	return b.w().LastAccess(t)
}

func (b *Workspace) CheckAccess(ctx context.Context, t flowi.FlowTarget, o flowi.AccessOptions) (flowi.AccessReport, error) {
	b.guard.Check("CheckAccess")
	return b.w().CheckAccess(ctx, t, o)
}

func (b *Workspace) AcceptDrift(rep flowi.DriftReport, requests []string) ([]flowi.SchemaChange, error) {
	b.guard.Check("AcceptDrift")
	return b.w().AcceptDrift(rep, requests)
}

func (b *Workspace) CheckDrift(ctx context.Context, t flowi.FlowTarget, o flowi.DriftOptions) (flowi.DriftReport, error) {
	b.guard.Check("CheckDrift")
	return b.w().CheckDrift(ctx, t, o)
}

func (b *Workspace) CheckRequestDrift(ctx context.Context, t flowi.RequestTarget, o flowi.SendOptions) (flowi.DriftReport, error) {
	b.guard.Check("CheckRequestDrift")
	return b.w().CheckRequestDrift(ctx, t, o)
}

// OpenBundle reads the run bundle at path and keeps it open as a collection of replays.
func (b *Workspace) OpenBundle(path string) error {
	b.guard.Check("OpenBundle")
	data, err := os.ReadFile(path) //nolint:gosec // the person chose the file in the window
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	_, err = b.w().KeepBundle(data)
	return err
}

func (b *Workspace) Unmount(id model.ID) error {
	b.guard.Check("Unmount")
	return b.w().Unmount(id)
}

func (b *Workspace) Relocate(id model.ID, dir string) error {
	b.guard.Check("Relocate")
	return b.w().Relocate(id, dir)
}

func (b *Workspace) InitCollection(dir, name string) (model.Manifest, error) {
	b.guard.Check("InitCollection")
	return b.w().InitCollection(dir, name, true)
}

func (b *Workspace) NewDraft(name string) (model.Manifest, error) {
	b.guard.Check("NewDraft")
	return b.w().NewDraft(name)
}

func (b *Workspace) Scratch() (model.Manifest, error) {
	b.guard.Check("Scratch")
	return b.w().Scratch()
}

func (b *Workspace) NewScratchRequest() (flowi.RequestTarget, error) {
	b.guard.Check("NewScratchRequest")
	return b.w().NewScratchRequest()
}

func (b *Workspace) IsDraft(id model.ID) bool {
	b.guard.Check("IsDraft")
	return b.w().IsDraft(id)
}

func (b *Workspace) SaveDraft(id model.ID, dir string) error {
	b.guard.Check("SaveDraft")
	return b.w().SaveDraft(id, dir)
}

func (b *Workspace) TrashDraft(id model.ID) (flowi.TrashedItem, error) {
	b.guard.Check("TrashDraft")
	return b.w().TrashDraft(id)
}

func (b *Workspace) PreviewImportSource(src flowi.ImportSource, collection model.ID) (flowi.ImportPlan, error) {
	b.guard.Check("PreviewImportSource")
	return b.w().PreviewImportSource(src, collection)
}

func (b *Workspace) ApplyImport(p flowi.ImportPlan, o flowi.ApplyOptions) error {
	b.guard.Check("ApplyImport")
	return b.w().ApplyImport(p, o)
}

func (b *Workspace) ApplyImportReport(p flowi.ImportPlan, o flowi.ApplyOptions) (flowi.ImportReport, error) {
	b.guard.Check("ApplyImportReport")
	return b.w().ApplyImportReport(p, o)
}

// FlowSum fingerprints the flow's file as it is on disk now.
func (b *Workspace) FlowSum(t flowi.FlowTarget) (string, error) {
	b.guard.Check("FlowSum")
	return b.w().FlowSum(t)
}

// VariableReads lists what a collection's files read from the environment, its variables and the secrets.
func (b *Workspace) VariableReads(collection model.ID) ([]flowi.VariableRead, error) {
	b.guard.Check("VariableReads")
	return b.w().VariableReads(collection)
}

func (b *Workspace) SecretUses() map[string][]flowi.SecretUse {
	b.guard.Check("SecretUses")
	return b.w().SecretUses()
}

func (b *Workspace) DataFileTables(ctx context.Context, collection model.ID, driver, server string) ([]dataset.TableInfo, error) {
	b.guard.Check("DataFileTables")
	return b.w().DataFileTables(ctx, collection, driver, server)
}

func (b *Workspace) PreflightFlow(t flowi.FlowTarget, env string, draft *model.Flow) ([]flowi.Need, error) {
	b.guard.Check("PreflightFlow")
	return b.w().PreflightFlow(t, env, draft)
}

func (b *Workspace) AuthTokens() []flowi.AuthToken {
	b.guard.Check("AuthTokens")
	return b.w().AuthTokens()
}

// TryFlowAuth runs a flow authentication's flow to show what it would send.
func (b *Workspace) TryFlowAuth(ctx context.Context, collection model.ID, name, env string) (engine.FlowAuthTrial, error) {
	b.guard.Check("TryFlowAuth")
	return b.w().TryFlowAuth(ctx, collection, name, env)
}

func (b *Workspace) ForgetAuthToken(id string) error {
	b.guard.Check("ForgetAuthToken")
	return b.w().ForgetAuthToken(id)
}

func (b *Workspace) FlowWrites(t flowi.FlowTarget, draft *model.Flow) ([]flowi.FlowWrite, error) {
	b.guard.Check("FlowWrites")
	return b.w().FlowWrites(t, draft)
}

func (b *Workspace) DraftFlowWrites(collection model.ID, draft model.Flow) ([]flowi.FlowWrite, error) {
	b.guard.Check("DraftFlowWrites")
	return b.w().DraftFlowWrites(collection, draft)
}

func (b *Workspace) TryFlow(ctx context.Context, collection model.ID, draft model.Flow, o flowi.RunOptions) (vm.Running, error) {
	b.guard.Check("TryFlow")
	r, err := b.w().TryFlow(ctx, collection, draft, o)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (b *Workspace) SaveFlow(t flowi.FlowTarget, f model.Flow, dropComments bool, expect string) error {
	b.guard.Check("SaveFlow")
	return b.w().SaveFlow(t, f, flowi.SaveOptions{DropComments: dropComments, Expect: expect})
}

func (b *Workspace) NewEnvironment(name string) (string, error) {
	b.guard.Check("NewEnvironment")
	return b.w().NewEnvironment(name)
}

func (b *Workspace) FlowRunDetail(t flowi.FlowTarget, id string) (flowi.RunDetail, error) {
	b.guard.Check("FlowRunDetail")
	return b.w().FlowRunDetail(t, id)
}

func (b *Workspace) FlowRunSteps(t flowi.FlowTarget, id string) (flowi.RunSteps, error) {
	b.guard.Check("FlowRunSteps")
	return b.w().FlowRunSteps(t, id)
}

func (b *Workspace) DeleteFlowRun(t flowi.FlowTarget, id string) error {
	b.guard.Check("DeleteFlowRun")
	return b.w().DeleteFlowRun(t, id)
}

func (b *Workspace) ClearFlowRuns(t flowi.FlowTarget) (int, error) {
	b.guard.Check("ClearFlowRuns")
	return b.w().ClearFlowRuns(t)
}

func (b *Workspace) FlowRuns(t flowi.FlowTarget, limit int) []flowi.RunSummary {
	b.guard.Check("FlowRuns")
	return b.w().FlowRuns(t, limit)
}

func (b *Workspace) TrashStaleDrafts(olderThan time.Duration, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error) {
	b.guard.Check("TrashStaleDrafts")
	return b.w().TrashStaleDrafts(olderThan, open)
}

func (b *Workspace) ListTrash() ([]flowi.TrashedItem, error) {
	b.guard.Check("ListTrash")
	return b.w().ListTrash()
}

func (b *Workspace) RestoreFromTrash(id string) (string, error) {
	b.guard.Check("RestoreFromTrash")
	return b.w().RestoreFromTrash(id)
}

func (b *Workspace) DeleteFromTrash(id string) error {
	b.guard.Check("DeleteFromTrash")
	return b.w().DeleteFromTrash(id)
}

func (b *Workspace) TrashExcessDrafts(limit int, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error) {
	b.guard.Check("TrashExcessDrafts")
	return b.w().TrashExcessDrafts(limit, open)
}

func (b *Workspace) PurgeTrashOlderThan(age time.Duration) (int, error) {
	b.guard.Check("PurgeTrashOlderThan")
	return b.w().PurgeTrashOlderThan(age)
}

func (b *Workspace) EmptyTrash() error {
	b.guard.Check("EmptyTrash")
	return b.w().EmptyTrash()
}

func (b *Workspace) StoredResponses(t flowi.RequestTarget) ([]flowi.StoredResponse, error) {
	b.guard.Check("StoredResponses")
	return b.w().StoredResponses(t)
}

func (b *Workspace) DeleteStoredResponse(t flowi.RequestTarget, kind, version, name string) error {
	b.guard.Check("DeleteStoredResponse")
	return b.w().DeleteStoredResponse(t, kind, version, name)
}

func (b *Workspace) StoredRecord(t flowi.RequestTarget, version, name string) (engine.Record, error) {
	b.guard.Check("StoredRecord")
	return b.w().StoredRecord(t, version, name)
}

func (b *Workspace) LastResponse(t flowi.RequestTarget, version string) (engine.Record, bool) {
	b.guard.Check("LastResponse")
	return b.w().LastResponse(t, version)
}

// SetRequestLabels sets the tags and status of a request.
func (b *Workspace) SetRequestLabels(t flowi.RequestTarget, tags []string, status string, dropComments bool) error {
	b.guard.Check("SetRequestLabels")
	return b.w().SetRequestLabels(t, tags, status, flowi.SaveOptions{DropComments: dropComments})
}

// SetFlowLabels sets the tags and status of a flow.
func (b *Workspace) SetFlowLabels(t flowi.FlowTarget, tags []string, status string, dropComments bool) error {
	b.guard.Check("SetFlowLabels")
	return b.w().SetFlowLabels(t, tags, status, flowi.SaveOptions{DropComments: dropComments})
}

// SetFolderLabels sets the tags and status of a folder.
func (b *Workspace) SetFolderLabels(collection model.ID, tree, dir string, tags []string, status string, dropComments bool) error {
	b.guard.Check("SetFolderLabels")
	return b.w().SetFolderLabels(collection, tree, dir, tags, status, flowi.SaveOptions{DropComments: dropComments})
}

// SaveStatuses replaces the statuses a collection adds to the defaults.
func (b *Workspace) SaveStatuses(collection model.ID, statuses []model.Status, dropComments bool) error {
	b.guard.Check("SaveStatuses")
	return b.w().SaveStatuses(collection, statuses, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) SetFolderOrder(collection model.ID, tree, dir string, order []string, dropComments bool) error {
	b.guard.Check("SetFolderOrder")
	return b.w().SetFolderOrder(collection, tree, dir, order, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) NewFolder(collection model.ID, tree, path string) error {
	b.guard.Check("NewFolder")
	return b.w().NewFolder(collection, tree, path)
}

func (b *Workspace) MoveFolder(collection model.ID, tree, from, to string) error {
	b.guard.Check("MoveFolder")
	return b.w().MoveFolder(collection, tree, from, to)
}

func (b *Workspace) DeleteFolderToTrash(collection model.ID, tree, path string) (flowi.TrashedItem, error) {
	b.guard.Check("DeleteFolderToTrash")
	return b.w().DeleteFolderToTrash(collection, tree, path)
}

func (b *Workspace) StoredRecords(collection model.ID) ([]engine.Record, error) {
	b.guard.Check("StoredRecords")
	return b.w().StoredRecords(collection)
}

func (b *Workspace) ListSchemas(t flowi.RequestTarget, version string) []flowi.SchemaPart {
	b.guard.Check("ListSchemas")
	return b.w().ListSchemas(t, version)
}

func (b *Workspace) SchemaFor(t flowi.RequestTarget, version string, part flowi.SchemaPart) (schemainfer.Schema, flowi.SchemaSource, bool) {
	b.guard.Check("SchemaFor")
	return b.w().SchemaFor(t, version, part)
}

func (b *Workspace) DeleteSchema(t flowi.RequestTarget, version string, part flowi.SchemaPart) error {
	b.guard.Check("DeleteSchema")
	return b.w().DeleteSchema(t, version, part)
}

func (b *Workspace) FlowCompatibility(t flowi.FlowTarget) diag.List {
	b.guard.Check("FlowCompatibility")
	return b.w().FlowCompatibility(t)
}

func (b *Workspace) Environments() []model.Environment {
	b.guard.Check("Environments")
	return b.w().Environments()
}

func (b *Workspace) NewUntitledFlow(collection model.ID) (flowi.FlowTarget, error) {
	b.guard.Check("NewUntitledFlow")
	return b.w().NewUntitledFlow(collection)
}

func (b *Workspace) NewFlow(collection model.ID, path string) (flowi.FlowTarget, error) {
	b.guard.Check("NewFlow")
	return b.w().NewFlow(collection, path)
}

func (b *Workspace) PreviewNewFlow(collection model.ID, path string, f model.Flow) (flowi.FlowPreview, error) {
	b.guard.Check("PreviewNewFlow")
	return b.w().PreviewNewFlow(collection, path, f)
}

func (b *Workspace) NewFlowFromBlueprint(bp flowi.BlueprintTarget, collection model.ID, path string, values map[string]string) (flowi.FlowTarget, error) {
	b.guard.Check("NewFlowFromBlueprint")
	return b.w().NewFlowFromBlueprint(bp, collection, path, values)
}

func (b *Workspace) CreateHookBlueprint(collection model.ID, path, name, phase string, nodes []model.Node) (flowi.BlueprintTarget, error) {
	b.guard.Check("CreateHookBlueprint")
	return b.w().CreateHookBlueprint(collection, path, name, phase, nodes)
}

func (b *Workspace) CreateBlueprint(flow flowi.FlowTarget, path, name string) (flowi.BlueprintTarget, error) {
	b.guard.Check("CreateBlueprint")
	return b.w().CreateBlueprint(flow, path, name)
}

func (b *Workspace) FlowLayout(t flowi.FlowTarget) (model.Layout, diag.List, error) {
	b.guard.Check("FlowLayout")
	return b.w().FlowLayout(t)
}

func (b *Workspace) SaveFlowLayout(t flowi.FlowTarget, l model.Layout) error {
	b.guard.Check("SaveFlowLayout")
	return b.w().SaveFlowLayout(t, l)
}

func (b *Workspace) ResponseFields(t flowi.RequestTarget, version string) ([]flowi.Completion, error) {
	b.guard.Check("ResponseFields")
	return b.w().ResponseFields(t, version)
}

func (b *Workspace) Completions(collection model.ID, f model.Flow, nodePath string) ([]flowi.Completion, error) {
	b.guard.Check("Completions")
	return b.w().CompletionsIn(collection, f, nodePath)
}

func (b *Workspace) KeptNames(t flowi.RequestTarget) []flowi.KeptName {
	b.guard.Check("KeptNames")
	return b.w().KeptNames(t)
}

func (b *Workspace) SavedValues(t flowi.RequestTarget) []flowi.SavedValue {
	b.guard.Check("SavedValues")
	return b.w().SavedValues(t)
}

func (b *Workspace) ForgetSaved(scope string, t flowi.RequestTarget, name string) bool {
	b.guard.Check("ForgetSaved")
	return b.w().ForgetSaved(scope, t, name)
}

func (b *Workspace) ClearSaved(collection model.ID) int {
	b.guard.Check("ClearSaved")
	return b.w().ClearSaved(collection)
}

func (b *Workspace) RunFlow(ctx context.Context, t flowi.FlowTarget, o flowi.RunOptions) (vm.Running, error) {
	b.guard.Check("RunFlow")
	r, err := b.w().RunFlow(ctx, t, o)
	if err != nil {
		return nil, err
	}
	return r, nil
}

// RequestActivity is where request t came from and how its sends went.
func (b *Workspace) RequestActivity(t flowi.RequestTarget) (flowi.Activity, error) {
	b.guard.Check("RequestActivity")
	return b.w().RequestActivity(t)
}

// FlowActivity is where flow t came from and how its runs went.
func (b *Workspace) FlowActivity(t flowi.FlowTarget) (flowi.Activity, error) {
	b.guard.Check("FlowActivity")
	return b.w().FlowActivity(t)
}

// ForwardTargets lists the APIs the saved requests call in environment env.
func (b *Workspace) ForwardTargets(env string) []flowi.ForwardTarget {
	b.guard.Check("ForwardTargets")
	return b.w().ForwardTargets(env)
}

// ServeDefaults returns the serve options the settings call for.
func (b *Workspace) ServeDefaults() flowi.ServeOptions {
	b.guard.Check("ServeDefaults")
	return b.w().ServeDefaults()
}

func (b *Workspace) Announcements(ctx context.Context, refresh bool) (announce.Result, error) {
	b.guard.Check("Announcements")
	return b.w().Announcements(ctx, refresh)
}

func (b *Workspace) Serve(ctx context.Context, o flowi.ServeOptions) (vm.Serving, error) {
	b.guard.Check("Serve")
	s, err := b.w().Serve(ctx, o)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (b *Workspace) Watch(ctx context.Context) (<-chan flowi.Change, error) {
	b.guard.Check("Watch")
	return b.w().Watch(ctx)
}

func (b *Workspace) Reload(ch flowi.Change) (diag.List, error) {
	b.guard.Check("Reload")
	return b.w().Reload(ch)
}

func (b *Workspace) KeepFlowEdits(t flowi.FlowTarget, f model.Flow) error {
	b.guard.Check("KeepFlowEdits")
	return b.w().KeepFlowEdits(t, f)
}

func (b *Workspace) KeptFlowEdits(t flowi.FlowTarget) (string, bool, error) {
	b.guard.Check("KeptFlowEdits")
	return b.w().KeptFlowEdits(t)
}
