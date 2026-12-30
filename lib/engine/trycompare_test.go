// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
)

func tryOf(id string, branches ...model.Branch) model.Node {
	return model.Node{ID: id, Type: "try", Branches: branches}
}

func failingCheck(id string) model.Node { return flowNode(id, "assert", "check", "1 == 2") }

func TestTry_Given_a_failing_step_and_a_catch_lane_Then_the_flow_passes_and_catch_runs(t *testing.T) {
	f := newFixture(t)
	fl := f.addFlow("try-catch", tryOf("guard",
		model.Branch{ID: "try", Nodes: []model.Node{failingCheck("boom")}},
		model.Branch{ID: "catch", Nodes: []model.Node{setValues("handled", model.SetValue{Name: "seen", Value: "yes"})}},
		model.Branch{ID: "finally", Nodes: []model.Node{setValues("tidy", model.SetValue{Name: "done", Value: "yes"})}},
	), flowNode("after", "assert", "check", "vars.seen == 'yes' && vars.done == 'yes'"))

	events, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	guard, _ := finishedNode(events, "guard")
	if res.Status != StatusPassed || guard.Outputs["caught"] != true || guard.Outputs["branch"] != "catch" || guard.Outputs["error"] == "" {
		t.Fatalf("flow %s, guard %v %v", res.Status, guard.Status, guard.Outputs)
	}
}

func TestTry_Given_a_failing_step_and_no_catch_lane_Then_the_flow_fails_and_finally_still_runs(t *testing.T) {
	f := newFixture(t)
	fl := f.addFlow("try-only", tryOf("guard",
		model.Branch{ID: "try", Nodes: []model.Node{failingCheck("boom")}},
		model.Branch{ID: "finally", Nodes: []model.Node{setValues("tidy", model.SetValue{Name: "done", Value: "yes"})}},
	))

	events, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	_, ranFinally := finishedNode(events, "guard/finally/tidy")
	guard, _ := finishedNode(events, "guard")
	if res.Status == StatusPassed || guard.Status == StatusPassed {
		t.Fatalf("flow %s, guard %s: an unhandled failure must stay a failure", res.Status, guard.Status)
	}
	if !ranFinally {
		names := []string{}
		for _, ev := range events {
			if nf, ok := ev.(NodeFinished); ok {
				names = append(names, nf.Path)
			}
		}
		t.Fatalf("finally did not run; nodes finished: %v", names)
	}
}

func TestTry_Given_a_passing_try_lane_Then_catch_does_not_run(t *testing.T) {
	f := newFixture(t)
	p := newProbe()
	fl := f.addFlow("try-ok", tryOf("guard",
		model.Branch{ID: "try", Nodes: []model.Node{setValues("fine", model.SetValue{Name: "a", Value: "1"})}},
		model.Branch{ID: "catch", Nodes: []model.Node{probeNode("never")}},
	))

	events, res := runFlow(testCtx(t), t, p.deps(f.deps()), f.runInput(fl))

	guard, _ := finishedNode(events, "guard")
	if res.Status != StatusPassed || p.starts["guard/catch/never"] != 0 || guard.Outputs["caught"] != false {
		t.Fatalf("flow %s, outputs %v, probe %v", res.Status, guard.Outputs, p)
	}
}

func TestTry_Given_an_empty_catch_lane_Then_the_failure_is_swallowed_and_the_flow_passes(t *testing.T) {
	// Arrange
	f := newFixture(t)
	fl := f.addFlow("try-swallow", tryOf("guard",
		model.Branch{ID: "try", Nodes: []model.Node{failingCheck("boom")}},
		model.Branch{ID: "catch"},
	), setValues("after", model.SetValue{Name: "seen", Value: "yes"}))

	// Act
	events, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	// Assert
	guard, _ := finishedNode(events, "guard")
	_, ranAfter := finishedNode(events, "after")
	if res.Status != StatusPassed || guard.Outputs["caught"] != true || !ranAfter {
		t.Fatalf("flow %s, guard %v %v, the step after ran: %v", res.Status, guard.Status, guard.Outputs, ranAfter)
	}
}

func TestTry_Given_a_catch_lane_that_fails_too_Then_the_node_and_the_flow_fail_and_finally_still_runs(t *testing.T) {
	// Arrange
	f := newFixture(t)
	fl := f.addFlow("try-catch-fails", tryOf("guard",
		model.Branch{ID: "try", Nodes: []model.Node{failingCheck("boom")}},
		model.Branch{ID: "catch", Nodes: []model.Node{failingCheck("again")}},
		model.Branch{ID: "finally", Nodes: []model.Node{setValues("tidy", model.SetValue{Name: "done", Value: "yes"})}},
	))

	// Act
	events, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	// Assert
	guard, _ := finishedNode(events, "guard")
	_, ranFinally := finishedNode(events, "guard/finally/tidy")
	if res.Status == StatusPassed || guard.Status == StatusPassed || !ranFinally {
		t.Fatalf("flow %s, guard %s, finally ran: %v", res.Status, guard.Status, ranFinally)
	}
}

func TestTry_Given_a_finally_lane_that_fails_Then_the_node_fails_although_try_passed(t *testing.T) {
	// Arrange
	f := newFixture(t)
	fl := f.addFlow("try-finally-fails", tryOf("guard",
		model.Branch{ID: "try", Nodes: []model.Node{setValues("fine", model.SetValue{Name: "a", Value: "1"})}},
		model.Branch{ID: "finally", Nodes: []model.Node{failingCheck("cleanup-broke")}},
	))

	// Act
	events, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	// Assert
	guard, _ := finishedNode(events, "guard")
	if res.Status == StatusPassed || guard.Status == StatusPassed || guard.Outputs["caught"] != false {
		t.Fatalf("flow %s, guard %s %v", res.Status, guard.Status, guard.Outputs)
	}
}

func TestCompare_Given_two_values_Then_equal_ones_pass_and_different_ones_fail_with_the_path(t *testing.T) {
	f := newFixture(t)
	fl := f.addFlow("compare", setValues("vals",
		model.SetValue{Name: "a", From: "expr", Value: "{{1 + 1}}"},
		model.SetValue{Name: "b", From: "expr", Value: "{{2}}"},
		model.SetValue{Name: "c", From: "expr", Value: "{{3}}"},
	), flowNode("same", "compare", "a", "vars.a", "b", "vars.b"), flowNode("differ", "compare", "a", "vars.a", "b", "vars.c", "on_fail", "warn"))

	events, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	same, _ := finishedNode(events, "same")
	differ, _ := finishedNode(events, "differ")
	if same.Outputs["equal"] != true || differ.Outputs["equal"] != false || differ.Outputs["count"] != int64(1) || res.Status != StatusPassed {
		t.Fatalf("flow %s, same %v, differ %v", res.Status, same.Outputs, differ.Outputs)
	}
}

func TestApprove_Given_no_approver_Then_the_step_fails_and_the_steps_after_it_do_not_run(t *testing.T) {
	f := newFixture(t)
	p := newProbe()
	fl := f.addFlow("gate", flowNode("ask", "approve", "message", "Charge the card?"), probeNode("charge"))

	_, res := runFlow(testCtx(t), t, p.deps(f.deps()), f.runInput(fl))

	if res.Status == StatusPassed || p.starts["charge"] != 0 {
		t.Fatalf("flow %s; the step after an approval nobody gave must not run (%v)", res.Status, p)
	}
}

func TestApprove_Given_a_yes_Then_the_run_goes_on_and_the_question_names_the_step(t *testing.T) {
	f := newFixture(t)
	p := newProbe()
	d := p.deps(f.deps())
	var asked Approval
	d.Approve = func(_ context.Context, a Approval) (bool, string) { asked = a; return true, "" }
	fl := f.addFlow("gate-yes", flowNode("ask", "approve", "message", "Charge the card?", "timeout", "1m"), probeNode("charge"))

	_, res := runFlow(testCtx(t), t, d, f.runInput(fl))

	if res.Status != StatusPassed || p.starts["charge"] != 1 || asked.Step != "ask" || asked.Message != "Charge the card?" || asked.Timeout != time.Minute || asked.Env != "local" {
		t.Fatalf("flow %s, asked %+v", res.Status, asked)
	}
}

func TestApprove_Given_a_no_Then_the_run_fails_with_the_reason(t *testing.T) {
	f := newFixture(t)
	d := f.deps()
	d.Approve = func(context.Context, Approval) (bool, string) { return false, "declined by Mira" }
	fl := f.addFlow("gate-no", flowNode("ask", "approve"))

	_, res := runFlow(testCtx(t), t, d, f.runInput(fl))

	if res.Status == StatusPassed || len(res.Diags) == 0 {
		t.Fatalf("flow %s, diags %v", res.Status, res.Diags)
	}
}
