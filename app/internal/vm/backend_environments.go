// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// EnvironmentsBackend is environments and their groups. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type EnvironmentsBackend interface {
	// DeleteEnvironment removes the file and the secret values it declared from the vault.
	DeleteEnvironment(file string) error
	// EnvironmentImpact names the secrets deleting the environment file takes with it and the environments that build on it.
	EnvironmentImpact(file string) (flowi.EnvImpact, error)
	// Environments are the workspace's own: the same in every collection.
	Environments() []model.Environment
	// CollectionEnvironments are the environment files a collection ships in its own environments/ folder.
	CollectionEnvironments(collection model.ID) ([]model.Environment, diag.List, error)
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
	// ShareEnvironment writes the workspace's environment name into the collection's own environments folder; a file
	// already there is kept unless overwrite is set (existed then says so). Notes are things to tell the person.
	ShareEnvironment(collection model.ID, name string, overwrite bool) (file string, existed bool, notes []string, err error)
}
