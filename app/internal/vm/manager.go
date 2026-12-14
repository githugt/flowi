// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// DepRow is a dependency of a collection and whether it is mounted.
type DepRow struct {
	Name, Repo string
	Mounted    bool
}

// CollectionRow is one mounted collection in the workspace manager.
type CollectionRow struct {
	ID      model.ID
	Name    string
	Path    string // as written in workspace.yaml
	Missing bool   // its directory is gone: Relocate it
	Draft   bool   // kept in Flowi's own directory: SaveDraft or Discard it
	Deps    []DepRow
}

// Manager is the workspace manager (design §10.4): mount, unmount, locate
// missing collections, create new ones, and see dependency status.
type Manager struct {
	b        ManagerBackend
	w        *Worker
	ws       *Workspace
	rows     []CollectionRow
	err      string
	onChange []func()
}

// NewManager returns the manager; ws is reloaded after every action.
func NewManager(b ManagerBackend, w *Worker, ws *Workspace) *Manager {
	return &Manager{b: b, w: w, ws: ws}
}

// OnChange registers f to run after the rows or the error change.
func (m *Manager) OnChange(f func()) { m.onChange = append(m.onChange, f) }

func (m *Manager) changed() {
	for _, f := range m.onChange {
		f()
	}
}

// Rows are the mounted collections, loaded first, then missing ones.
func (m *Manager) Rows() []CollectionRow { return m.rows }

// Err is the last action's problem, or "".
func (m *Manager) Err() string { return m.err }

// Load reads the workspace in the background.
func (m *Manager) Load() {
	Run(m.w, func() []CollectionRow { return managerRows(m.b) }, func(rows []CollectionRow) {
		m.rows = rows
		m.changed()
	})
}

func managerRows(b ManagerBackend) []CollectionRow {
	cs, paths := b.Collections(), b.MountedPaths()
	loaded := map[model.ID]bool{}
	for _, c := range cs {
		loaded[c.Manifest.ID] = true
	}
	var rows []CollectionRow
	for _, c := range cs {
		row := CollectionRow{ID: c.Manifest.ID, Name: c.Manifest.Name, Path: paths[c.Manifest.ID], Draft: b.IsDraft(c.Manifest.ID)}
		for _, d := range c.Manifest.DependsOn {
			row.Deps = append(row.Deps, DepRow{Name: d.Name, Repo: d.Repo, Mounted: loaded[d.ID]})
		}
		rows = append(rows, row)
	}
	for _, id := range b.Missing() {
		rows = append(rows, CollectionRow{ID: id, Path: paths[id], Missing: true})
	}
	slices.SortStableFunc(rows[:len(cs)], func(a, b CollectionRow) int { return strings.Compare(a.Name, b.Name) })
	return rows
}

// Mount mounts the collection in dir.
func (m *Manager) Mount(dir string) {
	m.act(func() error { _, err := m.b.Mount(dir); return err })
}

// OpenBundle opens a run bundle (a .flowi-run file) as a collection. Its flows open on the canvas like any
// other, and Run plays the recorded run back without sending anything.
func (m *Manager) OpenBundle(path string) {
	m.act(func() error { return m.b.OpenBundle(path) })
}

// OpenArazzo opens an Arazzo document as a collection. Its flows run against the server its description names when
// no environment is chosen.
func (m *Manager) OpenArazzo(ref string) {
	m.act(func() error { return m.b.OpenArazzo(context.Background(), ref) })
}

// Unmount removes a collection from the workspace (its files stay).
func (m *Manager) Unmount(id model.ID) { m.act(func() error { return m.b.Unmount(id) }) }

// Relocate points a missing collection at its new directory.
func (m *Manager) Relocate(id model.ID, dir string) {
	m.act(func() error { return m.b.Relocate(id, dir) })
}

// Init creates a collection named name in dir and mounts it.
func (m *Manager) Init(dir, name string) {
	m.act(func() error { _, err := m.b.InitCollection(dir, name); return err })
}

// NewCollection creates a collection named name: in location when given
// (the folder is created or must be empty), else in Flowi's own folder.
func (m *Manager) NewCollection(name, location string) {
	if location == "" {
		m.NewDraft(name)
		return
	}
	m.Init(location, name)
}

// NewDraft creates a collection named name in Flowi's own folder.
func (m *Manager) NewDraft(name string) {
	m.act(func() error { _, err := m.b.NewDraft(name); return err })
}

// SaveDraft moves draft id into dir (missing or empty).
func (m *Manager) SaveDraft(id model.ID, dir string) {
	m.act(func() error { return m.b.SaveDraft(id, dir) })
}

// Discard takes draft id and its data to the trash, where Restore brings it back.
func (m *Manager) Discard(id model.ID) {
	m.act(func() error { _, err := m.b.TrashDraft(id); return err })
}

// SaveDraftOr is SaveDraft for callers outside the manager screen: fail gets
// the error, which the screen (usually closed) would otherwise keep to itself.
func (m *Manager) SaveDraftOr(id model.ID, dir string, fail func(error)) {
	m.actOr(func() error { return m.b.SaveDraft(id, dir) }, fail)
}

// DiscardOr is Discard with the error handed to fail.
func (m *Manager) DiscardOr(id model.ID, fail func(error)) {
	m.actOr(func() error { _, err := m.b.TrashDraft(id); return err }, fail)
}

// act runs an action, then reloads the manager and the workspace tree.
func (m *Manager) act(action func() error) { m.actOr(action, nil) }

func (m *Manager) actOr(action func() error, fail func(error)) {
	m.settle(action, func(err error) {
		if err != nil && fail != nil {
			fail(err)
		}
	})
}

// settle runs an action, reloads the manager and the workspace tree, and then tells done how it went (nil for
// success). A screen that keeps what the person typed until the action worked needs the outcome.
func (m *Manager) settle(action func() error, done func(error)) {
	Run(m.w, action, func(err error) {
		m.err = ""
		if err != nil {
			m.err = ErrorText(err)
		}
		m.changed()
		m.Load()
		m.ws.Load()
		m.ws.Rewatch() // the mounted roots may have changed
		if done != nil {
			done(err)
		}
	})
}

// MountThen is Mount that tells done how it went.
func (m *Manager) MountThen(dir string, done func(error)) {
	m.settle(func() error { _, err := m.b.Mount(dir); return err }, done)
}

// OpenBundleThen is OpenBundle that tells done how it went.
func (m *Manager) OpenBundleThen(path string, done func(error)) {
	m.settle(func() error { return m.b.OpenBundle(path) }, done)
}

// OpenArazzoThen is OpenArazzo that tells done how it went.
func (m *Manager) OpenArazzoThen(ref string, done func(error)) {
	m.settle(func() error { return m.b.OpenArazzo(context.Background(), ref) }, done)
}

// OpenExampleThen opens the bundled example and its demo server, and tells done how it went.
func (m *Manager) OpenExampleThen(done func(error)) {
	m.settle(func() error { return m.b.OpenExample() }, done)
}

// AllowSecretHostThen lets secrets be sent to host (the person's own list) and tells done how it went.
func (m *Manager) AllowSecretHostThen(host string, done func(error)) {
	m.settle(func() error { return m.b.AllowSecretHost(host) }, done)
}

// RelocateThen is Relocate that tells done how it went.
func (m *Manager) RelocateThen(id model.ID, dir string, done func(error)) {
	m.settle(func() error { return m.b.Relocate(id, dir) }, done)
}

// SaveDraftThen is SaveDraft that tells done how it went.
func (m *Manager) SaveDraftThen(id model.ID, dir string, done func(error)) {
	m.settle(func() error { return m.b.SaveDraft(id, dir) }, done)
}

// NewCollectionThen is NewCollection that tells done how it went.
func (m *Manager) NewCollectionThen(name, location string, done func(error)) {
	if location == "" {
		m.settle(func() error { _, err := m.b.NewDraft(name); return err }, done)
		return
	}
	m.settle(func() error { _, err := m.b.InitCollection(location, name); return err }, done)
}

// ManagerBackend is what Manager uses of the workspace.
type ManagerBackend interface {
	CollectionsBackend
	PreferencesBackend
}
