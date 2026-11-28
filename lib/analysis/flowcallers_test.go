// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// flowsFixture is a collection "shop" with a flow "token" that "checkout" calls as a subflow step, that the collection's
// post hook runs, and a second collection "ops" that depends on shop and calls it too.
func flowsFixture() ([]model.Collection, FlowTarget) {
	token := model.Flow{Meta: model.Meta{ID: "FTOKEN", Name: "Get token"}, Path: "token", File: "/shop/flows/token.arazzo.yaml"}
	checkout := model.Flow{Meta: model.Meta{ID: "FCHECK", Name: "Happy checkout"}, Path: "checkout", File: "/shop/flows/checkout.arazzo.yaml", Nodes: []model.Node{
		{ID: "t", Name: "Sign in", Type: "subflow", Subflow: &model.SubflowCall{Flow: model.Ref{ID: "FTOKEN", Path: "token"}}},
	}}
	shop := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "COLSHOP", Name: "Shop"}, File: "/shop/collection.yaml",
		Hooks: model.Hooks{Post: []model.HookStep{{Flow: &model.Ref{ID: "FTOKEN", Path: "token"}}}}}, Flows: []model.Flow{token, checkout}}
	ops := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "COLOPS", Name: "Ops"}, DependsOn: []model.Dependency{{Name: "shop", ID: "COLSHOP"}}},
		Flows: []model.Flow{{Meta: model.Meta{ID: "FOPS"}, Path: "nightly", File: "/ops/flows/nightly.arazzo.yaml", Nodes: []model.Node{
			{ID: "s", Type: "subflow", Subflow: &model.SubflowCall{Flow: model.Ref{Collection: "shop", ID: "FTOKEN"}}},
			{ID: "self", Type: "subflow", Subflow: &model.SubflowCall{Flow: model.Ref{ID: "FOPS"}}},
		}}}}
	return []model.Collection{shop, ops}, FlowTarget{Collection: "COLSHOP", Flow: "FTOKEN"}
}

func TestFlowCallers_Given_a_flow_run_by_flows_and_a_hook_Then_each_is_listed_with_the_names_a_person_gave(t *testing.T) {
	// Before: nothing could tell a delete that a flow was in use, so every caller then failed with FLW-REF-002.
	cs, token := flowsFixture()

	got := FlowCallers(cs, []FlowTarget{token})[token]

	var subflow, hook, other bool
	for _, c := range got {
		subflow = subflow || (c.Flow == "checkout" && c.FlowName == "Happy checkout" && c.Node == "t" && c.StepName == "Sign in")
		hook = hook || (c.Node == "" && c.HookPhase == "post" && c.HookOf == "collection Shop")
		other = other || (c.Collection == "Ops" && c.Flow == "nightly" && c.Node == "s")
	}
	if len(got) != 3 || !subflow || !hook || !other {
		t.Fatalf("got %+v: want the checkout step, the collection's post hook and the Ops step", got)
	}
}

func TestFlowCallers_Given_a_flow_nothing_runs_Then_it_has_no_entry(t *testing.T) {
	cs, _ := flowsFixture()
	lonely := FlowTarget{Collection: "COLSHOP", Flow: "FCHECK"}

	got := FlowCallers(cs, []FlowTarget{lonely, {Collection: "COLSHOP", Flow: "NOPE"}})

	if len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}
