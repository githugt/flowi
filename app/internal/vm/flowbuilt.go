// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// RequestEdit is a request rewritten for a flow that is being built: a value typed into it is read by name.
type RequestEdit struct {
	Target flowi.RequestTarget
	Was    model.Request // as it is in the file, to put back when the flow cannot be made
	Now    model.Request
}

// CreateFlowBuilt makes the flow at path in collection with the steps, inputs and name of f (a flow a program built,
// such as the chain builder's), writes the requests the flow needs changed, then shows the tree and opens it. It is
// NewFlow and SaveFlow, the writer every flow of the app goes through; open is called with the tree node of the new
// flow and fail with any error.
//
// It is all or nothing: a request that cannot be saved (its file has comments a rewrite would drop, say) puts the ones
// already changed back, and a flow whose steps could not be saved is deleted again, so a failed build leaves no empty
// flow and no changed request behind.
func (ws *Workspace) CreateFlowBuilt(collection model.ID, path string, f model.Flow, edits []RequestEdit, open func(nodeID string), fail func(error)) {
	ws.create(func() (string, error) {
		t, err := ws.b.NewFlow(collection, path)
		if err != nil {
			return "", err
		}
		saved := 0
		undo := func() {
			// Best effort: what failed is the error to report, and the empty file NewFlow made is ours.
			for _, e := range edits[:saved] {
				_ = ws.b.SaveRequest(e.Target, e.Was, false)
			}
			_ = ws.b.DeleteFlow(t)
		}
		for _, e := range edits {
			if err := ws.b.SaveRequest(e.Target, e.Now, false); err != nil {
				undo()
				return "", fmt.Errorf("changing the request %s: %w", e.Now.Path, err)
			}
			saved++
		}
		if err := ws.b.SaveFlow(t, f, false, ""); err != nil {
			undo()
			return "", fmt.Errorf("saving the new flow %s: %w", path, err)
		}
		return "f:" + string(t.Collection) + ":" + string(t.Flow), nil
	}, open, fail)
}
