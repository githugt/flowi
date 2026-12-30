// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// reportState is a run that failed at "pay" with a 502, whose message quotes the secret the scope knows.
func reportState(dests ...ResolvedDestination) (*State, *fakeRuntime) {
	s, _, rt := flowState()
	rt.destinations = dests
	rt.reports["run"] = report.Run{
		ID: "R7", FlowName: "checkout", Collection: "shop", Env: "staging", Status: "failed",
		Nodes: []report.Node{{
			ID: "pay", Type: "request", Status: "failed", Attempts: []report.Attempt{{Status: 502}},
			Diagnostics: []report.Diagnostic{{Message: "the server answered 502 to token hunter2"}},
		}},
	}
	rt.httpOut = okResponse()
	return s, rt
}

func slackTo(name string) ResolvedDestination {
	return ResolvedDestination{Destination: model.Destination{Name: name, Kind: model.DestSlack, URL: "http://hooks.test/slack/{{secret.pw}}"}}
}

func reportNode(params ...any) model.Node {
	n := node("report", params...)
	n.ID = "tell"
	return n
}

func TestReport_Given_a_failed_run_When_sent_to_slack_Then_posts_a_masked_message_to_the_rendered_address(t *testing.T) {
	// Arrange
	s, rt := reportState(slackTo("team"))

	// Act
	out := runOutcome(t, reportNode("destination", "team"), s)

	// Assert
	if len(out.Diags) != 0 || out.Outputs["sent"] != true {
		t.Fatalf("outcome %+v", out)
	}
	if got := rt.https[0].URL; got != "http://hooks.test/slack/hunter2" {
		t.Errorf("the address must be rendered from the secret: %q", got)
	}
	body, _ := json.Marshal(rt.https[0].Body)
	if strings.Contains(string(body), "hunter2") || !strings.Contains(string(body), "pay: the server answered 502 to token ") {
		t.Errorf("body %s", body)
	}
}

func TestReport_Given_a_passed_run_and_no_when_Then_nothing_is_sent(t *testing.T) {
	// Arrange
	s, rt := reportState(slackTo("team"))
	r := rt.reports["run"]
	r.Status, r.Nodes = "passed", nil
	rt.reports["run"] = r

	// Act
	out := runOutcome(t, reportNode("destination", "team"), s)

	// Assert
	if out.Outputs["sent"] != false || len(rt.https) != 0 || len(out.Diags) != 0 {
		t.Errorf("outcome %+v, calls %d", out, len(rt.https))
	}
}

func TestReport_Given_pagerduty_and_a_pass_When_no_when_Then_the_incident_is_resolved(t *testing.T) {
	// Arrange
	pd := ResolvedDestination{Destination: model.Destination{Name: "oncall", Kind: model.DestPagerDuty, Key: "{{secret.pw}}"}}
	s, rt := reportState(pd)
	r := rt.reports["run"]
	r.Status, r.Nodes = "passed", nil
	rt.reports["run"] = r

	// Act
	out := runOutcome(t, reportNode("destination", "oncall"), s)

	// Assert
	// Before: a report step sent only failures, so an incident a failure opened could never be closed by the next pass.
	body, _ := json.Marshal(rt.https[0].Body)
	if len(out.Diags) != 0 || !strings.Contains(string(body), `"event_action":"resolve"`) {
		t.Errorf("outcome %+v body %s", out, body)
	}
}

func TestReport_Given_an_unknown_destination_Then_FLW_DEST_002_names_the_known_ones(t *testing.T) {
	s, rt := reportState(slackTo("team"), slackTo("ops"))

	out := runOutcome(t, reportNode("destination", "pagers"), s)

	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeDestUnknown || len(rt.https) != 0 {
		t.Fatalf("outcome %+v", out)
	}
	if known := out.Diags[0].Args["known"]; known != "team, ops" {
		t.Errorf("known = %q", known)
	}
}

func TestReport_Given_an_only_filter_When_the_failure_is_another_kind_Then_nothing_is_sent(t *testing.T) {
	tests := []struct {
		only     string
		wantSent bool
	}{
		{"server", true},
		{"timeout, network", false},
		{"", true},
	}
	for _, tc := range tests {
		t.Run(tc.only, func(t *testing.T) {
			// Arrange
			s, rt := reportState(slackTo("team"))

			// Act
			out := runOutcome(t, reportNode("destination", "team", "only", tc.only), s)

			// Assert
			if (len(rt.https) == 1) != tc.wantSent || out.Outputs["sent"] != tc.wantSent {
				t.Errorf("sent = %v, calls = %d", out.Outputs["sent"], len(rt.https))
			}
		})
	}
}

func TestReport_Given_an_only_filter_with_an_unknown_kind_Then_FLW_NODE_005(t *testing.T) {
	s, _ := reportState(slackTo("team"))

	out := runOutcome(t, reportNode("destination", "team", "only", "slow"), s)

	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeNodeParam {
		t.Fatalf("outcome %+v", out)
	}
}

func TestReport_Given_a_receiver_that_refuses_Then_the_step_fails_without_the_address(t *testing.T) {
	// Arrange
	s, rt := reportState(slackTo("team"))
	rt.httpOut = HTTPResult{Response: &Response{Status: 403}, Status: StatusPassed}

	// Act
	out := runOutcome(t, reportNode("destination", "team"), s)

	// Assert
	// Before: only the digest webhook checked the answer; a report a revoked hook refused looked delivered.
	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeDestFailed || strings.Contains(out.Diags[0].Args["detail"], "hooks.test") {
		t.Fatalf("outcome %+v", out)
	}
}

func TestReport_Given_opsgenie_closing_an_alert_that_is_not_open_Then_it_is_fine(t *testing.T) {
	// Arrange
	og := ResolvedDestination{Destination: model.Destination{Name: "alerts", Kind: model.DestOpsgenie, Key: "{{secret.pw}}"}}
	s, rt := reportState(og)
	r := rt.reports["run"]
	r.Status, r.Nodes = "passed", nil
	rt.reports["run"] = r
	rt.httpOut = HTTPResult{Response: &Response{Status: 404}, Status: StatusPassed}

	// Act
	out := runOutcome(t, reportNode("destination", "alerts"), s)

	// Assert
	if len(out.Diags) != 0 || out.Outputs["sent"] != true {
		t.Fatalf("outcome %+v", out)
	}
}

func TestReport_Given_no_answer_Then_the_step_fails(t *testing.T) {
	s, rt := reportState(slackTo("team"))
	rt.httpOut = HTTPResult{Status: StatusError}

	out := runOutcome(t, reportNode("destination", "team"), s)

	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeDestFailed {
		t.Fatalf("outcome %+v", out)
	}
}

func TestReport_Given_a_request_kind_When_sent_Then_runs_the_request_with_the_report_as_its_values(t *testing.T) {
	// Arrange
	d := ResolvedDestination{
		Destination: model.Destination{Name: "run-log", Kind: model.DestRequest, Request: "reports/log-run"},
		Target:      model.Ref{ID: "req-1", Path: "reports/log-run"}, Found: true,
	}
	s, rt := reportState(d)
	rt.requestOut = Outcome{Status: StatusPassed}

	// Act
	out := runOutcome(t, reportNode("destination", "run-log", "send_when", "always"), s)

	// Assert
	if len(out.Diags) != 0 || len(rt.requests) != 1 {
		t.Fatalf("outcome %+v, requests %d", out, len(rt.requests))
	}
	call := rt.requests[0]
	if call.Ref.ID != "req-1" || call.With["status"] != "failed" || call.With["flow"] != "checkout" || call.With["run"] != "R7" {
		t.Errorf("call = %+v", call)
	}
	if strings.Contains(call.With["text"].(string), "hunter2") {
		t.Error("the values the request receives must be masked as the message is")
	}
}

func TestReport_Given_a_request_kind_whose_request_is_gone_Then_the_step_fails(t *testing.T) {
	d := ResolvedDestination{Destination: model.Destination{Name: "run-log", Kind: model.DestRequest, Request: "reports/gone"}}
	s, _ := reportState(d)

	out := runOutcome(t, reportNode("destination", "run-log"), s)

	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeDestFailed {
		t.Fatalf("outcome %+v", out)
	}
}

func TestReport_Given_a_request_that_fails_Then_the_step_fails(t *testing.T) {
	d := ResolvedDestination{
		Destination: model.Destination{Name: "run-log", Kind: model.DestRequest, Request: "reports/log-run"},
		Target:      model.Ref{ID: "req-1"}, Found: true,
	}
	s, rt := reportState(d)
	rt.requestOut = Outcome{Status: StatusFailed}

	out := runOutcome(t, reportNode("destination", "run-log"), s)

	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeDestFailed {
		t.Fatalf("outcome %+v", out)
	}
}
