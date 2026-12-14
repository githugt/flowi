// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.EnvironmentsBackend = (*Workspace)(nil)

func (b *Workspace) DeleteEnvironment(file string) error {
	b.guard.Check("DeleteEnvironment")
	return b.w().DeleteEnvironment(file)
}

func (b *Workspace) EnvironmentImpact(file string) (flowi.EnvImpact, error) {
	b.guard.Check("EnvironmentImpact")
	return b.w().EnvironmentImpact(file)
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

func (b *Workspace) NewEnvironment(name string) (string, error) {
	b.guard.Check("NewEnvironment")
	return b.w().NewEnvironment(name)
}

func (b *Workspace) Environments() []model.Environment {
	b.guard.Check("Environments")
	return b.w().Environments()
}
