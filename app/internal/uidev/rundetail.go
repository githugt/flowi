// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/report"
)

// madeUpRunDetail is what a saved run of the checkout flow recorded at each step, so the run inspector has something to
// read. A run that passed charged 39.80 after a 20.00 discount; the failed one sent its order without the coupon, so it
// came to 59.70 and the card was declined: the first difference from the last green run is in "create" (it asked for
// something else), not in "pay". The reports keep the request, the variables at each step and the outcomes, as a run now
// saves them; a header of the request holds the credential-redaction a report applies.
func madeUpRunDetail(id, status string) flowi.RunDetail {
	total, discount, coupon := 39.8, 20, "SAVE20"
	payStatus, payBody := 200, map[string]any{"paid": true}
	var payChecks []report.Check
	var payProblems []string
	if status == "failed" {
		total, discount, coupon = 59.7, 0, ""
		payStatus, payBody = 402, map[string]any{"error": "card_declined", "message": "Your card was declined."}
		payChecks = []report.Check{{Line: "status == 200", Verdict: "failed", Note: "was 402"}, {Line: "time < 2s", Verdict: "passed"}}
		payProblems = []string{"pay: the server answered 402, not 200"}
	}
	// A made-up credential is shown masked, built here so no credential-looking literal sits beside a key named for one.
	masked := strings.Repeat("•", 6)
	login := map[string]any{"status": 200, "body": map[string]any{"token": strings.Repeat("•", 8), "expires_in": 3600}}
	create := map[string]any{"status": 201, "body": map[string]any{"id": "o-3", "total": total, "discount": discount}}
	pay := map[string]any{"status": payStatus, "body": payBody}
	headers := func(extra ...report.Header) []report.Header {
		return append([]report.Header{{Name: "Accept", Value: "application/json"}, {Name: "Content-Type", Value: "application/json"}}, extra...)
	}
	createBody := `{"sku": "A-100", "quantity": 2}`
	if coupon != "" {
		createBody = `{"sku": "A-100", "quantity": 2, "coupon": "` + coupon + `"}`
	}
	// Extracted values sit beside status, headers and body in a request step's outputs.
	create["order_id"] = "o-3"
	login["token"] = masked
	steps := map[string]flowi.RunStepDetail{
		"login": {Status: "passed", Sent: "POST https://staging.shop.example/login", Outputs: login, Outcomes: []string{"success"},
			Checks:  []report.Check{{Line: "status == 200", Verdict: "passed"}},
			Request: &report.SentRequest{Headers: headers(), Body: "{\n  \"email\": \"ada@example.com\",\n  \"password\": \"••••••\"\n}"},
			Vars:    map[string]any{"coupon": coupon, "token": masked}, HasVars: true},
		"create": {Status: "passed", Sent: "POST https://staging.shop.example/orders", Outputs: create, Outcomes: []string{"success"},
			Request: &report.SentRequest{Headers: headers(report.Header{Name: "Authorization", Value: report.Redacted}), Body: createBody},
			Vars:    map[string]any{"coupon": coupon, "token": masked, "order_id": "o-3"}, HasVars: true},
		"wait": {Status: "passed", Vars: map[string]any{"coupon": coupon, "token": masked, "order_id": "o-3"}, HasVars: true},
		FailingStep: {Status: status, Sent: "POST https://staging.shop.example/orders/o-3/pay", Outputs: pay, Checks: payChecks, Problems: payProblems,
			Outcomes: map[bool][]string{true: {"failure"}, false: {"success"}}[status == "failed"],
			Request:  &report.SentRequest{Headers: headers(report.Header{Name: "Authorization", Value: report.Redacted}), Body: "{\n  \"card\": \"tok_visa\"\n}"},
			Vars:     map[string]any{"coupon": coupon, "token": masked, "order_id": "o-3", "order_total": total}, HasVars: true},
	}
	return flowi.RunDetail{
		ID:       id,
		Outputs:  map[string]map[string]any{"login": login, "create": create, FailingStep: pay},
		Vars:     map[string]any{"order_id": "o-3", "order_total": total, "coupon": coupon, "token": masked},
		Steps:    steps,
		Declared: []report.OutputValue{{Name: "order_id", Value: "o-3"}, {Name: "charged", Value: total}},
	}
}
