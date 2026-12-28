// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestRequestService_Fuzz_Given_an_open_request_Then_it_sends_the_request_as_it_is_now_and_returns_the_findings(t *testing.T) {
	// Before: a request's bad inputs could only be tried by building a flow with a fuzz step.
	reqs, v, _, _, b := openLoginWith(t)
	b.NextRun = &vmtest.Running{EventList: []engine.Event{
		engine.NodeFinished{Path: "fuzz", Node: "fuzz", Type: "fuzz", Status: engine.StatusPassed, Outputs: map[string]any{"cases": 20, "failed": 0, "statuses": map[string]int{"400": 20}}},
	}}

	got, err := reqs.Fuzz(v.Node, 20, "rejected", nil, false)

	if err != nil || got.Cases != 20 || got.Failed != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	step := b.LastTryDraft.Nodes[0]
	if step.Type != "fuzz" || len(b.LastTryOptions.DraftRequests) != 1 || b.LastTryOptions.DraftRequests[0].Name != "Login" {
		t.Fatalf("draft %+v options %+v", step, b.LastTryOptions)
	}
}

func TestRequestService_Fuzz_Given_a_protected_environment_When_not_confirmed_Then_it_asks_and_nothing_is_sent(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Environments = []model.Environment{{Meta: model.Meta{Name: "staging"}, File: "/e/staging.yaml", Protected: true}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	var node bridge.TreeNode
	for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children {
		for _, ch := range n.Children {
			if ch.Label == "Login" {
				node = ch
			}
		}
	}
	reqs := app.Requests()
	if _, err := reqs.Open(node.ID); err != nil {
		t.Fatal(err)
	}

	got, err := reqs.Fuzz(node.ID, 20, "", nil, false)

	if err != nil || !strings.Contains(got.Ask, "staging is a protected environment") || b.Called("TryFlow") {
		t.Fatalf("%+v %v, sent %v", got, err, b.Called("TryFlow"))
	}
}

func TestRequestService_FuzzPlan_Given_an_open_request_Then_it_plans_without_sending_and_needs_no_confirmation_in_a_protected_environment(t *testing.T) {
	// Before: nothing said what a fuzz would send until it had sent it.
	reqs, v, _, _, b := openLoginWith(t)
	b.NextRun = &vmtest.Running{EventList: []engine.Event{
		engine.NodeFinished{Path: "fuzz", Node: "fuzz", Type: "fuzz", Status: engine.StatusPassed, Outputs: map[string]any{
			"planned": 12, "fields": []any{map[string]any{"path": "email", "kind": "text", "tries": 12}}, "plan": []any{}}},
	}}

	got, err := reqs.FuzzPlan(v.Node, []vm.FuzzPlace{{Path: "email", Values: []string{"x"}}})

	if err != nil || got.Planned != 12 || len(got.Fields) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	step := b.LastTryDraft.Nodes[0]
	if step.Type != "fuzz" || len(step.Params) < 2 {
		t.Fatalf("step %+v", step)
	}
}
