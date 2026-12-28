// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.ServingBackend = (*Workspace)(nil)

func (b *Workspace) Schedules() []model.Schedule {
	b.guard.Check("Schedules")
	return b.w().Schedules().List()
}

func (b *Workspace) AddSchedule(s model.Schedule) error {
	b.guard.Check("AddSchedule")
	return b.w().Schedules().Add(s)
}

func (b *Workspace) SaveSchedule(old string, s model.Schedule) error {
	b.guard.Check("SaveSchedule")
	return b.w().Schedules().Save(old, s)
}

func (b *Workspace) RemoveSchedule(name string) error {
	b.guard.Check("RemoveSchedule")
	return b.w().Schedules().Remove(name)
}

func (b *Workspace) HasTriggerToken() (bool, error) {
	b.guard.Check("HasTriggerToken")
	return b.w().Auth().HasTriggerToken()
}

func (b *Workspace) NewTriggerToken() (string, error) {
	b.guard.Check("NewTriggerToken")
	return b.w().Auth().NewTriggerToken()
}

// ForwardTargets lists the APIs the saved requests call in environment env.
func (b *Workspace) ForwardTargets(env string) []flowi.ForwardTarget {
	b.guard.Check("ForwardTargets")
	return b.w().Serving().ForwardTargets(env)
}

// ServeDefaults returns the serve options the settings call for.
func (b *Workspace) ServeDefaults() flowi.ServeOptions {
	b.guard.Check("ServeDefaults")
	return b.w().Serving().Defaults()
}

func (b *Workspace) Serve(ctx context.Context, o flowi.ServeOptions) (vm.Serving, error) {
	b.guard.Check("Serve")
	s, err := b.w().Serving().Start(ctx, o)
	if err != nil {
		return nil, err
	}
	return s, nil
}

var _ vm.RecordingBackend = (*Workspace)(nil)

// KeepRecording writes what a recording kept into a collection.
func (b *Workspace) KeepRecording(collection model.ID, res importers.Result, changes ...importers.Change) (flowi.KeptRecording, error) {
	b.guard.Check("KeepRecording")
	return b.w().KeepRecording(collection, res, changes...)
}

// KnownEndpoints says whether a collection has a request for an endpoint.
func (b *Workspace) KnownEndpoints(collection model.ID) func(method, host, template string) bool {
	b.guard.Check("KnownEndpoints")
	return b.w().KnownEndpoints(collection)
}

// SavedEndpoints finds the request a collection has for an endpoint.
func (b *Workspace) SavedEndpoints(collection model.ID) func(method, host, template string) (recording.SavedRef, bool) {
	b.guard.Check("SavedEndpoints")
	return b.w().SavedEndpoints(collection)
}

// RequestPaths lists the paths the collection's requests have.
func (b *Workspace) RequestPaths(collection model.ID) []string {
	b.guard.Check("RequestPaths")
	return b.w().RequestPaths(collection)
}

// PreviewChanges says what changes to saved requests would do.
func (b *Workspace) PreviewChanges(collection model.ID, changes []importers.Change) []flowi.ChangePreview {
	b.guard.Check("PreviewChanges")
	return b.w().PreviewChanges(collection, changes)
}

// UndoChanges puts back what a keep replaced.
func (b *Workspace) UndoChanges(collection model.ID, kept flowi.AppliedChanges) error {
	b.guard.Check("UndoChanges")
	return b.w().UndoChanges(collection, kept)
}
