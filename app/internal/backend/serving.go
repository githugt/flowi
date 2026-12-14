// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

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
