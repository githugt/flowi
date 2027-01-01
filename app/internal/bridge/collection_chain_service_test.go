// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// chainApp is a shop where get reads an order id and create makes one: the person confirmed that link, and nothing else
// is known about the responses.
func chainApp(t *testing.T) (*bridge.App, *vmtest.Backend, *published) {
	t.Helper()
	v := func(method, url string) []model.RequestVersion {
		return []model.RequestVersion{{Label: "1", Method: method, URL: url}}
	}
	c := vmtest.SampleCollection()
	c.Requests = []model.Request{
		{Meta: model.Meta{ID: "R1", Name: "Create"}, Path: "orders/create", File: "/c/requests/orders/create.req.yaml", Versions: v("POST", "{{env.base_url}}/orders")},
		{Meta: model.Meta{ID: "R2", Name: "Get"}, Path: "orders/get", File: "/c/requests/orders/get.req.yaml", Versions: v("GET", "{{env.base_url}}/orders/{{order_id}}")},
		{Meta: model.Meta{ID: "R3", Name: "Cancel"}, Path: "orders/cancel", File: "/c/requests/orders/cancel.req.yaml", Versions: v("DELETE", "{{env.base_url}}/orders/{{order_id}}")},
	}
	c.Flows = nil
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Links = []flowi.LinkDecision{
		{Request: "orders/get", Input: "order_id", From: "orders/create", Field: "$.id"},
		{Request: "orders/cancel", Input: "order_id", From: "orders/create", Field: "$.id"},
	}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	return app, b, pub
}

func TestCollection_PlanChain_Given_a_confirmed_link_Then_the_plan_has_the_steps_the_flow_text_and_nothing_written(t *testing.T) {
	// Arrange
	app, b, _ := chainApp(t)

	// Act
	plan, err := app.Collection().PlanChain("C1", "R2", bridge.ChainChoices{})

	// Assert
	if err != nil || plan.Blocked != "" || plan.Name != "reach-get" {
		t.Fatalf("plan %+v err %v", plan, err)
	}
	if len(plan.Chain.Steps) != 2 || plan.Chain.Steps[0].Request != "orders/create" || plan.Chain.Steps[1].Request != "orders/get" || !plan.Chain.Steps[1].Goal {
		t.Fatalf("steps %+v", plan.Chain.Steps)
	}
	if !strings.Contains(plan.Source, "with order_id: {{nodes.create.body.id}}") || plan.File != "flows/reach-get.arazzo.yaml" {
		t.Fatalf("source %q file %q", plan.Source, plan.File)
	}
	if b.Called("NewFlow reach-get") || b.Called("SaveFlow") {
		t.Fatalf("a plan must write nothing: %v", b.CallLog())
	}
	// Before: it said to send the requests first even when the link it needed was already known.
	if len(plan.Chain.Notes) != 0 {
		t.Fatalf("notes %v", plan.Chain.Notes)
	}
}

func TestCollection_PlanChain_Given_a_cleanup_chosen_Then_the_delete_runs_last_and_the_writes_are_named(t *testing.T) {
	// Arrange
	app, _, _ := chainApp(t)

	// Act
	plan, err := app.Collection().PlanChain("C1", "R2", bridge.ChainChoices{Cleanups: []string{"orders/cancel"}})

	// Assert
	steps := plan.Chain.Steps
	if err != nil || len(steps) != 3 || !steps[2].Cleanup || steps[2].Request != "orders/cancel" {
		t.Fatalf("steps %+v err %v", steps, err)
	}
	if len(plan.Chain.Writes) != 2 || plan.Chain.Writes[0] != "create" || plan.Chain.Writes[1] != "cancel" {
		t.Fatalf("writes %v", plan.Chain.Writes)
	}
	if !strings.Contains(plan.Source, "id: cancel") {
		t.Fatalf("source %q", plan.Source)
	}
}

func TestCollection_CreateChain_Given_a_cleanup_chosen_Then_it_is_a_clean_up_step_after_what_it_removes(t *testing.T) {
	// Before: it was a request step at the end, skipped when a step failed on the way and unknown to the ledger.
	app, b, _ := chainApp(t)

	err := app.Collection().CreateChain("C1", "R2", bridge.ChainChoices{Cleanups: []string{"orders/cancel"}})

	if err != nil || len(b.SavedFlows) == 0 {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
	nodes := b.SavedFlows[len(b.SavedFlows)-1].Nodes
	want := []model.Field{{Key: "request", Value: "orders/cancel"}, {Key: "with", Value: []model.Field{{Key: "order_id", Value: "{{nodes.create.body.id}}"}}}}
	if len(nodes) != 3 || nodes[1].Type != "cleanup" || nodes[1].ID != "cancel" || !reflect.DeepEqual(nodes[1].Params, want) || nodes[2].ID != "get" {
		t.Fatalf("nodes %+v", nodes)
	}
}

func TestCollection_PlanChain_Given_an_unknown_request_Then_an_error(t *testing.T) {
	// Arrange
	app, _, _ := chainApp(t)

	// Act
	_, err := app.Collection().PlanChain("C1", "nope", bridge.ChainChoices{})

	// Assert
	if err == nil {
		t.Fatal("want an error")
	}
}

func TestCollection_CreateChain_Then_the_flow_is_written_through_the_writer_with_its_with_mappings_and_opened(t *testing.T) {
	// Arrange
	app, b, pub := chainApp(t)

	// Act
	err := app.Collection().CreateChain("C1", "R2", bridge.ChainChoices{})

	// Assert
	if err != nil || !b.Called("NewFlow reach-get") || !b.Called("SaveFlow") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
	saved := b.SavedFlows[len(b.SavedFlows)-1]
	if saved.Name != "reach-get" || len(saved.Nodes) != 2 || saved.Nodes[0].ID != "create" || saved.Nodes[0].Request.Request.ID != "R1" {
		t.Fatalf("saved %+v", saved)
	}
	if with := saved.Nodes[1].Request.With; len(with) != 1 || with[0] != (model.KeyValue{Key: "order_id", Value: "{{nodes.create.body.id}}"}) {
		t.Fatalf("with %+v", with)
	}
	if opened, _ := pub.last["open"].(string); opened != "f:C1:new" {
		t.Fatalf("opened %q", opened)
	}
}

// Before: nothing stopped a flow from being written with an input nobody had chosen a source for.
func TestCollection_CreateChain_Given_an_input_that_waits_for_a_choice_Then_it_is_refused_and_nothing_is_created(t *testing.T) {
	// Arrange
	app, b, _ := chainApp(t)
	b.Links = append(b.Links, flowi.LinkDecision{Request: "orders/get", Input: "order_id", From: "orders/cancel", Field: "$.id"}) // two confirmed sources

	// Act
	err := app.Collection().CreateChain("C1", "R2", bridge.ChainChoices{})

	// Assert
	if err == nil || !strings.Contains(err.Error(), "Choose where") || b.Called("NewFlow reach-get") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
}

func TestCollection_CreateChain_Given_a_name_that_is_taken_Then_the_reason_comes_back_and_nothing_is_created(t *testing.T) {
	// Arrange
	app, b, _ := chainApp(t)
	b.PreviewFailure = diag.List{diag.New(diag.CodeWriteRequestPath, diag.Location{}, map[string]string{"path": "reach-get", "detail": "it already exists"})}.Err()

	// Act
	err := app.Collection().CreateChain("C1", "R2", bridge.ChainChoices{})
	plan, planErr := app.Collection().PlanChain("C1", "R2", bridge.ChainChoices{})

	// Assert
	if err == nil || !strings.Contains(err.Error(), "already exists") || b.Called("NewFlow reach-get") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
	if planErr != nil || !strings.Contains(plan.Blocked, "already exists") {
		t.Fatalf("plan %+v err %v", plan, planErr)
	}
}

func TestCollection_CreateChain_Given_a_failing_save_Then_the_empty_flow_is_removed(t *testing.T) {
	// Arrange
	app, b, pub := chainApp(t)
	b.SaveErr = errors.New("disk full")

	// Act
	err := app.Collection().CreateChain("C1", "R2", bridge.ChainChoices{})

	// Assert
	notice, _ := pub.last["notice"].(bridge.Notice)
	if err != nil || !b.Called("DeleteFlow new") || !strings.Contains(notice.Text, "disk full") {
		t.Fatalf("err %v calls %v notice %+v", err, b.CallLog(), notice)
	}
}

func TestCollection_PlanChain_Given_a_flow_with_the_suggested_name_Then_the_next_free_name_is_suggested(t *testing.T) {
	// Arrange
	app, b, _ := chainApp(t)
	b.Cols[0].Flows = []model.Flow{{Meta: model.Meta{ID: "F9", Name: "reach-get"}, Path: "reach-get"}}

	// Act
	plan, err := app.Collection().PlanChain("C1", "R2", bridge.ChainChoices{})

	// Assert
	if err != nil || plan.Name != "reach-get-2" {
		t.Fatalf("name %q err %v", plan.Name, err)
	}
}
