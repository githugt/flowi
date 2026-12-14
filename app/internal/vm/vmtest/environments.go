// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.EnvironmentsBackend, over the state in Backend.

// DeleteEnvironment removes the environment file from the fake's workspace.
func (f *Backend) DeleteEnvironment(file string) error {
	f.record("DeleteEnvironment " + file)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return err
	}
	for ci := range f.Cols {
		f.Cols[ci].Environments = slices.DeleteFunc(slices.Clone(f.Cols[ci].Environments), func(e model.Environment) bool { return e.File == file })
	}
	return nil
}

// EnvironmentImpact returns what EnvImpacts holds for the file: nothing named when it holds nothing.
func (f *Backend) EnvironmentImpact(file string) (flowi.EnvImpact, error) {
	f.record("EnvironmentImpact " + file)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.EnvImpacts[file], nil
}

// Environments are the environments of the fake's collections, each file
// once (the real workspace shares one set between all collections).
func (f *Backend) Environments() []model.Environment {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var out []model.Environment
	for _, c := range f.Cols {
		for _, e := range c.Environments {
			if !slices.ContainsFunc(out, func(x model.Environment) bool { return x.File == e.File }) {
				out = append(out, e)
			}
		}
	}
	return out
}

func (f *Backend) NewEnvironment(name string) (string, error) {
	f.record("NewEnvironment " + name)
	if f.NewErr != nil {
		return "", f.NewErr
	}
	return "/d/" + name + ".yaml", nil
}

func (f *Backend) SaveEnvironment(e model.Environment, _ bool) error {
	f.record("SaveEnvironment")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SavedEnvs = append(f.SavedEnvs, e)
	return f.SaveErr
}

// SetEnvironmentGroups makes groups the groups of the environments of the fake's collections that files name, as the
// real workspace does: a file the fake does not hold is an error and nothing changes. SaveErr is returned in its place
// when set.
func (f *Backend) SetEnvironmentGroups(files []string, groups []string, _ bool) error {
	f.record("SetEnvironmentGroups " + strings.Join(groups, "+"))
	return f.editEnvironments(files, func(e *model.Environment) { e.Groups = model.NormaliseGroups(groups) })
}

// SetEnvironmentColour marks the environments that files name with colour, as SetEnvironmentGroups does for groups.
func (f *Backend) SetEnvironmentColour(files []string, colour string, _ bool) error {
	f.record("SetEnvironmentColour " + colour)
	return f.editEnvironments(files, func(e *model.Environment) { e.Colour = colour })
}

// EnvironmentGroups are the groups made on their own and the ones the fake's environments name.
func (f *Backend) EnvironmentGroups() []string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.environmentGroups()
}

// AddEnvironmentGroup makes an empty group, refusing a name that cannot be one or that is taken.
func (f *Backend) AddEnvironmentGroup(name string) error {
	f.record("AddEnvironmentGroup " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.checkNewGroup(name); err != nil {
		return err
	}
	f.EnvGroups = append(f.EnvGroups, name)
	return nil
}

// RenameEnvironmentGroup renames a group and moves its environments, as the real workspace does.
func (f *Backend) RenameEnvironmentGroup(from, to string, _ bool) error {
	f.record("RenameEnvironmentGroup " + from + " " + to)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if from == "" || !slices.Contains(f.environmentGroups(), from) {
		return errors.New("there is no such group")
	}
	if err := f.checkNewGroup(to); err != nil {
		return err
	}
	f.regroup(from, func(groups []string) []string {
		return append(slices.DeleteFunc(groups, func(g string) bool { return g == from }), to)
	})
	f.EnvGroups = append(slices.DeleteFunc(f.EnvGroups, func(g string) bool { return g == from }), to)
	return nil
}

// DeleteEnvironmentGroup removes a group and puts its environments in the default group.
func (f *Backend) DeleteEnvironmentGroup(name string, _ bool) error {
	f.record("DeleteEnvironmentGroup " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if name == "" || !slices.Contains(f.environmentGroups(), name) {
		return errors.New("there is no such group")
	}
	f.regroup(name, func(groups []string) []string {
		return slices.DeleteFunc(groups, func(g string) bool { return g == name })
	})
	f.EnvGroups = slices.DeleteFunc(f.EnvGroups, func(g string) bool { return g == name })
	return nil
}

func (f *Backend) CollectionEnvironments(collection model.ID) ([]model.Environment, diag.List, error) {
	f.record("CollectionEnvironments " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.CollEnvs[collection]), nil, nil
}

// ShareEnvironment says the collections in SharedEnvs already hold the environment.
func (f *Backend) ShareEnvironment(collection model.ID, name string, overwrite bool) (string, bool, []string, error) {
	f.record(fmt.Sprintf("ShareEnvironment %s %s %t", collection, name, overwrite))
	file := "/c/environments/" + name + ".yaml"
	if f.SharedEnvs[collection] && !overwrite {
		return file, true, nil, nil
	}
	return file, false, f.ShareNotes, nil
}
