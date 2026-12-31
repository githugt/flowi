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

// TriggerTokens lists the tokens the HTTP trigger accepts, by name.
func (b *Workspace) TriggerTokens() ([]flowi.TriggerTokenInfo, error) {
	b.guard.Check("TriggerTokens")
	return b.w().Auth().TriggerTokens()
}

// NewTriggerToken makes a token called name, with no limits and no expiry.
func (b *Workspace) NewTriggerToken(name string) (string, error) {
	b.guard.Check("NewTriggerToken")
	secret, _, err := b.w().Auth().NewScopedTriggerToken(name, nil, nil, 0)
	return secret, err
}

// SetTriggerTokenDisabled turns a token off, or on again.
func (b *Workspace) SetTriggerTokenDisabled(name string, disabled bool) error {
	b.guard.Check("SetTriggerTokenDisabled")
	return b.w().Auth().SetTriggerTokenDisabled(name, disabled)
}

// RemoveTriggerToken removes a token.
func (b *Workspace) RemoveTriggerToken(name string) error {
	b.guard.Check("RemoveTriggerToken")
	return b.w().Auth().RevokeTriggerToken(name)
}

// TriggerCalls are the calls the HTTP trigger answered lately, newest first.
func (b *Workspace) TriggerCalls() ([]flowi.TriggerCall, error) {
	b.guard.Check("TriggerCalls")
	return b.w().Auth().TriggerCalls()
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

// NotebookList is flowi.Notebooks.List.
func (b *Workspace) NotebookList(collection model.ID) ([]flowi.NotebookInfo, error) {
	b.guard.Check("NotebookList")
	return b.w().Notebooks().List(collection)
}

// NotebookRuns is flowi.Notebooks.Runs.
func (b *Workspace) NotebookRuns(collection model.ID, name string, limit int) []flowi.RunSummary {
	b.guard.Check("NotebookRuns")
	return b.w().Notebooks().Runs(collection, name, limit)
}

// RunNotebook is flowi.Notebooks.Run of the saved file, recorded as started in the app.
func (b *Workspace) RunNotebook(ctx context.Context, collection model.ID, name, env string) (flowi.NotebookRun, error) {
	b.guard.Check("RunNotebook")
	return b.w().Notebooks().Run(ctx, collection, name, flowi.NotebookRunOptions{Env: env, Trigger: "app"})
}
