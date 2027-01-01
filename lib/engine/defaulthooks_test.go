// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/model"
)

// Before: a subscription kept the HTTP hooks it was created with and failed every send with "got 0".
func TestSend_Given_a_subscription_with_the_http_default_hooks_Then_it_is_judged_by_its_outcome(t *testing.T) {
	tr := &scripted{incoming: []string{`{"data":{"tick":1}}`}}
	v := subscription(model.GraphQL{}, func(v *model.RequestVersion) {
		v.Hooks.Post = []model.HookStep{{Inline: blueprint.Default().Body.Nodes}}
	})

	res := sendSubscriptionWith(t, tr, v, nil)

	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

// The seeded check of one kind stands for "it went well" on whatever kind the request is now.
func TestSuitedHooks_Given_another_kinds_seeded_hooks_Then_they_are_the_versions_own(t *testing.T) {
	mine := model.Node{ID: "is-success", Type: "assert", Params: []model.Field{{Key: "check", Value: "response.status == 201"}}}
	chain := HookChain{Post: []HookRef{
		{Step: model.HookStep{Inline: blueprint.Default().Body.Nodes}},
		{Step: model.HookStep{Inline: []model.Node{mine}}},
	}}

	got := chain.suited(model.RequestVersion{GRPC: &model.GRPC{}})

	want := blueprint.DefaultGRPC().Body.Nodes
	if first := got.Post[0].Step.Inline; first[0].Params[0].Value != want[0].Params[0].Value || first[1].Params[0].Value != want[1].Params[0].Value {
		t.Errorf("seeded nodes %+v", first)
	}
	if got.Post[1].Step.Inline[0].Params[0].Value != "response.status == 201" {
		t.Errorf("the user's own check was replaced: %+v", got.Post[1])
	}
	if chain.Post[0].Step.Inline[1].Params[0].Value != blueprint.StatusCheck {
		t.Error("the request's hooks were changed in place")
	}
}
