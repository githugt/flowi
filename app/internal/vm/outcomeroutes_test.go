// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func sendStep(id, request string) model.Node {
	return model.Node{ID: id, Name: id, Request: &model.RequestCall{Request: model.Ref{ID: model.ID(request)}}}
}

// Before: where an outcome leads was only visible on the canvas or in the Used by tab, and a rule nothing used said nothing.
func TestOutcomeRoutes_should_list_the_arrows_that_leave_each_outcome_of_a_request(t *testing.T) {
	pay := sendStep("pay", "r-pay")
	next := model.Node{ID: "ship", Name: "ship"}
	soldOut := model.Node{ID: "sorry", Name: "sorry", AfterOutcome: []string{"pay:out-of-stock"}}
	alert := model.Node{ID: "alert", Name: "alert", AfterFailureOf: []string{"pay"}}
	c := model.Collection{
		Requests: []model.Request{{ID: "r-pay", Path: "orders/pay"}},
		Flows:    []model.Flow{{Path: "checkout", Nodes: []model.Node{pay, next, soldOut, alert}}},
	}

	got := OutcomeRoutes(c, "r-pay")

	want := []OutcomeRoute{
		{Outcome: "success", Flow: "checkout", From: "pay", To: "ship"},
		{Outcome: "out-of-stock", Flow: "checkout", From: "pay", To: "sorry"},
		{Outcome: "failure", Flow: "checkout", From: "pay", To: "alert"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestOutcomeRoutes_Given_the_request_is_named_by_path_and_inside_a_container_Then_it_is_found(t *testing.T) {
	step := model.Node{ID: "pay", Request: &model.RequestCall{Request: model.Ref{Path: "orders/pay"}}}
	after := model.Node{ID: "done", Needs: []string{"pay"}}
	c := model.Collection{
		Requests: []model.Request{{ID: "r-pay", Path: "orders/pay"}},
		Flows:    []model.Flow{{Name: "soak", Nodes: []model.Node{{ID: "loop", Body: []model.Node{step, after}}}}},
	}

	got := OutcomeRoutes(c, "r-pay")

	if len(got) != 1 || got[0].Outcome != "success" || got[0].Flow != "soak" || got[0].To != "done" {
		t.Fatalf("got %+v", got)
	}
}

func TestOutcomeRoutes_Given_a_step_with_outcomes_of_its_own_Then_only_the_ones_it_names_lead_on(t *testing.T) {
	step := sendStep("pay", "r-pay")
	step.Request.Outcomes = []model.Outcome{{Name: "success"}}
	ok := model.Node{ID: "ok", Needs: []string{"pay"}}
	bad := model.Node{ID: "bad", AfterFailureOf: []string{"pay"}}
	c := model.Collection{Flows: []model.Flow{{Path: "f", Nodes: []model.Node{step, ok, bad}}}}

	got := OutcomeRoutes(c, "r-pay")

	if len(got) != 1 || got[0].Outcome != "success" {
		t.Fatalf("got %+v", got)
	}
}

func TestOutcomeRoutes_Given_no_flow_sends_the_request_Then_there_are_no_routes(t *testing.T) {
	c := model.Collection{Flows: []model.Flow{{Path: "f", Nodes: []model.Node{sendStep("a", "other")}}}}

	if got := OutcomeRoutes(c, "r-pay"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}
