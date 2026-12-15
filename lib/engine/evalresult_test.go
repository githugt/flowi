// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func storedResponse() Record {
	return Record{
		Status: 422,
		Header: []Header{{Name: "Content-Type", Value: "application/json"}, {Name: "X-Request-Id", Value: "r-1"}},
		Body: Body{
			Text: `{"error": {"code": "out_of_stock"}, "items": [{"sku": "A1"}]}`,
			JSON: map[string]any{"error": map[string]any{"code": "out_of_stock"}, "items": []any{map[string]any{"sku": "A1"}}},
		},
	}
}

// Before: an outcome's rule could only be judged by sending the request, so whether status in [500, 503] fired
// was learned from a send (and the 422 you wanted a rule for was rarely on screen).
func TestEvalOutcomes_should_judge_each_rule_on_the_response_already_received(t *testing.T) {
	list := []model.Outcome{
		{Name: "success"}, {Name: "failure"},
		{Name: "out-of-stock", When: `response.body.error.code == "out_of_stock"`},
		{Name: "gone", When: "status == 410"},
		{Name: "paused", When: "status == 422", Disabled: true},
		{Name: "token-old", When: "vars.token == empty"},
		{Name: "typo", When: "status =="},
	}

	got := EvalOutcomes(storedResponse(), StatusFailed, list)

	want := map[string]string{
		"success": RuleMisses, "failure": RuleMatches, "out-of-stock": RuleMatches, "gone": RuleMisses,
		"paused": RuleOff, "token-old": RuleUnknown, "typo": RuleError,
	}
	if len(got) != len(list) {
		t.Fatalf("%d verdicts for %d outcomes", len(got), len(list))
	}
	for i, o := range list {
		if got[i].Name != o.Name || got[i].Verdict != want[o.Name] {
			t.Errorf("%s: %s (%s), want %s", o.Name, got[i].Verdict, got[i].Note, want[o.Name])
		}
	}
	if got[3].Note == "" || got[5].Note == "" || got[6].Note == "" {
		t.Errorf("a rule that misses or cannot be told says why: %q / %q / %q", got[3].Note, got[5].Note, got[6].Note)
	}
}

func TestEvalOutcomes_Given_a_rule_reads_a_body_field_the_response_lacks_Then_it_misses_as_in_a_send(t *testing.T) {
	// A send reads a missing field as empty, so "== empty" holds and "== 1" does not; neither is an error.
	list := []model.Outcome{
		{Name: "no-id", When: "response.body.id == empty"},
		{Name: "id-one", When: "response.body.id == 1"},
	}

	got := EvalOutcomes(storedResponse(), StatusPassed, list)

	if got[0].Verdict != RuleMatches || got[1].Verdict != RuleMisses {
		t.Fatalf("%+v", got)
	}
}

func TestEvalExtracts_should_take_values_from_the_response_already_received(t *testing.T) {
	rows := []model.Extraction{
		{Name: "sku", From: "body", Path: "$.items[0].sku"},
		{Name: "rid", From: "header", Header: "X-Request-Id"},
		{Name: "code", From: "status"},
		{Name: "gone", From: "body", Path: "$.nothing.here"},
		{Name: "jar", From: "cookie", Cookie: "session"},
	}

	got := EvalExtracts(storedResponse(), rows)

	if len(got) != len(rows) {
		t.Fatalf("%+v", got)
	}
	if !got[0].Found || got[0].Value != "A1" || !got[1].Found || got[1].Value != "r-1" || !got[2].Found || got[2].Value != 422 {
		t.Errorf("found: %+v", got[:3])
	}
	if got[3].Found || got[3].Note == "" || got[4].Found || got[4].Note == "" {
		t.Errorf("not found, with a reason: %+v / %+v", got[3], got[4])
	}
}

func TestTryResult_Given_a_check_fails_on_a_response_the_send_passed_Then_the_outcomes_see_a_failure(t *testing.T) {
	// A check written after the send fails the request as the next send would: failure fires, success does not.
	v := model.RequestVersion{
		Assert:  []string{"status == 200"},
		Extract: []model.Extraction{{Name: "code", From: "body", Path: "$.error.code"}},
	}

	got := TryResult(storedResponse(), StatusPassed, nil, v)

	if got.Status != StatusFailed || got.Checks[0].Verdict != CheckFailed {
		t.Fatalf("%+v", got)
	}
	if got.Outcomes[0].Name != "success" || got.Outcomes[0].Verdict != RuleMisses || got.Outcomes[1].Verdict != RuleMatches {
		t.Errorf("outcomes %+v", got.Outcomes)
	}
	if len(got.Extracts) != 1 || got.Extracts[0].Value != "out_of_stock" {
		t.Errorf("extracts %+v", got.Extracts)
	}
}

func TestTryResult_Given_the_checks_pass_Then_the_send_status_stands(t *testing.T) {
	v := model.RequestVersion{Assert: []string{"status == 422"}}

	got := TryResult(storedResponse(), StatusPassed, nil, v)

	if got.Status != StatusPassed || got.Outcomes[0].Verdict != RuleMatches || got.Outcomes[1].Verdict != RuleMisses {
		t.Fatalf("%+v", got)
	}
}

func TestTryResult_Given_a_check_the_send_ran_reads_a_variable_Then_it_keeps_the_sends_verdict(t *testing.T) {
	// Before: sku != empty passed in the send and was unknown here, so the response said "0 of 1" checks.
	v := model.RequestVersion{Assert: []string{"sku != empty", "other != empty"}}
	judged := []CheckEval{{Line: "sku != empty", Verdict: CheckPassed}}

	got := TryResult(storedResponse(), StatusPassed, judged, v)

	if got.Checks[0].Verdict != CheckPassed || got.Checks[1].Verdict != CheckUnknown {
		t.Fatalf("%+v", got.Checks)
	}
}
