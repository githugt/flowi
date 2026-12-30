// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ciFlows adds assert-only flows to the tools collection: pass-a (tag smoke), pass-b (tag slow), billing/refund and
// billing/fails (fails: assert 1 == 2).
func ciFlows(t *testing.T, e *sendEnv) {
	t.Helper()
	pass := "nodes:\n  - id: ok\n    type: assert\n    check: \"1 == 1\"\n"
	fail := "nodes:\n  - id: never\n    type: assert\n    check: \"1 == 2\"\n"
	flows := filepath.Join(e.dir, "tools", "flows")
	writeFile(t, filepath.Join(flows, "pass-a.arazzo.yaml"), arazzoFlow("id: 01JA00000000000000000000A1\ntags: [smoke]\n"+pass))
	writeFile(t, filepath.Join(flows, "pass-b.arazzo.yaml"), arazzoFlow("id: 01JA00000000000000000000A2\ntags: [slow]\n"+pass))
	writeFile(t, filepath.Join(flows, "billing", "refund.arazzo.yaml"), arazzoFlow("id: 01JA00000000000000000000A3\n"+pass))
	writeFile(t, filepath.Join(flows, "billing", "fails.arazzo.yaml"), arazzoFlow("id: 01JA00000000000000000000A4\ntags: [slow]\n"+fail))
}

func TestRun_Given_jobs_Then_each_flow_prints_whole_in_the_order_of_the_flows_whatever_the_timing(t *testing.T) {
	e := newSendEnv(t)
	ciFlows(t, e)

	var first string
	for range 3 {
		code, out, errOut := e.run(context.Background(), "run", "--collection", "Tools", "--all", "--jobs", "4", "--env", "local")

		if code != 1 {
			t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
		}
		var headers []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "▶ ") {
				headers = append(headers, l)
			}
		}
		joined := strings.Join(headers, "|")
		if len(headers) != 4 || (first != "" && joined != first) {
			t.Fatalf("flow headers %q, earlier %q", joined, first)
		}
		first = joined
		// Each flow's lines sit under its own header, never between another's.
		if i := strings.Index(out, "▶ pass-a"); i < 0 || !strings.Contains(out[i:], "✓ ok") {
			t.Errorf("output:\n%s", out)
		}
		if !strings.Contains(errOut, "✗ billing/fails") || !strings.Contains(errOut, "4 of 4 flows ran, 1 did not pass") {
			t.Errorf("the table and the closing line:\n%s", errOut)
		}
	}
}

func TestRun_Given_repeated_tags_and_skip_tags_Then_a_flow_with_any_tag_runs_unless_it_carries_a_skipped_one(t *testing.T) {
	e := newSendEnv(t)
	ciFlows(t, e)

	code1, out, errOut := e.run(context.Background(), "run", "--collection", "Tools", "--tag", "smoke", "--tag", "slow", "--skip-tag", "slow", "--env", "local")
	code2, out2, _ := e.run(context.Background(), "run", "--collection", "Tools", "--skip-tag", "slow", "--env", "local")

	// Only pass-a is left (smoke), so there is one flow and no header; pass-b and billing/fails carry slow.
	if code1 != 0 || strings.Count(out, "✓ passed") != 1 || strings.Contains(errOut, "flows ran") {
		t.Errorf("smoke or slow, but not slow:\n%s\n%s", out, errOut)
	}
	// --skip-tag alone means every flow but those: the tools flows without slow, and the example's flows.
	if code2 != 0 || !strings.Contains(out2, "▶ billing/refund") || strings.Contains(out2, "▶ billing/fails") {
		t.Errorf("exit %d:\n%s", code2, out2)
	}
}

func TestRun_Given_a_folder_Then_the_flows_under_it_run(t *testing.T) {
	e := newSendEnv(t)
	ciFlows(t, e)

	code, out, errOut := e.run(context.Background(), "run", "billing", "--env", "local")

	if code != 1 || !strings.Contains(out, "▶ billing/refund") || strings.Contains(out, "pass-a") || !strings.Contains(errOut, "2 of 2 flows ran") {
		t.Errorf("exit %d\n%s\n%s", code, out, errOut)
	}
}

func TestRun_Given_a_failed_flow_and_a_flow_with_a_system_error_Then_the_exit_code_is_5_not_the_larger_4(t *testing.T) {
	// Before: the exit code was the highest of the flows, so the network error (4) hid the failed assertion (1).
	e := newSendEnv(t)
	ciFlows(t, e)

	code, _, errOut := e.run(context.Background(), "run", "--all", "--env", "staging")

	if code != 5 {
		t.Fatalf("exit %d, want 5\n%s", code, errOut)
	}
}

func TestRun_Given_jobs_and_reports_Then_junit_and_html_are_one_merged_file_each(t *testing.T) {
	e := newSendEnv(t)
	ciFlows(t, e)
	dir := t.TempDir()
	xml, page := filepath.Join(dir, "all.xml"), filepath.Join(dir, "all.html")

	code, _, errOut := e.run(context.Background(), "run", "--collection", "Tools", "--all", "--jobs", "2", "--env", "local", "--report", "junit="+xml, "--report", "html="+page, "--report", "json="+filepath.Join(dir, "r.json"))

	if code != 1 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	data, _ := os.ReadFile(xml)
	html, _ := os.ReadFile(page)
	if strings.Count(string(data), "<testsuite ") != 4 || !strings.Contains(string(html), "4 flows, 3 passed, 1 failed") {
		t.Errorf("junit suites %d\n%s", strings.Count(string(data), "<testsuite "), html)
	}
	if _, err := os.Stat(filepath.Join(dir, "r-pass-a.json")); err != nil {
		t.Errorf("json stays one file per flow: %v", err)
	}
}

func TestTest_Given_flows_that_pass_Then_every_stage_passes_with_one_report_and_exit_0(t *testing.T) {
	e := newSendEnv(t)
	ciFlows(t, e)
	xml := filepath.Join(t.TempDir(), "test.xml")

	code, _, errOut := e.run(context.Background(), "test", "--collection", "Tools", "--skip-tag", "slow", "--env", "local", "--jobs", "2", "--report", "junit="+xml)

	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	for _, want := range []string{"✓ validate", "✓ flows", "flowi test: exit 0"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("missing %q:\n%s", want, errOut)
		}
	}
	if data, _ := os.ReadFile(xml); !strings.Contains(string(data), `name="flowi test: validate"`) {
		t.Errorf("the stages are suites of the report:\n%s", data)
	}
}

func TestTest_Given_a_failing_flow_and_fail_fast_Then_exit_1_and_later_stages_are_skipped(t *testing.T) {
	e := newSendEnv(t)
	ciFlows(t, e)

	code, _, errOut := e.run(context.Background(), "test", "--collection", "Tools", "--tag", "slow", "--fail-fast", "--fail-under", "50", "--env", "local")

	if code != 1 || !strings.Contains(errOut, "✗ flows") || !strings.Contains(errOut, "○ coverage") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

func TestTest_Given_a_coverage_gate_that_fails_Then_exit_6_apart_from_a_flow_failure(t *testing.T) {
	e := newSendEnv(t)
	ciFlows(t, e)
	// The tools collection has an operation no flow calls.
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "unused.req.yaml"), "id: 01JA00000000000000000000W1\nname: Unused\noperation: unused\nversions:\n  \"1\":\n    method: GET\n    url: \"{{env.base_url}}/v1/config\"\n")
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "unused.schemas", "1-200.json"), `{"type":"object"}`)

	code, _, errOut := e.run(context.Background(), "test", "--collection", "Tools", "--tag", "smoke", "--fail-under", "100", "--env", "local")

	if code != 6 || !strings.Contains(errOut, "✗ coverage") || !strings.Contains(errOut, "(exit 6)") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

func TestTest_Given_a_bad_flag_Then_it_is_a_usage_error(t *testing.T) {
	e := newSendEnv(t)

	code, _, errOut := e.run(context.Background(), "test", "--fail-under", "101")

	if code != 2 || !strings.Contains(errOut, "--fail-under") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

func TestTest_Given_a_collection_that_does_not_validate_Then_exit_2_and_no_flow_runs(t *testing.T) {
	// Arrange
	e := newSendEnv(t)
	ciFlows(t, e)
	writeFile(t, filepath.Join(e.dir, "tools", "flows", "broken.arazzo.yaml"), arazzoFlow("id: 01JA00000000000000000000B1\nnodes:\n  - id: x\n    type: assert\n    check: \"1 == 1\"\n    needs: [ghost]\n"))
	xml := filepath.Join(t.TempDir(), "test.xml")

	// Act
	code, _, errOut := e.run(context.Background(), "test", "--collection", "Tools", "--env", "local", "--report", "junit="+xml)

	// Assert
	if code != 2 || !strings.Contains(errOut, "✗ validate") || !strings.Contains(errOut, "(exit 2)") || !strings.Contains(errOut, "flowi test: exit 2") {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	if strings.Contains(errOut, "✓ flows") || strings.Contains(errOut, "▶ ") {
		t.Errorf("a flow ran although the collection does not validate:\n%s", errOut)
	}
	if data, _ := os.ReadFile(xml); !strings.Contains(string(data), `name="flowi test: validate"`) || !strings.Contains(string(data), "<failure") {
		t.Errorf("the failed stage is in the report:\n%s", data)
	}
}

func TestTest_Given_output_json_Then_a_TestResult_line_lists_each_stage_and_the_exit_code(t *testing.T) {
	// Arrange
	e := newSendEnv(t)
	ciFlows(t, e)

	// Act
	code, out, errOut := e.run(context.Background(), "test", "--collection", "Tools", "--tag", "slow", "--env", "local", "--output", "json")

	// Assert
	if code != 1 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	var line string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, `"event":"TestResult"`) {
			line = l
		}
	}
	for _, want := range []string{`"name":"validate"`, `"name":"flows"`, `"result":"failed"`, `"exit_code":1`} {
		if !strings.Contains(line, want) {
			t.Errorf("the TestResult line lacks %s:\n%s", want, out)
		}
	}
}

func TestTest_Given_drift_and_responses_that_still_match_Then_the_drift_stage_passes_and_exit_0(t *testing.T) {
	// Arrange: a run learns the schemas from what the demo server sends.
	e := newSendEnv(t)
	if code, _, errOut := e.run(context.Background(), "run", "user-creation", "--env", "local"); code != 0 {
		t.Fatalf("the learning run: exit %d\n%s", code, errOut)
	}

	// Act
	code, _, errOut := e.run(context.Background(), "test", "--collection", "User creation", "--drift", "--env", "local")
	noTag, _, noTagErr := e.run(context.Background(), "test", "--collection", "User creation", "--tag", "none-has-this", "--drift", "--env", "local")

	// Assert
	if code != 0 || !strings.Contains(errOut, "✓ drift") || !strings.Contains(errOut, "no response drifted") {
		t.Errorf("flows that match what was learned: exit %d\n%s", code, errOut)
	}
	if noTag != 2 || !strings.Contains(noTagErr, "none-has-this") {
		t.Errorf("a tag no flow carries is a usage error, not an empty pass: exit %d\n%s", noTag, noTagErr)
	}
}

func TestTest_Given_drift_and_a_response_that_no_longer_matches_its_learned_schema_Then_exit_7_and_the_flow_is_named(t *testing.T) {
	// Arrange
	e := newSendEnv(t)
	if code, _, errOut := e.run(context.Background(), "run", "user-creation", "--env", "local"); code != 0 {
		t.Fatalf("the learning run: exit %d\n%s", code, errOut)
	}
	schema := filepath.Join(e.dir, "example", "requests", "auth", "login.schemas", "2-200.json")
	data, err := os.ReadFile(schema)
	if err != nil {
		t.Fatal(err)
	}
	// The server sends a string token; the learned schema now says a number.
	changed := strings.Replace(string(data), `"token": {
      "type": "string"`, `"token": {
      "type": "number"`, 1)
	if changed == string(data) {
		t.Fatalf("the learned schema is not shaped as the test expects:\n%s", data)
	}
	writeFile(t, schema, changed)

	// Act
	code, _, errOut := e.run(context.Background(), "test", "--collection", "User creation", "--drift", "--env", "local")

	// Assert
	// Before: the flows stage learned the changed response into the schema first, so the drift stage found nothing and
	// the command passed.
	if code != 7 || !strings.Contains(errOut, "✗ drift") || !strings.Contains(errOut, "user-creation") || !strings.Contains(errOut, "(exit 7)") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

func TestCoverage_Given_a_report_that_cannot_be_used_or_a_bad_threshold_Then_it_is_a_usage_error_that_says_which(t *testing.T) {
	// Arrange
	e := newSendEnv(t)
	dir := t.TempDir()
	notReport := filepath.Join(dir, "not-a-report.json")
	writeFile(t, notReport, `{"hello": "world"}`)
	good := filepath.Join(dir, "run.json")
	if code, _, errOut := e.run(context.Background(), "run", "user-creation", "--env", "local", "--report", "json="+good); code != 0 {
		t.Fatalf("the run: exit %d\n%s", code, errOut)
	}

	// Act
	missingCode, _, missingErr := e.run(context.Background(), "coverage", "--from-report", filepath.Join(dir, "gone.json"))
	notCode, _, notErr := e.run(context.Background(), "coverage", "--from-report", notReport)
	highCode, _, highErr := e.run(context.Background(), "coverage", "--fail-under", "101")
	okCode, out, okErr := e.run(context.Background(), "coverage", "--collection", "User creation", "--from-report", good, "--output", "json")

	// Assert
	if missingCode != 2 || !strings.Contains(missingErr, "--from-report") {
		t.Errorf("a report that is not there: exit %d\n%s", missingCode, missingErr)
	}
	if notCode != 2 || !strings.Contains(notErr, "not-a-report.json is not a run report") {
		t.Errorf("a file that is not a run report: exit %d\n%s", notCode, notErr)
	}
	if highCode != 2 || !strings.Contains(highErr, "--fail-under is a percent") {
		t.Errorf("a threshold over 100: exit %d\n%s", highCode, highErr)
	}
	if okCode != 0 || !strings.Contains(out, `"Operations"`) {
		t.Errorf("a real report: exit %d\n%s\n%s", okCode, out, okErr)
	}
}
