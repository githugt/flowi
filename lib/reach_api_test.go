// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// reachCollection adds, to the demo collection whose auth/login extracts token, create-order (reads token, extracts order_id) and get-order (reads
// order_id and token) to the demo collection and returns its id.
func reachCollection(t *testing.T, w *Workspace) model.ID {
	t.Helper()
	col := w.Collections().List()[0].Manifest.ID
	add := func(path string, v model.RequestVersion) {
		target, err := w.Requests().New(col, path)
		if err != nil {
			t.Fatal(err)
		}
		r := requestOf(t, w, target)
		v.Label = r.Versions[0].Label
		r.Versions[0], r.Default = v, ""
		if err := w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
			t.Fatal(err)
		}
	}
	add("shop/create-order", model.RequestVersion{Method: "POST", URL: "{{env.base_url}}/orders", Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{with.token}}"}},
		Extract: []model.Extraction{{Name: "order_id", From: "body", Path: "$.id"}}})
	add("shop/get-order", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/orders/{{with.order_id}}", Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{with.token}}"}, {Key: "X-Trace", Value: "{{with.trace}}"}}})
	return col
}

func TestPlanReach_should_order_the_requests_that_make_the_values_a_request_reads(t *testing.T) {
	w := demoWorkspace(t)
	col := reachCollection(t, w)

	plan, err := w.Flows().PlanReach(col, "shop/get-order")

	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, s := range plan.Steps {
		order = append(order, s.Request)
	}
	if want := []string{"auth/login", "shop/create-order", "shop/get-order"}; !slices.Equal(order, want) {
		t.Fatalf("steps %v, want %v", order, want)
	}
	last := plan.Steps[2]
	got := map[string]string{}
	for _, in := range last.Inputs {
		got[in.Name] = in.Expr
	}
	if got["order_id"] != "{{nodes.create_order.order_id}}" || got["token"] != "{{nodes.login.token}}" || got["trace"] != "{{inputs.trace}}" {
		t.Errorf("inputs of the goal: %v", got)
	}
	if !slices.Equal(plan.FlowInputs, []string{"email", "trace"}) || plan.Name != "reach-get-order" {
		t.Errorf("flow inputs %v name %q: only the values nothing makes are asked for", plan.FlowInputs, plan.Name)
	}
	// Before (the app's chain dialog): a login is a POST, so every chain warned that it "writes data".
	if plan.Steps[0].Writes != "" || plan.Steps[1].Writes == "" || plan.Steps[2].Writes != "" {
		t.Errorf("writes: login %q create-order %q get-order %q", plan.Steps[0].Writes, plan.Steps[1].Writes, plan.Steps[2].Writes)
	}
}

func TestCreateReach_should_write_a_flow_that_validates_and_not_reuse_a_taken_name(t *testing.T) {
	w := demoWorkspace(t)
	col := reachCollection(t, w)
	plan, err := w.Flows().PlanReach(col, "shop/get-order")
	if err != nil {
		t.Fatal(err)
	}

	target, err := w.Flows().CreateReach(plan)
	again, errAgain := w.Flows().PlanReach(col, "get-order") // by name too

	if err != nil || errAgain != nil {
		t.Fatalf("%v %v", err, errAgain)
	}
	_, f, err := w.flowFor(target)
	if err != nil || len(f.Nodes) != 3 || f.Nodes[2].Request == nil || len(f.Nodes[2].Request.With) != 3 || len(f.Inputs) != 2 || f.Inputs[1].Name != "trace" {
		t.Fatalf("flow %+v err %v", f, err)
	}
	if again.Name != "reach-get-order-2" {
		t.Errorf("second plan named %q", again.Name)
	}
	if diags := w.Maintenance().Validate(); diags.HasErrors() {
		t.Fatalf("errors after creating: %v", diags)
	}
}

func TestPlanReach_Given_requests_that_need_each_other_Then_the_cycle_is_noted_and_the_value_asked_for(t *testing.T) {
	w := demoWorkspace(t)
	col := w.Collections().List()[0].Manifest.ID
	for path, v := range map[string]model.RequestVersion{
		"a": {Method: "GET", URL: "{{env.base_url}}/a/{{with.b}}", Extract: []model.Extraction{{Name: "a", From: "body", Path: "$.a"}}},
		"b": {Method: "GET", URL: "{{env.base_url}}/b/{{with.a}}", Extract: []model.Extraction{{Name: "b", From: "body", Path: "$.b"}}},
	} {
		target, err := w.Requests().New(col, path)
		if err != nil {
			t.Fatal(err)
		}
		r := requestOf(t, w, target)
		v.Label = r.Versions[0].Label
		r.Versions[0] = v
		if err := w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
			t.Fatal(err)
		}
	}

	plan, err := w.Flows().PlanReach(col, "a")

	if err != nil || len(plan.Steps) != 2 || len(plan.Notes) != 1 || !strings.Contains(plan.Notes[0], "itself") {
		t.Fatalf("plan %+v err %v", plan, err)
	}
}

func TestPlanReach_Given_an_unknown_request_Then_FLW_REQ_001(t *testing.T) {
	w := demoWorkspace(t)

	_, err := w.Flows().PlanReach(w.Collections().List()[0].Manifest.ID, "nope")

	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err %v", err)
	}
}
