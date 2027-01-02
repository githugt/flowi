// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/bugreport"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

type bugreportInput = bugreport.RunInput

func step(id, status string, start, end time.Duration) flowi.RunStep {
	return flowi.RunStep{ID: id, Status: status, Instances: 1, Start: start, End: end}
}

func did(status, sent string, outputs map[string]any, checks ...report.Check) flowi.RunStepDetail {
	return flowi.RunStepDetail{Status: status, Sent: sent, Outputs: outputs, Checks: checks}
}

// greenRun is yesterday's run: login, list and create all passed, and list returned an in-stock product first.
func greenRun() vm.SavedRun {
	return vm.SavedRun{
		Steps: flowi.RunSteps{ID: "green", Status: "passed", Steps: []flowi.RunStep{
			step("login", "passed", 0, 200*time.Millisecond), step("list", "passed", 200*time.Millisecond, 350*time.Millisecond), step("create", "passed", 350*time.Millisecond, 650*time.Millisecond)}},
		Detail: flowi.RunDetail{ID: "green", Vars: map[string]any{"first_sku": "MUG-01"}, Steps: map[string]flowi.RunStepDetail{
			"login":  did("passed", "POST https://shop.example.test/login", map[string]any{"status": 200, "headers": map[string]any{"Date": "Mon"}}),
			"list":   did("passed", "GET https://shop.example.test/products", map[string]any{"status": 200, "body": []any{map[string]any{"sku": "MUG-01"}}}),
			"create": did("passed", "POST https://shop.example.test/orders", map[string]any{"status": 201}),
		}},
	}
}

// failedRun is today's: the same requests, but list returned another product first and create was refused.
func failedRun() vm.SavedRun {
	return vm.SavedRun{
		Steps: flowi.RunSteps{ID: "bad", Status: "failed", Steps: []flowi.RunStep{
			step("login", "passed", 0, 210*time.Millisecond), step("list", "passed", 210*time.Millisecond, 360*time.Millisecond), step("create", "failed", 360*time.Millisecond, 850*time.Millisecond), step("pay", "skipped", 0, 0)}},
		Detail: flowi.RunDetail{ID: "bad", Vars: map[string]any{"first_sku": "TEE-XL"}, Steps: map[string]flowi.RunStepDetail{
			"login": did("passed", "POST https://shop.example.test/login", map[string]any{"status": 200, "headers": map[string]any{"Date": "Tue"}}),
			"list":  did("passed", "GET https://shop.example.test/products", map[string]any{"status": 200, "body": []any{map[string]any{"sku": "TEE-XL"}}}),
			"create": did("failed", "POST https://shop.example.test/orders", map[string]any{"status": 422},
				report.Check{Line: "status == 201", Verdict: "failed", Note: "was 422"}, report.Check{Line: "time < 1s", Verdict: "passed"}),
			"pay": did("skipped", "", nil),
		}},
	}
}

func TestInspectRuns_Given_an_earlier_step_returned_something_else_Then_that_step_is_the_first_difference(t *testing.T) {
	// Before: a failed run showed the failing step and nothing about the step before it that began the trouble.
	green, bad := greenRun(), failedRun()

	got := vm.InspectRuns(green, bad)

	if got.First == nil || got.First.Step != "list" || got.First.What != vm.DiffReceived || got.First.Failing {
		t.Fatalf("first difference %+v", got.First)
	}
	if len(got.First.Lines) == 0 || got.First.Lines[0].Kind != vm.LineDel {
		t.Errorf("lines %+v: the baseline's side should come first", got.First.Lines)
	}
	if got.RunID != "bad" || got.BaselineID != "green" {
		t.Errorf("ids %q %q", got.RunID, got.BaselineID)
	}
}

func TestInspectRuns_should_say_which_step_failed_and_which_check_said_so(t *testing.T) {
	got := vm.InspectRuns(greenRun(), failedRun())
	none := vm.InspectRuns(vm.SavedRun{}, greenRun())

	if got.Failure == nil || got.Failure.Step != "create" || got.Failure.Text != "create failed: check status == 201 (was 422)" {
		t.Fatalf("failure %+v", got.Failure)
	}
	if none.Failure != nil {
		t.Errorf("a run that passed has failure %+v", none.Failure)
	}
}

func TestInspectRuns_should_mark_changed_steps_and_carry_both_times_for_the_waterfall(t *testing.T) {
	green, bad := greenRun(), failedRun()

	got := vm.InspectRuns(green, bad)

	changed := map[string]bool{}
	for _, s := range got.Steps {
		changed[s.ID] = s.Changed
	}
	if changed["login"] || !changed["list"] || !changed["create"] || changed["pay"] {
		t.Errorf("changed %v: login differs only by its Date header and pay did not run", changed)
	}
	create := got.Steps[2]
	if create.Duration != 490*time.Millisecond || create.BaseDuration != 300*time.Millisecond || create.BaseStatus != "passed" {
		t.Errorf("create %+v", create)
	}
	if len(got.Vars) != 1 || got.Vars[0].Name != "first_sku" || got.Vars[0].Before != "MUG-01" || got.Vars[0].After != "TEE-XL" {
		t.Errorf("vars %+v", got.Vars)
	}
}

func TestInspectRuns_Given_only_the_failing_step_differs_Then_the_first_difference_is_that_step(t *testing.T) {
	green, bad := greenRun(), failedRun()
	bad.Detail.Steps["list"] = green.Detail.Steps["list"]

	got := vm.InspectRuns(green, bad)

	if got.First == nil || got.First.Step != "create" || got.First.What != vm.DiffStatus || !got.First.Failing {
		t.Fatalf("first difference %+v", got.First)
	}
}

func TestInspectRuns_Given_a_request_to_another_address_Then_it_is_a_difference_in_what_was_sent(t *testing.T) {
	green, bad := greenRun(), failedRun()
	bad.Detail.Steps["list"] = did("passed", "GET https://shop.example.test/products?in_stock=true", green.Detail.Steps["list"].Outputs)

	got := vm.InspectRuns(green, bad)

	if got.First == nil || got.First.Step != "list" || got.First.What != vm.DiffSent {
		t.Fatalf("first difference %+v", got.First)
	}
}

func TestInspectRuns_Given_runs_that_differ_only_in_headers_Then_there_is_no_first_difference(t *testing.T) {
	// A Date header differs on every run: comparing it would blame the first step every time.
	green, same := greenRun(), greenRun()
	same.Steps.ID, same.Detail.ID = "again", "again"
	same.Detail.Steps["login"] = did("passed", "POST https://shop.example.test/login", map[string]any{"status": 200, "headers": map[string]any{"Date": "Wed"}, "time": 999})

	got := vm.InspectRuns(green, same)

	if got.First != nil {
		t.Fatalf("first difference %+v", got.First)
	}
}

func TestInspectRuns_Given_no_baseline_Then_it_lists_the_steps_and_names_no_difference(t *testing.T) {
	got := vm.InspectRuns(vm.SavedRun{}, failedRun())

	if got.First != nil || len(got.Steps) != 4 || got.Steps[1].Changed || got.BaselineID != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestInspectStep_should_diff_what_was_sent_and_received_and_keep_this_runs_checks(t *testing.T) {
	green, bad := greenRun(), failedRun()
	create := bad.Detail.Steps["create"]
	create.Checks = nil
	create.Problems = []string{"status was 422"}
	bad.Detail.Steps["create"] = create

	got := vm.InspectStep(green, bad, "create")

	if kinds(got.Sent) != " POST https://shop.example.test/orders\n" {
		t.Errorf("sent %q", kinds(got.Sent))
	}
	if want := " {\n-  \"status\": 201\n+  \"status\": 422\n }\n"; kinds(got.Received) != want {
		t.Errorf("received %q", kinds(got.Received))
	}
	if len(got.Problems) != 1 {
		t.Errorf("problems %v", got.Problems)
	}
}

func TestInspectStep_Given_no_baseline_Then_the_lines_are_shown_as_they_are_not_as_all_added(t *testing.T) {
	// With nothing to compare with, a diff against an empty run would read every line as added.
	got := vm.InspectStep(vm.SavedRun{}, failedRun(), "create")

	if kinds(got.Sent) != " POST https://shop.example.test/orders\n" || kinds(got.Received) != " {\n   \"status\": 422\n }\n" {
		t.Errorf("sent %q received %q", kinds(got.Sent), kinds(got.Received))
	}
}

func TestRunHistory_Inspect_should_read_both_runs_and_lay_them_side_by_side(t *testing.T) {
	// Arrange
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	green, bad := greenRun(), failedRun()
	b.RunDetails = map[string]flowi.RunDetail{"green": green.Detail, "bad": bad.Detail}
	b.RunStepList = map[string]flowi.RunSteps{"green": green.Steps, "bad": bad.Steps}
	w := vmtest.SyncWorker()
	h := vm.NewRunHistory(b, w, vm.NewFlowDoc(b, w, b.Cols[0], f))
	var got vm.RunInspection
	var one vm.StepInspection
	var err1, err2 error

	// Act
	h.Inspect("bad", "green", func(v vm.RunInspection, err error) { got, err1 = v, err })
	h.InspectOne("bad", "green", "list", func(v vm.StepInspection, err error) { one, err2 = v, err })

	// Assert
	if err1 != nil || err2 != nil || got.First == nil || got.First.Step != "list" {
		t.Fatalf("inspection %+v err %v %v", got, err1, err2)
	}
	if len(one.Received) == 0 {
		t.Errorf("step %+v", one)
	}
}

func TestRunHistory_Inspect_Given_a_baseline_that_cannot_be_read_Then_it_reports_the_error(t *testing.T) {
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	bad := failedRun()
	b.RunDetails = map[string]flowi.RunDetail{"bad": bad.Detail}
	b.RunStepList = map[string]flowi.RunSteps{"bad": bad.Steps}
	w := vmtest.SyncWorker()
	h := vm.NewRunHistory(b, w, vm.NewFlowDoc(b, w, b.Cols[0], f))
	var err error

	h.Inspect("bad", "gone", func(_ vm.RunInspection, e error) { err = e })

	if err == nil {
		t.Fatal("a missing baseline was not reported")
	}
}

// withRequest gives step id of run the request a newer report keeps, and the variables and outcomes at the step.
func withRequest(run vm.SavedRun, id string, req *report.SentRequest, vars map[string]any, outcomes ...string) vm.SavedRun {
	d := run.Detail.Steps[id]
	d.Request, d.Vars, d.HasVars, d.Outcomes = req, vars, vars != nil, outcomes
	run.Detail.Steps[id] = d
	return run
}

func TestInspectStep_Given_both_runs_kept_the_request_Then_a_header_and_body_difference_is_a_sent_diff(t *testing.T) {
	// Before: a saved run kept only "METHOD url", so a changed header or body field never showed in the Sent tab.
	// Arrange
	green := withRequest(greenRun(), "create", &report.SentRequest{Headers: []report.Header{{Name: "X-Mode", Value: "a"}}, Body: "{\n  \"sku\": \"MUG-01\"\n}"}, nil)
	bad := withRequest(failedRun(), "create", &report.SentRequest{Headers: []report.Header{{Name: "X-Mode", Value: "a"}}, Body: "{\n  \"sku\": \"TEE-XL\"\n}"}, nil)

	// Act
	got := vm.InspectStep(green, bad, "create")
	runs := vm.InspectRuns(green, bad)

	// Assert
	want := " POST https://shop.example.test/orders\n X-Mode: a\n \n {\n-  \"sku\": \"MUG-01\"\n+  \"sku\": \"TEE-XL\"\n }\n"
	if !got.SentFull || kinds(got.Sent) != want {
		t.Errorf("sent %q full %v", kinds(got.Sent), got.SentFull)
	}
	if runs.First == nil || runs.First.Step != "list" {
		t.Errorf("list still differs first: %+v", runs.First)
	}
}

func TestInspectRuns_Given_only_a_volatile_header_differs_Then_the_step_did_not_ask_for_something_else(t *testing.T) {
	// Before: an id made for each call (Idempotency-Key, the example's X-Trace) marked every step as differing.
	for _, name := range []string{"Idempotency-Key", "X-Trace"} {
		// Arrange
		green := withRequest(greenRun(), "login", &report.SentRequest{Headers: []report.Header{{Name: name, Value: "k1"}}}, nil)
		bad := withRequest(failedRun(), "login", &report.SentRequest{Headers: []report.Header{{Name: name, Value: "k2"}}}, nil)

		// Act
		got := vm.InspectRuns(green, bad)

		// Assert
		if got.Steps[0].Changed {
			t.Errorf("%s: login marked as differing: %+v", name, got.Steps[0])
		}
	}
}

func TestInspectStep_Given_an_older_baseline_without_the_request_Then_only_the_address_is_compared(t *testing.T) {
	// Before it would have shown every header of the new run as added against a baseline that never kept them.
	// Arrange
	green := greenRun()
	bad := withRequest(failedRun(), "create", &report.SentRequest{Headers: []report.Header{{Name: "X-Mode", Value: "a"}}}, nil)

	// Act
	got := vm.InspectStep(green, bad, "create")

	// Assert
	if got.SentFull || kinds(got.Sent) != " POST https://shop.example.test/orders\n" {
		t.Errorf("sent %q full %v", kinds(got.Sent), got.SentFull)
	}
}

func TestInspectStep_Given_variables_kept_at_the_step_Then_they_are_laid_beside_the_baselines(t *testing.T) {
	// Before: only the variables at the very end of a run were compared, so a value that moved at one step and was
	// overwritten later was invisible.
	// Arrange
	green := withRequest(greenRun(), "list", nil, map[string]any{"first_sku": "MUG-01", "gone": 1, "same": "x"})
	bad := withRequest(failedRun(), "list", nil, map[string]any{"first_sku": "TEE-XL", "same": "x", "added": true})

	// Act
	got := vm.InspectStep(green, bad, "list")

	// Assert
	byName := map[string]vm.ValueRow{}
	for _, r := range got.Vars {
		byName[r.Name] = r
	}
	if !got.HasVars || len(got.Vars) != 4 {
		t.Fatalf("rows %+v", got.Vars)
	}
	if r := byName["first_sku"]; !r.Changed || r.Before != "MUG-01" || r.Value != "TEE-XL" {
		t.Errorf("first_sku %+v", r)
	}
	if r := byName["same"]; r.Changed {
		t.Errorf("same %+v", r)
	}
	if r := byName["gone"]; !r.Gone || !r.Changed {
		t.Errorf("gone %+v", r)
	}
	if r := byName["added"]; !r.Changed || r.HadBefore {
		t.Errorf("added %+v", r)
	}
}

func TestInspectStep_Given_a_baseline_that_kept_no_variables_Then_nothing_is_called_changed(t *testing.T) {
	// Arrange
	bad := withRequest(failedRun(), "list", nil, map[string]any{"first_sku": "TEE-XL"})

	// Act
	got := vm.InspectStep(greenRun(), bad, "list")

	// Assert
	if len(got.Vars) != 1 || got.Vars[0].Changed {
		t.Errorf("rows %+v: a baseline with nothing to compare cannot make a value look changed", got.Vars)
	}
}

func TestInspectStep_Given_extracted_values_and_outcomes_Then_they_are_listed_with_their_routes(t *testing.T) {
	// Arrange
	green := greenRun()
	bad := withRequest(failedRun(), "create", nil, nil, "success", "out-of-stock", "failure")
	d := bad.Detail.Steps["create"]
	d.Outputs = map[string]any{"status": 422, "order_id": "o-9", "body": map[string]any{}}
	bad.Detail.Steps["create"] = d
	flow := model.Flow{Nodes: []model.Node{
		{ID: "login"}, {ID: "list"}, {ID: "create"},
		{ID: "pay"}, // follows create on success
		{ID: "log-fail", AfterFailureOf: []string{"create"}},
	}}

	// Act
	got := vm.InspectStep(green, bad, "create")
	rows := vm.RouteOutcomes(got.Outcomes, flow, "create")

	// Assert
	if len(got.Extracted) != 1 || got.Extracted[0].Name != "order_id" || got.Extracted[0].Value != "o-9" {
		t.Errorf("extracted %+v", got.Extracted)
	}
	if len(rows) != 3 || rows[0].To[0] != "pay" || rows[2].To[0] != "log-fail" {
		t.Errorf("routes %+v", rows)
	}
	if !rows[1].Dangling || rows[0].Dangling || rows[2].Dangling {
		t.Errorf("only the named outcome with nothing connected is dangling: %+v", rows)
	}
}

func TestInspectRuns_Given_declared_outputs_Then_they_are_produced_in_declared_order_beside_the_baseline(t *testing.T) {
	// Arrange
	green, bad := greenRun(), failedRun()
	green.Detail.Declared = []report.OutputValue{{Name: "order_id", Value: "o-1"}, {Name: "total", Value: 39.8}}
	bad.Detail.Declared = []report.OutputValue{{Name: "total", Value: 59.7}, {Name: "order_id", Value: "o-1"}}

	// Act
	got := vm.InspectRuns(green, bad)

	// Assert
	if len(got.Produced) != 2 || got.Produced[0].Name != "total" || !got.Produced[0].Changed || got.Produced[1].Changed {
		t.Errorf("produced %+v", got.Produced)
	}
}

func TestRunReportInput_should_detail_the_failing_and_the_first_differing_step_and_hold_every_step(t *testing.T) {
	// Arrange
	green, bad := greenRun(), failedRun()

	// Act
	in := vm.RunReportInput("checkout", "staging", "last green run (14:03)", green, bad)

	// Assert
	if in.RunID != "bad" || in.Env != "staging" || in.Baseline != "last green run (14:03)" || len(in.Steps) != 4 {
		t.Fatalf("input %+v", in)
	}
	detailed := []string{}
	for _, st := range in.Steps {
		if st.Detailed {
			detailed = append(detailed, st.ID)
		}
	}
	if len(detailed) != 2 || detailed[0] != "list" || detailed[1] != "create" {
		t.Errorf("detailed %v", detailed)
	}
	if in.First == "" || len(in.FirstLines) == 0 || in.Failure == "" {
		t.Errorf("first %q lines %v failure %q", in.First, in.FirstLines, in.Failure)
	}
	if list := in.Steps[1]; !list.Changed || len(list.ReceivedDiff) == 0 {
		t.Errorf("list %+v", list)
	}
}

func TestRunHistory_ReportInput_Given_no_baseline_Then_the_run_is_laid_out_alone(t *testing.T) {
	// Arrange
	b, f := flowFixture()
	b.Cols[0].Flows = []model.Flow{f}
	bad := failedRun()
	b.RunDetails = map[string]flowi.RunDetail{"bad": bad.Detail}
	b.RunStepList = map[string]flowi.RunSteps{"bad": bad.Steps}
	w := vmtest.SyncWorker()
	h := vm.NewRunHistory(b, w, vm.NewFlowDoc(b, w, b.Cols[0], f))
	var got bugreportInput
	var err error

	// Act
	h.ReportInput("bad", "", "checkout", "", func(v bugreportInput, e error) { got, err = v, e })

	// Assert
	if err != nil || got.RunID != "bad" || got.Baseline != "" || got.First != "" || got.Failure == "" {
		t.Fatalf("input %+v err %v", got, err)
	}
}

// Before: a check on another step's answer failed and that step's request and response were left out of the report.
func TestRunReportInput_Given_a_failed_check_about_another_step_Then_that_step_is_detailed_too(t *testing.T) {
	bad := failedRun()
	bad.Detail.Steps["create"] = did("failed", "", nil, report.Check{Line: "nodes.login.status == 201", Verdict: "failed", Note: "was 200"})

	in := vm.RunReportInput("checkout", "staging", "", vm.SavedRun{}, bad)

	for _, st := range in.Steps {
		if want := st.ID == "create" || st.ID == "login"; st.Detailed != want {
			t.Errorf("%s detailed %v, want %v", st.ID, st.Detailed, want)
		}
	}
}

// Before: a step that failed an assertion written in a hook was shown with "Assertions 0".
func TestInspectRuns_Given_an_assertion_only_the_problems_name_Then_it_is_listed_as_failed(t *testing.T) {
	bad := failedRun()
	d := did("failed", "", nil, report.Check{Line: "time < 1s", Verdict: "passed"})
	d.Problems = []string{"FLW-RUN-001: assertion failed: response.status < 300 — got 422", "FLW-RUN-005: value \"id\" found nothing"}
	bad.Detail.Steps["create"] = d

	checks := vm.InspectStep(vm.SavedRun{}, bad, "create").Checks

	if len(checks) != 2 || checks[1].Verdict != "failed" || checks[1].Line != "response.status < 300 — got 422" {
		t.Fatalf("checks %+v", checks)
	}
}

// Before: the card listed two X-Trace ids beside the real difference.
func TestCompareRuns_Given_a_made_id_beside_a_real_difference_Then_only_the_real_one_is_shown(t *testing.T) {
	step := func(trace, email string) flowi.RunStepDetail {
		return flowi.RunStepDetail{Status: "passed", Sent: "POST http://x.test/login", Request: &report.SentRequest{
			Headers: []report.Header{{Name: "X-Trace", Value: trace}}, Body: email,
		}}
	}
	was, now := step("aaa", "one@example.test"), step("bbb", "two@example.test")

	got := vm.ShownSentDiff(was, now)

	for _, l := range got {
		if strings.Contains(l.Text, "X-Trace") {
			t.Fatalf("%+v", got)
		}
	}
	if len(got) == 0 {
		t.Fatal("the body's difference is gone")
	}
}
