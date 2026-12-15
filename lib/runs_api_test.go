// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/report"
)

func saveReport(t *testing.T, dir, id string, status string, nodes ...report.Node) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := report.WriteJSON(f, report.Run{ID: id, Kind: "flow", Env: "local", Status: status, Duration: 3 * time.Second, Nodes: nodes}); err != nil {
		t.Fatal(err)
	}
}

func TestFlowRuns_should_list_saved_runs_newest_first_and_skip_unreadable_files(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	saveReport(t, dir, "01A", "passed", report.Node{ID: "login", Type: "request", Status: "passed", Duration: 120 * time.Millisecond})
	saveReport(t, dir, "01C", "failed", report.Node{ID: "login", Type: "request", Status: "failed"})
	if err := os.WriteFile(filepath.Join(dir, "01B.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := w.Runs().List(target, 0)

	if len(got) != 2 || got[0].ID != "01C" || got[1].ID != "01A" {
		t.Fatalf("runs %+v", got)
	}
	if n := got[1].Nodes[0]; got[1].Duration != 3*time.Second || n.ID != "login" || n.Duration != 120*time.Millisecond {
		t.Fatalf("summary %+v", got[1])
	}
	if one := w.Runs().List(target, 1); len(one) != 1 || one[0].ID != "01C" {
		t.Fatalf("limit: %+v", one)
	}
}

func TestFlowRuns_Given_no_runs_Then_empty(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Flows().Find("user-creation", "")

	if got := w.Runs().List(target, 0); len(got) != 0 {
		t.Fatalf("runs %+v", got)
	}
}

func TestFlowRunDetail_should_return_each_nodes_outputs_and_the_final_variables(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create(filepath.Join(dir, "01A.json"))
	_ = report.WriteJSON(f, report.Run{ID: "01A", Kind: "flow", Status: "passed", Vars: map[string]any{"token": "abc"},
		Nodes: []report.Node{{ID: "login", Type: "request", Status: "passed", Outputs: map[string]any{"status": 200, "body": map[string]any{"ok": true}}}}})
	_ = f.Close()

	// Act
	got, err := w.Runs().Detail(target, "01A")

	// Assert
	if err != nil || got.Vars["token"] != "abc" {
		t.Fatalf("detail %+v err %v", got, err)
	}
	if body, _ := got.Outputs["login"]["body"].(map[string]any); body["ok"] != true {
		t.Fatalf("outputs %+v", got.Outputs)
	}
}

func TestFlowRunDetail_should_record_what_each_step_did_including_steps_inside_a_batch(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create(filepath.Join(dir, "01B.json"))
	_ = report.WriteJSON(f, report.Run{ID: "01B", Kind: "flow", Status: "failed", Nodes: []report.Node{{ID: "each", Type: "batch", Status: "failed", Lanes: []report.Lane{{Label: "1", Nodes: []report.Node{
		{ID: "create", Type: "request", Status: "failed", Outputs: map[string]any{"status": 500},
			Checks:      []report.Check{{Line: "status == 201", Verdict: "failed", Note: "was 500"}},
			Diagnostics: []report.Diagnostic{{Code: "FLW-RUN-001", Message: "the server said no"}}},
	}}}}}})
	_ = f.Close()

	// Act
	got, err := w.Runs().Detail(target, "01B")

	// Assert
	step := got.Steps["create"]
	if err != nil || step.Status != "failed" || step.Outputs["status"] != float64(500) {
		t.Fatalf("steps %+v err %v", got.Steps, err)
	}
	if len(step.Checks) != 1 || step.Checks[0].Note != "was 500" || len(step.Problems) != 1 || step.Problems[0] != "the server said no" {
		t.Errorf("step %+v: its checks and problems were not read", step)
	}
	if _, ok := got.Steps["each"]; !ok {
		t.Errorf("steps %+v: the batch itself is missing", got.Steps)
	}
}

func TestFlowRunDetail_Given_a_request_that_was_retried_Then_sent_is_its_last_attempt(t *testing.T) {
	// Before: a saved step kept its attempts in the file but the detail dropped them, so two runs could not be compared
	// by what they asked for, only by what came back.
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create(filepath.Join(dir, "01C.json"))
	_ = report.WriteJSON(f, report.Run{ID: "01C", Kind: "flow", Status: "passed", Nodes: []report.Node{
		{ID: "list", Type: "request", Status: "passed", Attempts: []report.Attempt{
			{N: 1, Method: "GET", URL: "https://shop.example.test/products?page=1", Status: 503},
			{N: 2, Method: "GET", URL: "https://shop.example.test/products?page=2", Status: 200}}},
		{ID: "pause", Type: "wait", Status: "passed"}}})
	_ = f.Close()

	got, err := w.Runs().Detail(target, "01C")

	if err != nil || got.Steps["list"].Sent != "GET https://shop.example.test/products?page=2" {
		t.Fatalf("sent %q err %v", got.Steps["list"].Sent, err)
	}
	if got.Steps["pause"].Sent != "" {
		t.Errorf("a step that sent nothing has sent %q", got.Steps["pause"].Sent)
	}
}

func TestFlowRunDetail_Given_an_id_that_climbs_out_of_the_runs_folder_Then_refuses_it(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Flows().Find("user-creation", "")

	for _, id := range []string{"../../flowi", "a/b", "", ".."} {
		if _, err := w.Runs().Detail(target, id); err == nil {
			t.Errorf("run id %q was accepted", id)
		}
	}
}

func TestDeleteFlowRun_Given_a_saved_run_When_deleted_Then_only_that_run_is_gone(t *testing.T) {
	// Before: saved runs could not be removed from the app; they piled up until the engine pruned the oldest.
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	saveReport(t, dir, "01A", "passed")
	saveReport(t, dir, "01B", "failed")

	err = w.Runs().Delete(target, "01A")
	again := w.Runs().Delete(target, "01A")

	got := w.Runs().List(target, 0)
	if err != nil || again != nil || len(got) != 1 || got[0].ID != "01B" {
		t.Fatalf("err %v again %v runs %+v", err, again, got)
	}
}

func TestDeleteFlowRun_Given_an_id_that_climbs_out_of_the_runs_folder_Then_refuses_it(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}

	err = w.Runs().Delete(target, "../../flows/x")

	if err == nil {
		t.Fatal("deleted a path outside the runs folder")
	}
}

func TestClearFlowRuns_Given_saved_runs_and_a_broken_one_When_cleared_Then_every_report_is_gone_and_other_files_stay(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	saveReport(t, dir, "01A", "passed")
	saveReport(t, dir, "01B", "failed")
	if err := os.WriteFile(filepath.Join(dir, "01C.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	n, err := w.Runs().Clear(target)

	_, kept := os.Stat(filepath.Join(dir, "notes.txt"))
	if err != nil || n != 3 || len(w.Runs().List(target, 0)) != 0 || kept != nil {
		t.Fatalf("n %d err %v runs %+v kept %v", n, err, w.Runs().List(target, 0), kept)
	}
}

func TestClearFlowRuns_Given_a_flow_never_run_Then_nothing_is_removed(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}

	n, err := w.Runs().Clear(target)

	if err != nil || n != 0 {
		t.Fatalf("n %d err %v", n, err)
	}
}

func TestFlowRunSteps_Given_a_batch_with_a_step_inside_Then_the_instances_fold_into_one_step_on_the_runs_clock(t *testing.T) {
	// Before: a saved run could only be read as top-level outcomes, so there was no way to show its steps or a timeline.
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
	run := report.Run{ID: "01A", Kind: "flow", Status: "failed", Started: t0, Duration: 3 * time.Second, Nodes: []report.Node{
		{ID: "login", Type: "request", Status: "passed", Started: t0, Duration: 200 * time.Millisecond, Attempts: []report.Attempt{{N: 1, Status: 200}}},
		{ID: "each", Type: "batch", Status: "failed", Started: t0.Add(300 * time.Millisecond), Duration: 2 * time.Second, Lanes: []report.Lane{
			{Label: "1", Nodes: []report.Node{{ID: "pay", Type: "request", Status: "passed", Started: t0.Add(400 * time.Millisecond), Duration: 500 * time.Millisecond, Attempts: []report.Attempt{{N: 1, Status: 201}}}}},
			{Label: "2", Nodes: []report.Node{{ID: "pay", Type: "request", Status: "failed", Started: t0.Add(1 * time.Second), Duration: 700 * time.Millisecond, Attempts: []report.Attempt{{N: 1, Status: 500}}}}},
		}},
	}}
	f, err := os.Create(filepath.Join(dir, "01A.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := report.WriteJSON(f, run); err != nil {
		t.Fatal(err)
	}
	f.Close()

	got, err := w.Runs().Steps(target, "01A")

	if err != nil || len(got.Steps) != 3 || got.Status != "failed" {
		t.Fatalf("err %v steps %+v", err, got)
	}
	login, each, pay := got.Steps[0], got.Steps[1], got.Steps[2]
	if login.ID != "login" || login.Code != 200 || login.Start != 0 || login.End != 200*time.Millisecond {
		t.Errorf("login %+v", login)
	}
	if each.ID != "each" || each.Start != 300*time.Millisecond || each.End != 2300*time.Millisecond {
		t.Errorf("each %+v", each)
	}
	if pay.ID != "pay" || pay.Instances != 2 || pay.Status != "failed" || pay.Code != 500 || pay.Start != 400*time.Millisecond || pay.End != 1700*time.Millisecond {
		t.Errorf("pay %+v", pay)
	}
}

func TestFlowRunSteps_Given_an_id_that_climbs_out_of_the_runs_folder_Then_refuses_it(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}

	_, err = w.Runs().Steps(target, "../x")

	if err == nil {
		t.Fatal("read a path outside the runs folder")
	}
}

func TestFlowRunDetail_Given_a_run_that_kept_the_request_and_variables_Then_each_step_has_them(t *testing.T) {
	// Before: a saved run held only the method and address of a request and the variables at the very end, so the
	// run inspector's Sent and Variables tabs could not show a difference in a header, a body or a mid-run variable.
	// Arrange
	w := demoWorkspace(t)
	target, _ := w.Flows().Find("user-creation", "")
	dir := filepath.Join(w.Collections().DataDir(target.Collection), "runs", string(target.Flow))
	saveReport(t, dir, "01D", "passed",
		report.Node{ID: "login", Type: "request", Status: "passed", Outcomes: []string{"success"},
			Attempts: []report.Attempt{{N: 1, Method: "POST", URL: "https://x.test/login"}},
			Request:  &report.SentRequest{Headers: []report.Header{{Name: "Accept", Value: "*/*"}}, Body: `{"user": "ann"}`},
			Vars:     map[string]any{"token": "t1"}},
		report.Node{ID: "wait", Type: "wait", Status: "passed"})

	// Act
	got, err := w.Runs().Detail(target, "01D")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	login := got.Steps["login"]
	if login.Request == nil || login.Request.Body != `{"user": "ann"}` || login.Request.Headers[0].Name != "Accept" {
		t.Errorf("request %+v", login.Request)
	}
	if !login.HasVars || login.Vars["token"] != "t1" || len(login.Outcomes) != 1 {
		t.Errorf("login %+v", login)
	}
	if got.Steps["wait"].HasVars {
		t.Error("a step with no variables kept says it has none")
	}
}
