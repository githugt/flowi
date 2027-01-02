// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"sync"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// EnvRow is one variable of an environment. For a secret, Value is a new
// value for the vault (empty: keep the stored one); files never hold it.
type EnvRow struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Secret    bool   `json:"secret"`
	SecretSet bool   `json:"secretSet"`
	Override  bool   `json:"override"`
	// Kind is how Value is read: "" text, "number", "boolean" or "json" (an object or list).
	Kind string `json:"kind"`
	// Provider and Ref: a secret read from an external provider (a name from the personal secrets.providers) with this
	// reference, instead of from the vault. Both or neither.
	Provider string `json:"provider"`
	Ref      string `json:"ref"`
}

// EnvView is an open environment as its screen shows it.
type EnvView struct {
	Node      string   `json:"node"`
	Name      string   `json:"name"`
	Rows      []EnvRow `json:"rows"`
	Colour    string   `json:"colour"` // "" for the default
	Protected bool     `json:"protected"`
	Colours   []string `json:"colours"` // what it can be set to
	Extends   string   `json:"extends"` // the environment this one builds on, or ""
	Bases     []string `json:"bases"`   // what it may build on
	Dirty     bool     `json:"dirty"`
	OnDisk    bool     `json:"onDisk"`
	NeedsDrop bool     `json:"needsDrop"`
	Error     string   `json:"error,omitempty"`
	// Providers are the names defined in the personal setting secrets.providers, which a secret may be read from. They
	// are defined only there: no screen of a collection or an environment defines or changes one.
	Providers []string `json:"providers"`
	// ProvidersNote says where providers are defined, and that none is yet when the list is empty.
	ProvidersNote string `json:"providersNote"`
}

// EnvironmentService is the set of environments open in the window.
type EnvironmentService struct {
	app  *App
	envs map[string]*vm.Environment // by tree node id; used on the actor only

	// providers are the secret provider names of the personal settings, as last read. They come from the library, so they
	// are read off the actor (providerNames) and the views built on it use this copy.
	provMu    sync.Mutex
	providers []string
	usedMu    sync.Mutex
	usedGen   uint64 // the workspace generation usedNames was worked out for
	usedOK    bool
	used      []vm.CollectionNames
}

// Open opens the environment of a tree node, or returns the one already
// open. Every change publishes the "environment" event.
func (s *EnvironmentService) Open(node string) (EnvView, error) {
	var v EnvView
	var err error
	s.readProviders()
	s.app.actor.Do(func() {
		if e, ok := s.envs[node]; ok {
			v = s.viewOf(node, e)
			return
		}
		n := s.app.workspace.Node(node)
		if n.Kind != vm.NodeEnvironment {
			err = fmt.Errorf("%q is not an environment", node)
			return
		}
		e := vm.NewEnvironment(s.app.backend, s.app.worker, s.app.workspace.Environment(), n.File)
		e.OnChange(func() { s.app.emit("environment", s.viewOf(node, e)) })
		e.OnSaved(s.app.workspace.Load) // nothing watches the environments directory
		s.envs[node] = e
		v = s.viewOf(node, e)
	})
	return v, err
}

// Close forgets the open environment.
func (s *EnvironmentService) Close(node string) { s.app.actor.Do(func() { delete(s.envs, node) }) }

func (s *EnvironmentService) with(node string, f func(e *vm.Environment)) {
	s.readProviders()
	s.app.actor.Do(func() {
		if e, ok := s.envs[node]; ok {
			f(e)
		}
	})
}

// SetColour marks the environment with a colour; "" is the default.
func (s *EnvironmentService) SetColour(node, colour string) {
	s.with(node, func(e *vm.Environment) { e.SetColour(colour) })
}

// SetProtected turns on or off the confirmation before a request that changes data is sent with this environment.
func (s *EnvironmentService) SetProtected(node string, on bool) {
	s.with(node, func(e *vm.Environment) { e.SetProtected(on) })
}

// SetExtends chooses the environment this one builds on; "" builds on none.
func (s *EnvironmentService) SetExtends(node, base string) {
	s.with(node, func(e *vm.Environment) { e.SetExtends(base) })
}

// SetRows replaces the variables.
func (s *EnvironmentService) SetRows(node string, rows []EnvRow) {
	s.with(node, func(e *vm.Environment) {
		out := make([]vm.EnvVarRow, len(rows))
		for i, r := range rows {
			out[i] = vm.EnvVarRow{Name: r.Name, Value: r.Value, Secret: r.Secret, SecretSet: r.SecretSet, Override: r.Override, Kind: model.VarKind(r.Kind), Provider: r.Provider, Ref: r.Ref}
		}
		e.SetRows(out)
	})
}

// PendingSecretView is a value typed into the editor that may be asked about before saving.
type PendingSecretView struct {
	Environment string `json:"environment"`
	Name        string `json:"name"`
	Value       string `json:"value"`
	Secret      bool   `json:"secret"` // the row is marked secret already
	Looks       bool   `json:"looks"`  // its name says it carries a credential
}

// PendingSecrets lists the typed values that are a secret's, or new plain ones.
func (s *EnvironmentService) PendingSecrets(node string) []PendingSecretView {
	out := []PendingSecretView{}
	s.with(node, func(e *vm.Environment) {
		for _, p := range e.PendingSecrets() {
			out = append(out, PendingSecretView{Environment: e.Name(), Name: p.Name, Value: p.Value, Secret: p.Secret, Looks: p.Looks})
		}
	})
	return out
}

// SetRowValue changes one row's value, and whether it is a secret, as the person answered.
func (s *EnvironmentService) SetRowValue(node, name string, secret bool, value string) {
	s.with(node, func(e *vm.Environment) { e.SetRowValue(name, secret, value) })
}

// Save writes the file and stores new secret values in the vault.
func (s *EnvironmentService) Save(node string) {
	s.with(node, func(e *vm.Environment) { e.Save(false) })
}

// SaveDroppingComments saves although the file's comments are lost.
func (s *EnvironmentService) SaveDroppingComments(node string) {
	s.with(node, func(e *vm.Environment) { e.ConfirmDrop() })
}

// DeclineDrop gives up a save that would drop comments.
func (s *EnvironmentService) DeclineDrop(node string) {
	s.with(node, func(e *vm.Environment) { e.DeclineDrop() })
}

// Revert drops the edits and shows the file as on disk.
func (s *EnvironmentService) Revert(node string) {
	s.with(node, func(e *vm.Environment) { e.Revert() })
}

// readProviders reads the provider names from the personal settings. It calls the library, so it runs off the actor, before
// the step that builds a view: a view built on the actor takes what this kept.
// Before: the view read the settings itself, on the actor.
func (s *EnvironmentService) readProviders() {
	names := vm.SecretProviderNames(s.app.backend)
	s.provMu.Lock()
	s.providers = names
	s.provMu.Unlock()
}

// providerNames is what readProviders last read, never nil.
func (s *EnvironmentService) providerNames() []string {
	s.provMu.Lock()
	defer s.provMu.Unlock()
	return append([]string{}, s.providers...)
}

// viewOf is the open environment e as its screen shows it. It runs on the actor and calls no library function.
func (s *EnvironmentService) viewOf(node string, e *vm.Environment) EnvView {
	v := envViewOf(node, e)
	v.Providers = s.providerNames()
	v.ProvidersNote = vm.SecretProvidersNote(v.Providers)
	return v
}

// envViewOf is the view without the providers, which the service adds (they come from the settings, off the actor).
func envViewOf(node string, e *vm.Environment) EnvView {
	rows := make([]EnvRow, 0)
	for _, r := range e.Rows() {
		rows = append(rows, EnvRow{Name: r.Name, Value: r.Value, Secret: r.Secret, SecretSet: r.SecretSet, Override: r.Override, Kind: string(r.Kind), Provider: r.Provider, Ref: r.Ref})
	}
	return EnvView{Node: node, Name: e.Name(), Rows: rows, Colour: e.Colour(), Protected: e.Protected(), Colours: model.EnvColours(), Extends: e.Extends(), Bases: bases(e), Dirty: e.Dirty(), OnDisk: e.ChangedOnDisk(), NeedsDrop: e.NeedsDropConfirm(), Error: e.Err()}
}

// bases is never nil, so the front end can loop over it.
func bases(e *vm.Environment) []string { return append([]string{}, e.Bases()...) }

// EnvIssueView is one unresolved thing in an environment, with what to do about it.
type EnvIssueView struct {
	Brief string `json:"brief"`
	Hint  string `json:"hint"`
}

// EnvStateView is what the sidebar shows beside an environment row.
type EnvStateView struct {
	File   string         `json:"file"` // the row's file, which keys the rows
	Name   string         `json:"name"`
	Active bool           `json:"active"` // requests are sent with it now
	Issues []EnvIssueView `json:"issues"`
	Count  int            `json:"count"` // the unresolved things, each missing name counted
	For    []string       `json:"for"`   // the collections it is for, when it is not for every one of them
}

// States says which environment is selected and what is unresolved in each (a secret without a value, a base that is
// not there). It reads the vault's names, so call it off the actor; the window asks again when the tree or the secrets
// change.
func (s *EnvironmentService) States() []EnvStateView {
	envs := s.app.backend.Environments()
	infos, err := s.app.backend.Secrets()
	var selected string
	var cols []model.Collection
	var gen uint64
	s.app.actor.Do(func() {
		selected = s.app.workspace.SelectedEnv()
		cols, gen = s.app.workspace.Collections(), s.app.workspace.Generation()
	})
	used := s.namesInUse(cols, gen)
	out := []EnvStateView{}
	for _, st := range vm.EnvironmentStates(envs, infos, selected, err == nil, used) {
		v := EnvStateView{File: st.File, Name: st.Name, Active: st.Active, Issues: []EnvIssueView{}, Count: st.Count, For: []string{}}
		if len(st.For) < len(used) { // one that serves them all needs no label
			v.For = append(v.For, st.For...)
		}
		for _, i := range st.Issues {
			v.Issues = append(v.Issues, EnvIssueView{Brief: i.Brief, Hint: i.Hint})
		}
		out = append(out, v)
	}
	return out
}

// namesInUse scans every templated text, off the actor, once per workspace generation.
//
// Before: the scan ran on the UI goroutine each time the window asked, which is after every change.
func (s *EnvironmentService) namesInUse(cols []model.Collection, gen uint64) []vm.CollectionNames {
	s.usedMu.Lock()
	defer s.usedMu.Unlock()
	if !s.usedOK || s.usedGen != gen {
		s.used, s.usedGen, s.usedOK = namesInUse(cols), gen, true
	}
	return s.used
}
