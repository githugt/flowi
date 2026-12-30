// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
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

func TestRequestService_Fuzz_Given_a_protected_environment_When_confirmed_Then_it_sends(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Environments = []model.Environment{{Meta: model.Meta{Name: "staging"}, File: "/e/staging.yaml", Protected: true}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	b.NextRun = &vmtest.Running{EventList: []engine.Event{
		engine.NodeFinished{Path: "fuzz", Node: "fuzz", Type: "fuzz", Status: engine.StatusPassed, Outputs: map[string]any{"cases": 5, "failed": 0}},
	}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	node := findRequestNode(t, app, "Login")
	if _, err := app.Requests().Open(node); err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := app.Requests().Fuzz(node, 5, "", nil, true)

	// Assert
	if err != nil || got.Ask != "" || got.Cases != 5 || !b.Called("TryFlow") || b.LastTryOptions.Env != "staging" {
		t.Fatalf("%+v %v, env %q", got, err, b.LastTryOptions.Env)
	}
}

func TestRequestService_Fuzz_Given_the_request_is_not_open_Then_it_says_so_and_sends_nothing(t *testing.T) {
	reqs, _, _, _, b := openLoginWith(t)

	_, fuzzErr := reqs.Fuzz("r:nowhere", 5, "", nil, true)
	_, planErr := reqs.FuzzPlan("r:nowhere", nil)

	if fuzzErr == nil || planErr == nil || !strings.Contains(fuzzErr.Error(), "not open") || b.Called("TryFlow") {
		t.Fatalf("fuzz %v, plan %v, sent %v", fuzzErr, planErr, b.Called("TryFlow"))
	}
}

func TestRequestService_Fuzz_Given_one_is_running_Then_a_second_is_refused_and_CancelFuzz_aborts_the_one_in_flight(t *testing.T) {
	// Arrange
	reqs, v, _, _, b := openLoginWith(t)
	var second error
	var live bool
	b.RunFor = func(flowi.RunOptions) (*vmtest.Running, error) {
		_, second = reqs.Fuzz(v.Node, 5, "", nil, true) // the person pressed Fuzz again
		reqs.CancelFuzz(v.Node)
		live = b.LastTryContext.Err() == nil
		return &vmtest.Running{EventList: []engine.Event{
			engine.NodeFinished{Path: "fuzz", Node: "fuzz", Type: "fuzz", Status: engine.StatusCancelled, Outputs: map[string]any{"cases": 1, "failed": 0}},
		}}, nil
	}

	// Act
	_, first := reqs.Fuzz(v.Node, 5, "", nil, true)
	cancelled := b.LastTryContext.Err() != nil
	reqs.CancelFuzz(v.Node) // nothing runs any more: harmless

	// Assert
	if second == nil || !strings.Contains(second.Error(), "already being fuzzed") {
		t.Fatalf("second %v", second)
	}
	if live || !cancelled {
		t.Errorf("the context was live=%v after CancelFuzz, cancelled=%v after the run", live, cancelled)
	}
	_ = first // a cancelled fuzz may answer with what it found or an error: both are fine, it must not hang
}

// findRequestNode is the tree row of the request called label in the sample collection.
func findRequestNode(t *testing.T, app *bridge.App, label string) string {
	t.Helper()
	for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children {
		for _, c := range n.Children {
			if c.Label == label {
				return c.ID
			}
		}
	}
	t.Fatalf("no request called %s", label)
	return ""
}
