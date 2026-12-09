// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Before: only the checks were tried on the response on screen; what an extraction would take and which outcome a
// rule would give were learned by sending again.
func TestRequestService_TryResult_should_say_what_checks_extractions_and_outcomes_do_with_the_shown_response(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	reqs.SetAssert(v.Node, []string{"status == 200", "response.body.ok == false"})
	reqs.SetExtract(v.Node, []model.Extraction{{Name: "ok", From: "body", Path: "$.ok"}, {Name: "token", From: "body", Path: "$.token"}})
	reqs.SetOutcomes(v.Node, []model.Outcome{{Name: "refused", When: "response.body.ok == false"}, {Name: "fine", When: "response.body.ok == true"}, {Name: "success"}, {Name: "failure"}})
	reqs.Send(v.Node, "")
	sent := countCalls(b, "Send")

	got := reqs.TryResult(v.Node)

	if got.At == "" || len(got.Checks) != 2 || got.Checks[0].Verdict != "passed" || got.Checks[1].Verdict != "failed" {
		t.Fatalf("checks %+v", got)
	}
	if len(got.Extracts) != 2 || !got.Extracts[0].Found || got.Extracts[0].Value != "true" || got.Extracts[1].Found || got.Extracts[1].Note == "" {
		t.Errorf("extracts %+v", got.Extracts)
	}
	if got.Passed || !slices.Equal(got.Taken, []string{"fine", "failure"}) {
		t.Errorf("a check fails on this response now, so it fails: passed %v, taken %v", got.Passed, got.Taken)
	}
	if countCalls(b, "Send") != sent {
		t.Errorf("a rule was tried by sending: %v", b.CallLog())
	}
}

func TestRequestService_TryResult_should_say_where_a_flow_goes_on_from_each_outcome(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	step := model.Node{ID: "login", Name: "Log in", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}}
	next := model.Node{ID: "verify", Name: "Verify", Needs: []string{"login"}}
	b.Mu.Lock()
	b.Cols[0].Flows = []model.Flow{{Path: "signup", Nodes: []model.Node{step, next}}}
	b.Mu.Unlock()
	reqs.Send(v.Node, "")

	got := reqs.TryResult(v.Node)

	if len(got.Outcomes) != 2 || got.Outcomes[0].Name != "success" || len(got.Outcomes[0].Routes) != 1 {
		t.Fatalf("outcomes %+v", got.Outcomes)
	}
	if r := got.Outcomes[0].Routes[0]; r.Flow != "signup" || r.To != "Verify" {
		t.Errorf("route %+v", r)
	}
	if len(got.Outcomes[1].Routes) != 0 {
		t.Errorf("no arrow leaves failure: %+v", got.Outcomes[1].Routes)
	}
}

func TestRequestService_TryResult_Given_no_response_yet_Then_there_is_nothing_to_try(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	got := reqs.TryResult(v.Node)

	if got.At != "" || got.Checks == nil || got.Extracts == nil || got.Outcomes == nil || got.Taken == nil || len(got.Outcomes) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestRequestService_TryResult_Given_the_send_judged_a_check_that_reads_a_variable_Then_it_counts_as_the_send_said(t *testing.T) {
	// Before: the count under the response was "0 of 1" for a check the send had passed.
	reqs, v, _, b := openLogin(t)
	b.NextSend.Result.Checks = []engine.CheckEval{{Line: "token != empty", Verdict: engine.CheckPassed}}
	reqs.SetAssert(v.Node, []string{"token != empty"})
	reqs.Send(v.Node, "")

	got := reqs.TryResult(v.Node)

	if len(got.Checks) != 1 || got.Checks[0].Verdict != "passed" {
		t.Fatalf("checks %+v", got.Checks)
	}
}
