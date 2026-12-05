// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestRouteSources_should_list_each_step_that_sends_the_request_with_the_steps_after_it_in_its_list(t *testing.T) {
	// Before: an outcome could only be given an arrow by opening a flow and dragging from its port; nothing could say
	// which steps an arrow from the request's step could lead to.
	pay := sendStep("pay", "r-pay")
	pay.Request.Outcomes = []model.Outcome{{Name: "success"}, {Name: "declined"}}
	c := model.Collection{
		Requests: []model.Request{{ID: "r-pay", Path: "orders/pay"}},
		Flows: []model.Flow{
			{Meta: model.Meta{ID: "F1"}, Path: "checkout", Nodes: []model.Node{{ID: "first"}, pay, {ID: "ship", Name: "Ship"}, {ID: "mail"}}},
			{Meta: model.Meta{ID: "F2", Name: "soak"}, Nodes: []model.Node{{ID: "loop", Body: []model.Node{sendStep("again", "r-pay"), {ID: "done"}}}, {ID: "after"}}},
			{Meta: model.Meta{ID: "F3"}, Path: "other", Nodes: []model.Node{sendStep("x", "r-other")}},
		},
	}

	got := RouteSources(c, "r-pay")

	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	first, second := got[0], got[1]
	if first.Flow != "F1" || first.FlowLabel != "checkout" || first.From.ID != "pay" || !slices.Equal(first.Targets, []RouteStep{{ID: "ship", Name: "Ship"}, {ID: "mail", Name: "mail"}}) {
		t.Fatalf("first %+v", first)
	}
	if second.Flow != "F2" || second.FlowLabel != "soak" || second.From.ID != "again" || !slices.Equal(second.Targets, []RouteStep{{ID: "done", Name: "done"}}) {
		t.Fatalf("a step inside a loop leads only to steps in its own list: %+v", second)
	}
	if !first.Offers("declined") || first.Offers("failure") || !second.Offers("failure") {
		t.Fatalf("a step with outcomes of its own offers only those: %+v / %+v", first.Own, second.Own)
	}
}
