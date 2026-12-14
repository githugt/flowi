// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"fmt"
	"maps"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.BlueprintsBackend, over the state in Backend.

func (f *Backend) NewFlowFromBlueprint(bp flowi.BlueprintTarget, collection model.ID, path string, values map[string]string) (flowi.FlowTarget, error) {
	call := "NewFlowFromBlueprint " + string(bp.Blueprint) + " " + path
	for _, k := range slices.Sorted(maps.Keys(values)) {
		call += " " + k + "=" + values[k]
	}
	f.record(call)
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	return flowi.FlowTarget{Collection: collection, Flow: "new"}, nil
}

func (f *Backend) CreateBlueprint(flow flowi.FlowTarget, path, name string) (flowi.BlueprintTarget, error) {
	f.record("CreateBlueprint " + string(flow.Flow) + " " + path + " " + name)
	if f.NewErr != nil {
		return flowi.BlueprintTarget{}, f.NewErr
	}
	return flowi.BlueprintTarget{Collection: flow.Collection, Blueprint: "new"}, nil
}

func (f *Backend) CreateHookBlueprint(collection model.ID, path, name, phase string, nodes []model.Node) (flowi.BlueprintTarget, error) {
	f.record(fmt.Sprintf("CreateHookBlueprint %s %s %s %s %d", collection, path, name, phase, len(nodes)))
	if f.NewErr != nil {
		return flowi.BlueprintTarget{}, f.NewErr
	}
	return flowi.BlueprintTarget{Collection: collection, Blueprint: "new"}, nil
}

// CustomizeDefault records the call and returns a target named after the default.
func (f *Backend) CustomizeDefault(collection model.ID, kind, phase string) (flowi.BlueprintTarget, error) {
	f.record(fmt.Sprintf("CustomizeDefault %s %s %s", collection, kind, phase))
	return flowi.BlueprintTarget{Collection: collection, Blueprint: model.ID(kind + "-" + phase)}, f.NewErr
}

// BlueprintSource returns BlueprintText, the text SaveBlueprintSource last stored.
func (f *Backend) BlueprintSource(t flowi.BlueprintTarget) (string, error) {
	f.record("BlueprintSource " + string(t.Blueprint))
	return f.BlueprintText, f.NewErr
}

// SaveBlueprintSource stores text as BlueprintText, or returns BlueprintDiags when they hold errors.
func (f *Backend) SaveBlueprintSource(t flowi.BlueprintTarget, text string) (diag.List, error) {
	f.record("SaveBlueprintSource " + string(t.Blueprint))
	if f.BlueprintDiags.HasErrors() || f.NewErr != nil {
		return f.BlueprintDiags, f.NewErr
	}
	f.BlueprintText = text
	return nil, nil
}

func (f *Backend) DeleteBlueprint(t flowi.BlueprintTarget) error {
	f.record("DeleteBlueprint " + string(t.Blueprint))
	return f.NewErr
}
