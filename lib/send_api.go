// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/internal/sendscope"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/graphqlx"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/vault"
	"github.com/githugt/flowi/lib/workspace"
)

// RequestTarget identifies a request of a mounted collection.
type RequestTarget struct {
	Collection model.ID
	Request    model.ID
}

// SendOptions configure Sending.Send.
type SendOptions struct {
	Env           string            // environment name; "" uses defaults.environment
	Version       string            // pin a version
	PreferVersion string            // use this version if the request has it
	Save          string            // none | last | per-status; "" uses responses.save
	With          map[string]string // values for the request's bare names ({{email}}), as templates
	// Expect and Assert are added to the version that is sent, for this send only: the status it is meant to answer
	// with (a request's expect:) and more checks of the response (its assert: lines). The request is not changed.
	Expect  string
	Assert  []string
	Hooks   model.HookControl
	Seed    uint64 // 0 picks a random seed (reported in the result)
	Overlay string // name of a flowi overlay to lay over the version; "" sends the version as it is
	// OverlayLabel names the overlay a send already has laid on (an editor
	// sends its working copy, which shows the overlay), so the response is
	// kept and listed under it. Nothing is applied; Overlay wins if both are set.
	OverlayLabel string

	// UseEdit sends the request's dirty edit (see storeEdit) in place of
	// the saved version it started from, when the version asked for
	// (Version, or the default) is that base. Flow runs, serve and the CLI
	// never set it.
	UseEdit bool

	// literal are values for bare names used exactly as they are (see engine.SendInput.Literal).
	literal map[string]string
	// confirm is engine.SendInput.Confirm.
	confirm func([]engine.RecordMessage) []bool
	// messageHeaders is engine.SendInput.MessageHeaders.
	messageHeaders []engine.Header
}

// Find resolves a request reference as users type it: an id, or a
// path ("auth/login", optionally with requests/ and .req.yaml). collection
// narrows the search by name or id. Problems are *diag.ListError:
// FLW-REQ-001 (no match), FLW-REQ-002 (several collections match),
// FLW-WS-005 (unknown collection).
func (fa Requests) Find(ref, collection string) (RequestTarget, error) {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	candidates, err := w.collectionsNamed(collection)
	if err != nil {
		return RequestTarget{}, err
	}
	path := strings.TrimSuffix(strings.TrimPrefix(ref, "requests/"), ".req.yaml")
	var found []RequestTarget
	for _, c := range candidates {
		for _, r := range c.Requests {
			if string(r.ID) == ref || r.Path == path {
				found = append(found, RequestTarget{Collection: c.Manifest.ID, Request: r.ID})
				break
			}
		}
	}
	switch len(found) {
	case 0:
		return RequestTarget{}, diagErr(diag.CodeRequestNotFound, map[string]string{"ref": ref})
	case 1:
		return found[0], nil
	}
	return RequestTarget{}, diagErr(diag.CodeRequestAmbiguous, map[string]string{"ref": ref, "count": strconv.Itoa(len(found))})
}

// collectionsNamed returns every loaded collection, or the one named
// (name or id). Callers hold mu.
func (w *Workspace) collectionsNamed(name string) ([]model.Collection, error) {
	if name == "" {
		return w.collections, nil
	}
	for _, c := range w.collections {
		if c.Manifest.Name == name || string(c.Manifest.ID) == name {
			return []model.Collection{c}, nil
		}
	}
	return nil, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": name})
}

// oneCollection is collectionsNamed for commands that act on a single
// collection: "" is allowed only when exactly one is mounted.
func (w *Workspace) oneCollection(name string) (model.Collection, error) {
	cs, err := w.collectionsNamed(name)
	if err != nil {
		return model.Collection{}, err
	}
	if len(cs) != 1 {
		return model.Collection{}, diagErr(diag.CodeWSManyCollections, map[string]string{"count": strconv.Itoa(len(cs))})
	}
	return cs[0], nil
}

// Resolve picks the collection a command acts on: by name or id,
// or the only mounted one when name is empty. Problems are *diag.ListError
// (FLW-WS-005 unknown, FLW-WS-004 several mounted and none named).
func (fa Collections) Resolve(name string) (model.Manifest, error) {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	c, err := w.oneCollection(name)
	if err != nil {
		return model.Manifest{}, err
	}
	return c.Manifest, nil
}

func diagErr(c diag.Code, args map[string]string) error {
	return diag.List{diag.New(c, diag.Location{}, args)}.Err()
}

// Send starts sending a request. The request's collection (and the
// collections it depends on) must validate without errors, and the
// environment must exist; otherwise a *diag.ListError is returned and
// nothing is sent. The send runs until its Events are drained and Wait
// returns.
func (fa Sending) Send(ctx context.Context, t RequestTarget, o SendOptions) (*engine.Send, error) {
	w := fa.w

	return w.startSend(ctx, t, o, true)
}

// startSend is Sending.Send. With learn false the send neither checks nor learns the response schemas, so it leaves the
// stored ones exactly as they are (a drift check sends this way).
func (w *Workspace) startSend(ctx context.Context, t RequestTarget, o SendOptions, learn bool) (*engine.Send, error) {
	c, r, err := w.requestFor(t)
	if err != nil {
		return nil, err
	}
	// In a collection opened from a run bundle a send is a replay too: the recorded environment, answered from the recording.
	ro := w.asReplay(t.Collection, RunOptions{Env: o.Env, Seed: o.Seed})
	o.Env, o.Seed = ro.Env, ro.Seed
	if err := w.sendable(c, o.Env, sendscope.OfSend(w.Collections().List(), c, r)); err != nil {
		return nil, err
	}
	if !ro.Offline {
		if err := w.unlockFor(c, o.Env); err != nil {
			return nil, err
		}
	}
	in, err := sendInput(c, r, o)
	if err != nil {
		return nil, err
	}
	deps := w.confine(w.engineDeps(), ro, w.runEnviron(c, ro))
	if !learn {
		deps.Schemas = nil
	}
	deps.OnSend = w.onSend(t, r.File)
	return engine.StartSend(ctx, deps, in), nil
}

// sendInput builds the engine input for sending r with o. An unknown
// overlay is FLW-OVL-002.
func sendInput(c model.Collection, r model.Request, o SendOptions) (engine.SendInput, error) {
	overlay, err := overlayFor(c, r, o.Overlay)
	if err != nil {
		return engine.SendInput{}, err
	}
	if overlay == nil {
		label := o.OverlayLabel
		if label == "" && editApplies(r, o) {
			label = r.EditOverlay // the edit already shows the overlay it was made with
		}
		if label != "" {
			overlay = &engine.Overlay{Name: label}
		}
	}
	r, pinned := withEditApplied(r, o)
	r = withExtraChecks(r, o)
	return engine.SendInput{
		Collection: c, Request: r, Env: o.Env, PinnedVersion: pinned, PreferVersion: o.PreferVersion,
		With: o.With, Literal: o.literal, Confirm: o.confirm, MessageHeaders: o.messageHeaders, Hooks: o.Hooks, Seed: o.Seed, Save: o.Save, Overlay: overlay,
	}, nil
}

// withExtraChecks lays o's Expect and Assert over every version of r, a copy: only one of them is sent, and which is the
// engine's choice (pinned, preferred or default).
func withExtraChecks(r model.Request, o SendOptions) model.Request {
	if o.Expect == "" && len(o.Assert) == 0 {
		return r
	}
	r.Versions = slices.Clone(r.Versions)
	for i := range r.Versions {
		if o.Expect != "" {
			r.Versions[i].Expect = o.Expect
		}
		r.Versions[i].Assert = append(slices.Clone(r.Versions[i].Assert), o.Assert...)
	}
	return r
}

// editApplies reports whether a send takes r's dirty edit: o asks for it, the
// edit belongs to the version being sent and that version still exists.
func editApplies(r model.Request, o SendOptions) bool {
	if !o.UseEdit || r.Edit == nil || (o.Version != "" && o.Version != r.EditBase) {
		return false
	}
	return slices.ContainsFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == r.EditBase })
}

// withEditApplied returns r with its dirty edit standing in for the
// version it started from, and the version to pin, when o asks for the
// edit and the edit belongs to the version being sent (a request whose
// base version is gone sends its saved versions). Otherwise r and
// o.Version are returned unchanged. The edit keeps the base's label, so
// history and records name the version the user was working on.
func withEditApplied(r model.Request, o SendOptions) (model.Request, string) {
	if !editApplies(r, o) {
		return r, o.Version
	}
	i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == r.EditBase })
	r.Versions = slices.Clone(r.Versions)
	r.Versions[i] = *r.Edit
	r.Versions[i].Label = r.EditBase
	return r, r.EditBase
}

// Preview renders version v of request t, as shown in an editor and
// not necessarily saved, the way a send would after its pre-hooks: nothing
// is sent and no hook runs (see engine.PreviewSend). v replaces the saved
// version with its label. Names that cannot be resolved stay as written.
// The vault and the secret providers are asked, and may prompt, only when
// includeSecrets asks for the real values.
func (fa Sending) Preview(t RequestTarget, v model.RequestVersion, o SendOptions, includeSecrets bool) (engine.Preview, error) {
	w := fa.w

	c, r, err := w.requestFor(t)
	if err != nil {
		return engine.Preview{}, err
	}
	// In a bundle's collection a preview is confined as a send is: the recording's secrets, never the person's.
	ro := w.asReplay(t.Collection, RunOptions{Env: o.Env, Seed: o.Seed})
	o.Env, o.Seed = ro.Env, ro.Seed
	if includeSecrets && !ro.Offline {
		if err := w.unlockFor(c, o.Env); err != nil {
			return engine.Preview{}, err
		}
	}
	r.Versions = slices.Clone(r.Versions)
	if i := slices.IndexFunc(r.Versions, func(x model.RequestVersion) bool { return x.Label == v.Label }); i >= 0 {
		r.Versions[i] = v
	} else {
		r.Versions = append(r.Versions, v)
	}
	o.Version, o.UseEdit = v.Label, false
	in, err := sendInput(c, r, o)
	if err != nil {
		return engine.Preview{}, err
	}
	return engine.PreviewSend(w.confine(w.engineDeps(), ro, w.runEnviron(c, ro)), in, includeSecrets), nil
}

// TestConnection tests the connection of version v of request t, as shown in an editor and not necessarily saved:
// it connects to the broker or database the version names, signs in with the credentials it uses and disconnects,
// without sending, publishing, reading or changing anything (see engine.ProbeSend). v replaces the saved version
// with its label. The vault is read, and may prompt, because signing in needs the real secrets.
func (fa Sending) TestConnection(ctx context.Context, t RequestTarget, v model.RequestVersion, o SendOptions) (engine.Probe, error) {
	w := fa.w

	return w.testConnection(ctx, t, &v, o)
}

// TestSavedConnection is Sending.TestConnection for the version a send would use (o.Version, o.PreferVersion or the
// request's default), as saved.
func (fa Sending) TestSavedConnection(ctx context.Context, t RequestTarget, o SendOptions) (engine.Probe, error) {
	w := fa.w

	return w.testConnection(ctx, t, nil, o)
}

func (w *Workspace) testConnection(ctx context.Context, t RequestTarget, v *model.RequestVersion, o SendOptions) (engine.Probe, error) {
	if err := w.refuseInReplay(t.Collection); err != nil {
		return engine.Probe{}, err
	}
	c, r, err := w.requestFor(t)
	if err != nil {
		return engine.Probe{}, err
	}
	if err := w.unlockFor(c, o.Env); err != nil {
		return engine.Probe{}, err
	}
	if v != nil {
		r.Versions = slices.Clone(r.Versions)
		if i := slices.IndexFunc(r.Versions, func(x model.RequestVersion) bool { return x.Label == v.Label }); i >= 0 {
			r.Versions[i] = *v
		} else {
			r.Versions = append(r.Versions, *v)
		}
		o.Version, o.UseEdit = v.Label, false
	}
	in, err := sendInput(c, r, o)
	if err != nil {
		return engine.Probe{}, err
	}
	return engine.ProbeSend(ctx, w.engineDeps(), in), nil
}

// GRPCMethods lists the methods of the schema the gRPC version v of request t
// would use: its .proto files, or what the server's reflection offers. v
// replaces the saved version of the same label (the screen's edit). The vault
// is unlocked first when the call's metadata reads a secret. A version that is
// not a gRPC call is FLW-GRPC-001.
func (fa Sending) GRPCMethods(ctx context.Context, t RequestTarget, v model.RequestVersion, o SendOptions) ([]grpcx.Method, error) {
	w := fa.w

	if err := w.refuseInReplay(t.Collection); err != nil {
		return nil, err
	}
	c, r, err := w.requestFor(t)
	if err != nil {
		return nil, err
	}
	if err := w.unlockFor(c, o.Env); err != nil {
		return nil, err
	}
	r.Versions = slices.Clone(r.Versions)
	if i := slices.IndexFunc(r.Versions, func(x model.RequestVersion) bool { return x.Label == v.Label }); i >= 0 {
		r.Versions[i] = v
	} else {
		r.Versions = append(r.Versions, v)
	}
	o.Version, o.UseEdit = v.Label, false
	in, err := sendInput(c, r, o)
	if err != nil {
		return nil, err
	}
	call, diags := engine.GRPCCallOf(w.engineDeps(), in, true)
	if diags.HasErrors() {
		return nil, &diag.ListError{List: diags}
	}
	return grpcx.Methods(ctx, call)
}

// GraphQLSchema asks the server of the GraphQL version v of request t for its schema (introspection), to complete the
// names in the query box. The request goes out as a send would send it, with the introspection query in place of v's
// document, as a POST; nothing is recorded or run as a hook. v replaces the saved version of the same label (the
// screen's edit). The vault is unlocked first when the request reads a secret. A version that is not a GraphQL call
// is refused.
func (fa Sending) GraphQLSchema(ctx context.Context, t RequestTarget, v model.RequestVersion, o SendOptions) (graphqlx.Schema, error) {
	w := fa.w

	if err := w.refuseInReplay(t.Collection); err != nil {
		return graphqlx.Schema{}, err
	}
	c, r, err := w.requestFor(t)
	if err != nil {
		return graphqlx.Schema{}, err
	}
	if err := w.unlockFor(c, o.Env); err != nil {
		return graphqlx.Schema{}, err
	}
	if v.Body.GraphQL == nil {
		return graphqlx.Schema{}, errors.New("only a GraphQL request has a schema to ask for")
	}
	asked := v
	asked.Method = http.MethodPost
	asked.Assert = nil
	asked.Body.GraphQL = &model.GraphQL{Query: graphqlx.IntrospectionQuery}
	r.Versions = slices.Clone(r.Versions)
	if i := slices.IndexFunc(r.Versions, func(x model.RequestVersion) bool { return x.Label == v.Label }); i >= 0 {
		r.Versions[i] = asked
	} else {
		r.Versions = append(r.Versions, asked)
	}
	o.Version, o.UseEdit = v.Label, false
	in, err := sendInput(c, r, o)
	if err != nil {
		return graphqlx.Schema{}, err
	}
	return engine.IntrospectGraphQL(ctx, w.engineDeps(), in)
}

// OpenConnection connects the message request t as its version v says (the screen's edit replaces the saved version of
// the same label) and keeps the connection open for the caller to send over and read from; the caller closes it.
// The vault is unlocked first when the request reads a secret. A request that is not a message request, or whose
// protocol cannot be kept open, is refused.
func (fa Sending) OpenConnection(ctx context.Context, t RequestTarget, v model.RequestVersion, o SendOptions) (*engine.Kept, error) {
	w := fa.w

	if err := w.refuseInReplay(t.Collection); err != nil {
		return nil, err
	}
	c, r, err := w.requestFor(t)
	if err != nil {
		return nil, err
	}
	if err := w.unlockFor(c, o.Env); err != nil {
		return nil, err
	}
	r.Versions = slices.Clone(r.Versions)
	if i := slices.IndexFunc(r.Versions, func(x model.RequestVersion) bool { return x.Label == v.Label }); i >= 0 {
		r.Versions[i] = v
	} else {
		r.Versions = append(r.Versions, v)
	}
	o.Version, o.UseEdit = v.Label, false
	in, err := sendInput(c, r, o)
	if err != nil {
		return nil, err
	}
	return engine.OpenKept(ctx, w.engineDeps(), in)
}

func (w *Workspace) requestFor(t RequestTarget) (model.Collection, model.Request, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	c, ok := w.collection(t.Collection)
	if !ok {
		return model.Collection{}, model.Request{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(t.Collection)})
	}
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == t.Request })
	if i < 0 {
		return model.Collection{}, model.Request{}, diagErr(diag.CodeRequestNotFound, map[string]string{"ref": string(t.Request)})
	}
	return c, c.Requests[i], nil
}

// sendable refuses a send whose collection has validation errors (in its
// own files or its dependencies'), or whose environment does not exist. Flows the
// send does not run are left out: a broken flow, even one that uses this request, does not stop the request
// from being sent (see sendscope.FlowFilesNotRun); a flow run leaves out what the flow does not call or send (sendscope.OfFlow).
func (w *Workspace) sendable(c model.Collection, env string, skipped map[string]bool) error {
	if env != "" && !slices.ContainsFunc(c.Environments, func(e model.Environment) bool { return e.Name == env }) {
		return diagErr(diag.CodeRequestEnvUnknown, map[string]string{"env": env, "collection": c.Manifest.Name})
	}
	roots := []string{c.Root}
	for _, dep := range c.Manifest.DependsOn {
		if d, ok := w.loadedCollection(dep.ID); ok {
			roots = append(roots, d.Root)
		}
	}
	// Contract warnings never block, so they are not computed here.
	var blocking diag.List
	for _, d := range w.validateStructure() {
		if d.Severity == diag.SeverityError && underAny(d.File, roots) && !skipped[d.File] {
			blocking = append(blocking, d)
		}
	}
	return blocking.Err()
}

// unlockFor opens the vault before the send starts when the environment
// declares a secret that no FLOWI_SECRET_* variable overrides, so a
// passphrase prompt never interrupts live output. (Secrets of other
// collections, read inside hook flows, still unlock on first use.)
func (w *Workspace) unlockFor(c model.Collection, env string) error {
	return w.unlockWith(c, env, w.opts.Environ)
}

// unlockWith is unlockFor for a run whose process environment differs from the workspace's.
func (w *Workspace) unlockWith(c model.Collection, env string, environ []string) error {
	if env == "" {
		v, _ := w.Settings().Resolved(Scope{Collection: c.Manifest.ID}).Get("defaults.environment")
		env, _ = v.Value.(string)
	}
	for _, e := range c.Environments {
		if e.Name != env {
			continue
		}
		for _, v := range e.Vars {
			if v.Secret && v.Provider == "" && !overridden(environ, e.Name, v.Name) {
				return vaultErr(w.secrets().Unlock())
			}
		}
	}
	return nil
}

func (w *Workspace) loadedCollection(id model.ID) (model.Collection, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.collection(id)
}

func underAny(file string, roots []string) bool {
	for _, r := range roots {
		if file == r || strings.HasPrefix(file, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (w *Workspace) engineDeps() engine.Deps {
	return engine.Deps{
		Lookup: engineLookup{w}, Schemas: schemaChecker{w}, Vault: w.secrets(), Held: w.heldSecret, SecretProviders: w.secretProviders(), Environ: w.opts.Environ,
		DataDir: w.Collections().DataDir, CookieStore: w.cookieStore, Clock: time.Now, NewID: func() string { return string(w.newID()) },
		Observe: w.opts.Observe, Traceparent: w.opts.Traceparent, UserAgent: w.opts.UserAgent, AuthTokens: w.authTokens, FlowAuth: w.flowAuth, Saved: w.saved, SendPool: w.sendPool, Exprs: w.exprs,
		Phases: w.opts.Phases, Connections: func() []model.Connection { return w.Model().Connections },
	}
}

// DataDir is where the workspace keeps a collection's data: saved
// responses, downloads and cookies.
func (fa Collections) DataDir(collection model.ID) string {
	w := fa.w

	return workspace.DataDir(w.opts.Paths, w.opts.Name, collection)
}

func (w *Workspace) newID() model.ID {
	w.idMu.Lock()
	defer w.idMu.Unlock()
	return w.ids.New()
}

// secrets returns the workspace vault, created on first use. Nothing is
// unlocked until a secret is read or written.
func (w *Workspace) secrets() *vault.Vault {
	w.vaultOnce.Do(func() {
		w.vault = vault.New(vault.Options{
			File:        filepath.Join(workspace.Dir(w.opts.Paths, w.opts.Name), "vault.enc"),
			WorkspaceID: w.Model().ID, Keys: w.opts.Keys, Environ: w.opts.Environ, Passphrase: w.opts.Passphrase, NewPassphrase: w.opts.NewPassphrase, Now: w.opts.Now,
		})
	})
	return w.vault
}

// Pin saves a send's record as a pinned example next to its
// request (<request>.examples/<name>.json; name defaults to the status).
// Pinned examples are committed with the collection.
func (fa Examples) Pin(rec engine.Record, name string) (string, error) {
	w := fa.w

	if err := CheckExampleName(name); err != nil {
		return "", err
	}
	_, r, err := w.requestFor(RequestTarget{Collection: rec.CollectionID, Request: rec.RequestID})
	if err != nil {
		return "", err
	}
	return engine.PinExample(rec, r.File, name)
}

// Taken reports whether pinning rec as name (empty: its status) would replace an example that is already there.
//
// Before: pinning wrote over an example of the same name without a word, so a second 200 replaced the first one that
// was committed.
func (fa Examples) Taken(rec engine.Record, name string) (bool, error) {
	w := fa.w

	if err := CheckExampleName(name); err != nil {
		return false, err
	}
	if name == "" {
		name = strconv.Itoa(rec.Status)
	}
	_, r, err := w.requestFor(RequestTarget{Collection: rec.CollectionID, Request: rec.RequestID})
	if err != nil {
		return false, err
	}
	_, err = os.Stat(engine.ExampleFile(r.File, name))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return false, err
}

// CheckExampleName refuses pin names that are not plain file names
// (FLW-REQ-007), so callers can check before sending. "" is allowed and
// means "name it after the status".
func CheckExampleName(name string) error {
	if name == "" || engine.ValidExampleName(name) {
		return nil
	}
	return diagErr(diag.CodeRequestExampleName, map[string]string{"name": name})
}

// ClearCookies deletes the saved cookie jar of a collection (name or id),
// or of every mounted collection when collection is "".
func (fa Sending) ClearCookies(collection string) error {
	w := fa.w

	w.mu.RLock()
	cs, err := w.collectionsNamed(collection)
	w.mu.RUnlock()
	if err != nil {
		return err
	}
	for _, c := range cs {
		if err := w.cookieStore(c.Manifest.ID).Clear(); err != nil {
			return fmt.Errorf("clearing cookies of %s: %w", c.Manifest.Name, err)
		}
	}
	return nil
}

// engineLookup serves the workspace's collections to the engine.
type engineLookup struct{ w *Workspace }

func (l engineLookup) Collection(id model.ID) (model.Collection, bool) {
	return l.w.loadedCollection(id)
}

func (l engineLookup) Request(ref model.Ref, from model.ID) (model.Collection, model.Request, bool) {
	c, ok := l.target(ref, from)
	if !ok {
		return model.Collection{}, model.Request{}, false
	}
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == ref.ID })
	if i < 0 {
		return model.Collection{}, model.Request{}, false
	}
	return c, c.Requests[i], true
}

func (l engineLookup) Flow(ref model.Ref, from model.ID) (model.Collection, model.Flow, bool) {
	c, ok := l.target(ref, from)
	if !ok {
		return model.Collection{}, model.Flow{}, false
	}
	i := slices.IndexFunc(c.Flows, func(f model.Flow) bool { return f.ID == ref.ID })
	if i < 0 {
		return model.Collection{}, model.Flow{}, false
	}
	return c, c.Flows[i], true
}

// target is the collection a reference points into: the referencing one,
// or a declared dependency named by ref.Collection (name or id).
func (l engineLookup) target(ref model.Ref, from model.ID) (model.Collection, bool) {
	src, ok := l.w.loadedCollection(from)
	if !ok || ref.Collection == "" {
		return src, ok
	}
	for _, dep := range src.Manifest.DependsOn {
		if dep.Name == ref.Collection || string(dep.ID) == ref.Collection {
			return l.w.loadedCollection(dep.ID)
		}
	}
	return model.Collection{}, false
}

func (l engineLookup) Settings(collection model.ID, folder string, version model.Settings) settings.Resolved {
	w := l.w
	w.mu.RLock()
	defer w.mu.RUnlock()
	layers := w.settingsLayers(Scope{Collection: collection, Folder: path.Clean(folder)})
	layers = append(layers, settings.LayerValues{Layer: settings.LayerRequest, Values: version})
	return settings.Resolve(w.schema, layers...)
}
