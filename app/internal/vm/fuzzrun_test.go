// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"context"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func fuzzEnd(status engine.Status, outputs map[string]any, diags ...diag.Diagnostic) engine.Event {
	return engine.NodeFinished{Path: "fuzz", Node: "fuzz", Type: "fuzz", Status: status, Outputs: outputs, Diags: diags}
}

func TestRunFuzz_Given_a_server_that_breaks_Then_the_cases_and_the_failures_come_back_with_the_draft_that_was_sent(t *testing.T) {
	// Before: fuzzing was a step of a flow only; trying a request's bad inputs meant building a flow around it.
	b := &vmtest.Backend{NextRun: &vmtest.Running{EventList: []engine.Event{
		fuzzEnd(engine.StatusFailed, map[string]any{"cases": 20, "failed": 1, "statuses": map[string]int{"400": 18, "500": 1, "422": 1},
			"failures": []any{map[string]any{"case": "name: 10000 characters", "status": 500, "why": "the server failed (500)"}}}),
	}}}
	req := model.Request{ID: "r1", Path: "orders/create", Name: "Create an order"}

	got, err := vm.RunFuzz(context.Background(), b, "C1", req, 20, "", nil, "", flowi.RunOptions{Env: "staging"})

	if err != nil || got.Cases != 20 || got.Failed != 1 || len(got.Failures) != 1 || got.Failures[0].Case != "name: 10000 characters" || got.Failures[0].Status != 500 {
		t.Fatalf("%+v %v", got, err)
	}
	if len(got.Statuses) != 3 || got.Statuses[0].Status != "400" || got.Statuses[0].Count != 18 {
		t.Fatalf("statuses %+v", got.Statuses)
	}
	step := b.LastTryDraft.Nodes[0]
	if step.Type != "fuzz" || step.Request.Request.ID != "r1" || len(b.LastTryOptions.DraftRequests) != 1 || b.LastTryOptions.Env != "staging" {
		t.Fatalf("draft %+v options %+v", step, b.LastTryOptions)
	}
	if step.Params[0].Value != vm.FuzzNoServerError {
		t.Fatalf("an unknown expectation falls back to the default: %v", step.Params)
	}
}

func TestRunFuzz_Given_a_request_that_cannot_be_fuzzed_Then_the_reason_is_the_problem(t *testing.T) {
	b := &vmtest.Backend{NextRun: &vmtest.Running{EventList: []engine.Event{
		fuzzEnd(engine.StatusError, nil, diag.New(diag.CodeRunFuzzFailed, diag.Location{}, map[string]string{"node": "fuzz", "failed": "0", "cases": "0", "first": "the request has no JSON body"})),
	}}}

	got, err := vm.RunFuzz(context.Background(), b, "C1", model.Request{ID: "r1"}, 0, vm.FuzzRejected, nil, "", flowi.RunOptions{})

	if err != nil || got.Cases != 0 || got.Problem == "" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, p := range b.LastTryDraft.Nodes[0].Params {
		if p.Key == "count" {
			t.Fatal("no count asked for means the step's own default")
		}
	}
}

// Before: the only thing a fuzz could be told was how many bad bodies to send; where they went and what they were was the
// step's own choice, and the person could not see it before it was sent.
func TestRunFuzz_Given_places_Then_the_step_carries_them_and_a_place_that_says_nothing_is_left_out(t *testing.T) {
	b := &vmtest.Backend{NextRun: &vmtest.Running{EventList: []engine.Event{fuzzEnd(engine.StatusPassed, map[string]any{"cases": 3, "planned": 9, "failed": 0})}}}
	places := []vm.FuzzPlace{
		{Path: "owner", Skip: true},
		{Path: "age", Values: []string{"-1", "${long:50}"}, Only: true},
		{Path: "name"}, // nothing to say
	}

	got, err := vm.RunFuzz(context.Background(), b, "C1", model.Request{ID: "r1"}, 3, "", places, "", flowi.RunOptions{})

	if err != nil || got.Cases != 3 || got.Planned != 9 {
		t.Fatalf("%+v %v", got, err)
	}
	var carried []any
	for _, p := range b.LastTryDraft.Nodes[0].Params {
		if p.Key == "places" {
			carried, _ = p.Value.([]any)
		}
	}
	if len(carried) != 2 {
		t.Fatalf("places %v", carried)
	}
	if m := carried[1].(map[string]any); m["path"] != "age" || m["only"] != true || len(m["values"].([]any)) != 2 {
		t.Errorf("%v", m)
	}
}

func TestPlanFuzz_Given_the_plan_the_step_reports_Then_the_fields_and_the_bodies_come_back_and_nothing_is_sent(t *testing.T) {
	b := &vmtest.Backend{NextRun: &vmtest.Running{EventList: []engine.Event{fuzzEnd(engine.StatusPassed, map[string]any{
		"planned": 40,
		"fields":  []any{map[string]any{"path": "age", "kind": "number", "tries": 5}, map[string]any{"path": "name", "kind": "text", "tries": 9}},
		"plan":    []any{map[string]any{"case": "age: null", "path": "age", "what": "null", "shown": "null", "mine": false}, map[string]any{"case": "age: your value", "path": "age", "what": "your value", "shown": "-1", "mine": true}},
	})}}}

	got, err := vm.PlanFuzz(context.Background(), b, "C1", model.Request{ID: "r1"}, []vm.FuzzPlace{{Path: "age", Values: []string{"-1"}}}, flowi.RunOptions{Env: "staging"})

	if err != nil || got.Planned != 40 || len(got.Fields) != 2 || got.Fields[1].Tries != 9 || len(got.Cases) != 2 || !got.Cases[1].Mine || got.Cases[1].Shown != "-1" || got.Problem != "" {
		t.Fatalf("%+v %v", got, err)
	}
	var planOnly bool
	for _, p := range b.LastTryDraft.Nodes[0].Params {
		if p.Key == "plan" {
			planOnly = p.Value == true
		}
	}
	if !planOnly {
		t.Error("the step is told to send nothing")
	}
}

func TestPlanFuzz_Given_a_request_that_cannot_be_fuzzed_Then_the_reason_is_the_problem(t *testing.T) {
	b := &vmtest.Backend{NextRun: &vmtest.Running{EventList: []engine.Event{
		fuzzEnd(engine.StatusError, nil, diag.New(diag.CodeRunFuzzFailed, diag.Location{}, map[string]string{"node": "fuzz", "failed": "0", "cases": "0", "first": "a..b is not a place"})),
	}}}

	got, err := vm.PlanFuzz(context.Background(), b, "C1", model.Request{ID: "r1"}, nil, flowi.RunOptions{})

	if err != nil || got.Problem == "" || len(got.Cases) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestFuzzResultOf_Given_a_failure_with_its_bodies_Then_it_can_be_pasted_as_a_report(t *testing.T) {
	// Before: there was nothing to paste but the case's name.
	ev := engine.NodeFinished{Outputs: map[string]any{"request": "users/create", "cases": 1, "failed": 1, "failures": []any{
		map[string]any{"case": "email: null", "status": 500, "why": "the server failed (500)", "body": `{"email":null}`, "response": "boom"},
	}}}

	got := vm.FuzzResultOf(ev)

	want := "Request: users/create\nBad body: email: null\nResult: the server failed (500)\n\nSent body:\n{\"email\":null}\n\nAnswer:\nboom\n"
	if len(got.Failures) != 1 || got.Failures[0].Report != want || got.Failures[0].Body != `{"email":null}` || got.Failures[0].Response != "boom" {
		t.Fatalf("failures %+v", got.Failures)
	}
}
