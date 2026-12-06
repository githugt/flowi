// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/vault"
)

func TestRunFlow_Given_two_set_steps_When_reported_Then_each_step_keeps_the_variables_as_it_left_them(t *testing.T) {
	// Before: a report held only the variables the run ended with, so the run inspector could not say which step set
	// a variable to the value that later broke something.
	// Arrange
	f := newFixture(t)
	fl := f.addFlow("step-vars",
		setNode("a", "vars.count", "{{1 + 1}}"),
		setNode("b", "vars.label", "done"))

	// Act
	_, res := runFlow(context.Background(), t, f.deps(), f.runInput(fl))

	// Assert
	a, b := res.Report.Nodes[0], res.Report.Nodes[1]
	if _, early := a.Vars["label"]; early || a.Vars["count"] == nil {
		t.Errorf("step a left %v: it had set count and not yet label", a.Vars)
	}
	if b.Vars["label"] != "done" || b.Vars["count"] == nil {
		t.Errorf("step b left %v: it had both", b.Vars)
	}
}

func TestSavedRequest_Given_a_credential_header_and_field_When_kept_Then_their_values_are_redacted(t *testing.T) {
	// Before: nothing of what a request sent was kept in a report. Keeping it must not put a typed-in token on disk.
	// Arrange
	sent := SentRequest{
		Method: "POST", URL: "https://x.test/pay",
		Header: []Header{{"Content-Type", "application/json"}, {"Authorization", "Bearer abc"}, {"X-Api-Key", vault.Mask}},
		Body:   &Body{JSON: map[string]any{"amount": 5, "password": "hunter2"}, ContentType: "application/json"},
	}

	// Act
	got := savedRequest(sent)

	// Assert
	if got.Headers[0].Value != "application/json" {
		t.Errorf("an ordinary header changed: %v", got.Headers[0])
	}
	if got.Headers[1].Value != report.Redacted {
		t.Errorf("Authorization kept %q", got.Headers[1].Value)
	}
	if got.Headers[2].Value != vault.Mask {
		t.Errorf("an already masked value became %q", got.Headers[2].Value)
	}
	if strings.Contains(got.Body, "hunter2") || !strings.Contains(got.Body, `"amount": 5`) {
		t.Errorf("body %q", got.Body)
	}
}

func TestSavedRequest_Given_a_form_body_and_a_big_one_When_kept_Then_credential_fields_go_and_the_big_one_is_cut(t *testing.T) {
	// Arrange
	form := &Body{Text: "user=ann&password=pw%21&n=1", ContentType: "application/x-www-form-urlencoded"}
	big := &Body{Text: strings.Repeat("é", maxSavedBody)}
	bin := &Body{Base64: "AAEC", Size: 3}

	// Act
	f, _ := savedBody(*form)
	cut, note := savedBody(*big)
	_, binNote := savedBody(*bin)

	// Assert
	if f != "user=ann&password="+report.Redacted+"&n=1" {
		t.Errorf("form %q", f)
	}
	if len(cut) > maxSavedBody || note == "" {
		t.Errorf("a %d byte body was kept whole (%d, %q)", len(big.Text), len(cut), note)
	}
	if binNote != "binary, 3 bytes" {
		t.Errorf("binary note %q", binNote)
	}
	if savedRequest(SentRequest{Method: "GET", URL: "u"}) != nil {
		t.Error("a request with no headers and no body has nothing to keep")
	}
}

func TestReportBuilder_Given_a_captured_record_and_outcomes_When_the_node_finishes_Then_the_report_holds_them(t *testing.T) {
	// Arrange
	b := newReportBuilder(func() time.Time { return time.Time{} }, "f", "c")
	rec := Record{Request: SentRequest{Method: "GET", URL: "u", Header: []Header{{"Accept", "*/*"}}}}

	// Act
	b.add(NodeStarted{Path: "a", Node: "a", Type: "request"})
	b.add(RecordCaptured{Path: "a", Node: "a", Record: rec})
	b.add(NodeFinished{Path: "a", Node: "a", Type: "request", Status: StatusPassed, Outcomes: []string{"success"}})
	got := b.snapshot().Nodes[0]

	// Assert
	if got.Request == nil || got.Request.Headers[0].Name != "Accept" {
		t.Errorf("request %+v", got.Request)
	}
	if len(got.Outcomes) != 1 || got.Outcomes[0] != "success" {
		t.Errorf("outcomes %v", got.Outcomes)
	}
}
