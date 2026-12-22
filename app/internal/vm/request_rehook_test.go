// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// seededGet is an HTTP request as a new one is: with the built-in hooks.
func seededGet() model.Request {
	return model.Request{
		Meta:     model.Meta{ID: "r1"},
		Path:     "ping",
		Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "https://api.example.com/ping"}},
		Hooks:    model.Hooks{Post: []model.HookStep{{Inline: blueprint.Default().Body.Nodes}}},
	}
}

// Before: switching a request to gRPC kept the hook that fails it unless the HTTP status is 2xx.
func TestSwitchType_Given_the_seeded_hooks_When_switched_and_switched_back_Then_they_follow_the_type(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{{}}}
	r := vm.NewRequest(b, vmtest.SyncWorker(), model.Collection{}, seededGet())

	_, err := r.SwitchType(vm.TypeGRPC)

	if err != nil {
		t.Fatal(err)
	}
	post := r.Hooks().Post
	if len(r.Hooks().Pre) != 1 || len(post) != 1 || post[0].Inline[1].Params[0].Value != `code == "OK"` {
		t.Fatalf("hooks %+v", r.Hooks())
	}

	_, err = r.SwitchType(vm.TypeHTTP)

	if err != nil || len(r.Hooks().Pre) != 0 || r.Hooks().Post[0].Inline[1].Params[0].Value != blueprint.StatusCheck {
		t.Fatalf("err %v, hooks %+v", err, r.Hooks())
	}
}
