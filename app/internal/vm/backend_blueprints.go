// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// BlueprintsBackend is blueprints and the flows made from them. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type BlueprintsBackend interface {
	NewFlowFromBlueprint(bp flowi.BlueprintTarget, collection model.ID, path string, values map[string]string) (flowi.FlowTarget, error)
	CreateBlueprint(flow flowi.FlowTarget, path, name string) (flowi.BlueprintTarget, error)
	DeleteBlueprint(t flowi.BlueprintTarget) error
	BlueprintSource(t flowi.BlueprintTarget) (string, error)
	CustomizeDefault(collection model.ID, kind, phase string) (flowi.BlueprintTarget, error)
	SaveBlueprintSource(t flowi.BlueprintTarget, text string) (diag.List, error)
	CreateHookBlueprint(collection model.ID, path, name, phase string, nodes []model.Node) (flowi.BlueprintTarget, error)
}
