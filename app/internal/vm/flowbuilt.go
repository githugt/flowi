// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"

	"github.com/githugt/flowi/lib/model"
)

// CreateFlowBuilt makes the flow at path in collection with the steps, inputs and name of f (a flow a program built,
// such as the chain builder's), then shows the tree and opens it. It is NewFlow and SaveFlow, the writer every flow of
// the app goes through; open is called with the tree node of the new flow and fail with any error.
//
// A flow whose steps could not be saved is deleted again, so a failed build leaves no empty flow behind.
func (ws *Workspace) CreateFlowBuilt(collection model.ID, path string, f model.Flow, open func(nodeID string), fail func(error)) {
	ws.create(func() (string, error) {
		t, err := ws.b.NewFlow(collection, path)
		if err != nil {
			return "", err
		}
		if err := ws.b.SaveFlow(t, f, false, ""); err != nil {
			// Best effort: the empty file NewFlow made is ours, and the save error is the one to report.
			_ = ws.b.DeleteFlow(t)
			return "", fmt.Errorf("saving the new flow %s: %w", path, err)
		}
		return "f:" + string(t.Collection) + ":" + string(t.Flow), nil
	}, open, fail)
}
