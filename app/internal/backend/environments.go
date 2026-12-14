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
	return b.w().Environments().Delete(file)
}

func (b *Workspace) EnvironmentImpact(file string) (flowi.EnvImpact, error) {
	b.guard.Check("EnvironmentImpact")
	return b.w().Environments().Impact(file)
}

func (b *Workspace) SaveEnvironment(e model.Environment, dropComments bool) error {
	b.guard.Check("SaveEnvironment")
	return b.w().Environments().Save(e, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) SetEnvironmentGroups(files []string, groups []string, dropComments bool) error {
	b.guard.Check("SetEnvironmentGroups")
	return b.w().Environments().SetGroups(files, groups, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) SetEnvironmentColour(files []string, colour string, dropComments bool) error {
	b.guard.Check("SetEnvironmentColour")
	return b.w().Environments().SetColour(files, colour, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) EnvironmentGroups() []string {
	b.guard.Check("EnvironmentGroups")
	return b.w().Environments().Groups()
}

func (b *Workspace) AddEnvironmentGroup(name string) error {
	b.guard.Check("AddEnvironmentGroup")
	return b.w().Environments().AddGroup(name)
}

func (b *Workspace) RenameEnvironmentGroup(from, to string, dropComments bool) error {
	b.guard.Check("RenameEnvironmentGroup")
	return b.w().Environments().RenameGroup(from, to, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) DeleteEnvironmentGroup(name string, dropComments bool) error {
	b.guard.Check("DeleteEnvironmentGroup")
	return b.w().Environments().DeleteGroup(name, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) ShareEnvironment(collection model.ID, name string, overwrite bool) (string, bool, []string, error) {
	b.guard.Check("ShareEnvironment")
	return b.w().Environments().Share(collection, name, overwrite)
}

func (b *Workspace) CollectionEnvironments(collection model.ID) ([]model.Environment, diag.List, error) {
	b.guard.Check("CollectionEnvironments")
	return b.w().Environments().ForCollection(collection)
}

func (b *Workspace) NewEnvironment(name string) (string, error) {
	b.guard.Check("NewEnvironment")
	return b.w().Environments().New(name)
}

func (b *Workspace) Environments() []model.Environment {
	b.guard.Check("Environments")
	return b.w().Environments().List()
}
