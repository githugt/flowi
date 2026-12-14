// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.BlueprintsBackend = (*Workspace)(nil)

// CustomizeDefault gives a collection its own copy of a built-in default blueprint.
func (b *Workspace) CustomizeDefault(collection model.ID, kind, phase string) (flowi.BlueprintTarget, error) {
	b.guard.Check("CustomizeDefault")
	return b.w().CustomizeDefault(collection, kind, phase)
}

// BlueprintSource is the text of a blueprint, for an editor.
func (b *Workspace) BlueprintSource(t flowi.BlueprintTarget) (string, error) {
	b.guard.Check("BlueprintSource")
	return b.w().BlueprintSource(t)
}

// SaveBlueprintSource writes the edited text of a blueprint, or returns its problems.
func (b *Workspace) SaveBlueprintSource(t flowi.BlueprintTarget, text string) (diag.List, error) {
	b.guard.Check("SaveBlueprintSource")
	return b.w().SaveBlueprintSource(t, text)
}

func (b *Workspace) DeleteBlueprint(t flowi.BlueprintTarget) error {
	b.guard.Check("DeleteBlueprint")
	return b.w().DeleteBlueprint(t)
}

func (b *Workspace) NewFlowFromBlueprint(bp flowi.BlueprintTarget, collection model.ID, path string, values map[string]string) (flowi.FlowTarget, error) {
	b.guard.Check("NewFlowFromBlueprint")
	return b.w().NewFlowFromBlueprint(bp, collection, path, values)
}

func (b *Workspace) CreateHookBlueprint(collection model.ID, path, name, phase string, nodes []model.Node) (flowi.BlueprintTarget, error) {
	b.guard.Check("CreateHookBlueprint")
	return b.w().CreateHookBlueprint(collection, path, name, phase, nodes)
}

func (b *Workspace) CreateBlueprint(flow flowi.FlowTarget, path, name string) (flowi.BlueprintTarget, error) {
	b.guard.Check("CreateBlueprint")
	return b.w().CreateBlueprint(flow, path, name)
}
