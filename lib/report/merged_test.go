// SPDX-License-Identifier: Apache-2.0

package report_test

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/report"
)

func twoRuns() []report.Run {
	a := fixtureRun()
	a.FlowName, a.FlowPath, a.Status = "Sign up", "signup", "passed"
	b := fixtureRun()
	b.FlowName, b.FlowPath, b.Status = "Billing", "billing/refund", "failed"
	return []report.Run{a, b}
}

func TestWriteJUnitMerged_should_hold_one_suite_per_run_and_add_up_the_totals(t *testing.T) {
	var buf bytes.Buffer

	err := report.WriteJUnitMerged(&buf, twoRuns())

	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Tests  int `xml:"tests,attr"`
		Suites []struct {
			Name  string `xml:"name,attr"`
			Tests int    `xml:"tests,attr"`
		} `xml:"testsuite"`
	}
	if err := xml.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	if len(doc.Suites) != 2 || doc.Suites[0].Name != "Sign up" || doc.Suites[1].Name != "Billing" || doc.Tests != doc.Suites[0].Tests+doc.Suites[1].Tests {
		t.Errorf("%+v", doc)
	}
}

func TestWriteHTMLMerged_should_list_every_flow_with_its_status_and_keep_their_order(t *testing.T) {
	var buf bytes.Buffer

	err := report.WriteHTMLMerged(&buf, twoRuns())

	page := buf.String()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2 flows", "1 passed, 1 failed", `href="#run-1"`, `id="run-2"`, "Billing"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in\n%s", want, page)
		}
	}
	if strings.Index(page, "Sign up") > strings.Index(page, "Billing") || strings.Contains(page, "<script") {
		t.Error("runs must keep the order given, and the page has no script")
	}
}

func TestWriteJUnit_Given_a_passed_step_with_warnings_Then_they_are_in_system_err(t *testing.T) {
	// Before: a step that passed with warnings (a response that strays from its OpenAPI description) showed them
	// nowhere in the JUnit file.
	run := report.Run{FlowName: "f", Status: "passed", Nodes: []report.Node{{Path: "pet", ID: "pet", Type: "request", Status: "passed",
		Diagnostics: []report.Diagnostic{{Code: "FLW-CONF-001", Severity: "warning", Message: "answered 418"}}}}}
	var buf bytes.Buffer

	err := report.WriteJUnit(&buf, run)

	if err != nil || !strings.Contains(buf.String(), "<system-err>FLW-CONF-001 answered 418</system-err>") || strings.Contains(buf.String(), "<failure") {
		t.Errorf("%v\n%s", err, buf.String())
	}
}
