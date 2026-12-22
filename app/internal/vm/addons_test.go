// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// A negative test expects a refusal, so the check that the request succeeded goes; the log line and the user's own
// checks stay.
func TestHookEditor_InsertBlueprint_Given_a_negative_test_Then_the_success_check_is_replaced(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Requests[0].Hooks = model.Hooks{Post: []model.HookStep{{Inline: blueprint.Default().Body.Nodes}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	req := vm.NewRequest(b, vmtest.SyncWorker(), c, c.Requests[0])
	ws := vm.NewWorkspace(b, vmtest.SyncWorker())
	e := vm.NewHookEditor(b, vmtest.SyncWorker(), req)
	for _, bp := range vm.HookBlueprints(ws) {
		if bp.Path == "add-ons/not-found" {
			e.InsertBlueprint(bp)
		}
	}

	var ids []string
	for _, n := range e.Doc(vm.PhasePost).Draft().Nodes {
		ids = append(ids, n.ID)
	}
	if len(ids) != 2 || ids[0] != "response" || ids[1] != "is-not-found" {
		t.Fatalf("post hooks %v", ids)
	}
}
