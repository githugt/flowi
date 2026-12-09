// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func builtFlow() model.Flow {
	return model.Flow{Meta: model.Meta{Name: "reach-verify"}, Nodes: []model.Node{
		{ID: "login", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}}},
		{ID: "verify", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R2", Path: "auth/verify"}, With: []model.KeyValue{{Key: "token", Value: "{{nodes.login.body.token}}"}}}},
	}}
}

func TestWorkspaceVM_CreateFlowBuilt_should_create_save_the_steps_and_open_the_flow(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	ws, w := loadedWorkspace(t, b)
	var opened string

	// Act
	ws.CreateFlowBuilt("C1", "reach-verify", builtFlow(), nil, func(id string) { opened = id }, nil)
	w.Wait()

	// Assert
	if !b.Called("NewFlow reach-verify") || !b.Called("SaveFlow") || opened != "f:C1:new" {
		t.Fatalf("calls %v, opened %q", b.CallLog(), opened)
	}
	if len(b.SavedFlows) != 1 || len(b.SavedFlows[0].Nodes) != 2 || b.SavedFlows[0].Nodes[1].Request.With[0].Value != "{{nodes.login.body.token}}" {
		t.Fatalf("saved %+v", b.SavedFlows)
	}
}

// Before: nothing created a flow with its steps in one go, so a flow that could not be filled in was left behind empty.
func TestWorkspaceVM_CreateFlowBuilt_Given_a_save_that_fails_Then_the_empty_flow_is_deleted_and_the_error_reported(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, SaveErr: errBoom}
	ws, w := loadedWorkspace(t, b)
	var got error

	// Act
	ws.CreateFlowBuilt("C1", "reach-verify", builtFlow(), nil, func(string) { t.Fatal("opened") }, func(err error) { got = err })
	w.Wait()

	// Assert
	if !b.Called("DeleteFlow new") || !errors.Is(got, errBoom) {
		t.Fatalf("calls %v, err %v", b.CallLog(), got)
	}
}

func TestWorkspaceVM_CreateFlowBuilt_Given_a_name_that_is_taken_Then_nothing_is_saved(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, NewErr: errBoom}
	ws, w := loadedWorkspace(t, b)
	var got error

	// Act
	ws.CreateFlowBuilt("C1", "reach-verify", builtFlow(), nil, func(string) { t.Fatal("opened") }, func(err error) { got = err })
	w.Wait()

	// Assert
	if b.Called("SaveFlow") || !errors.Is(got, errBoom) {
		t.Fatalf("calls %v, err %v", b.CallLog(), got)
	}
}

// Before: building a flow never changed a request, so there was nothing to put back when it failed.
func TestWorkspaceVM_CreateFlowBuilt_Given_requests_to_change_and_a_flow_that_will_not_save_Then_the_requests_are_put_back(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, SaveFlowErr: errBoom}
	ws, w := loadedWorkspace(t, b)
	target := flowi.RequestTarget{Collection: "C1", Request: "R2"}
	edit := vm.RequestEdit{Target: target, Was: model.Request{Path: "users/get"}, Now: model.Request{Path: "users/get", Default: "1"}}
	var got error

	// Act
	ws.CreateFlowBuilt("C1", "reach-verify", builtFlow(), []vm.RequestEdit{edit}, func(string) { t.Fatal("opened") }, func(err error) { got = err })
	w.Wait()

	// Assert
	if !errors.Is(got, errBoom) || !b.Called("DeleteFlow new") || len(b.Saved) != 2 || b.Saved[1].Default != "" {
		t.Fatalf("saved %+v, calls %v, err %v", b.Saved, b.CallLog(), got)
	}
}
