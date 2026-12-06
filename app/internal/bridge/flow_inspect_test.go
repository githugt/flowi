// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// openInspectable opens a two-step flow whose backend holds a green run "g1" and a failed run "r1" of it.
func openInspectable(t *testing.T) (*bridge.FlowService, bridge.FlowView, *published, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log"},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c},
		NextRun: &vmtest.Running{Result: engine.RunResult{Status: engine.StatusFailed, RunID: "r1", Seed: 7}},
		RunList: []flowi.RunSummary{
			{ID: "r1", Status: "failed"},
			{ID: "part", Status: "passed", Partial: true, Purpose: "step"},
			{ID: "g1", Status: "passed"},
		},
		RunStepList: map[string]flowi.RunSteps{
			"g1": {ID: "g1", Status: "passed", Steps: []flowi.RunStep{{ID: "a", Status: "passed", Start: 0, End: 100 * time.Millisecond}, {ID: "b", Status: "passed", Start: 100 * time.Millisecond, End: 150 * time.Millisecond}}},
			"r1": {ID: "r1", Status: "failed", Steps: []flowi.RunStep{{ID: "a", Status: "passed", Start: 0, End: 120 * time.Millisecond}, {ID: "b", Status: "failed", Start: 120 * time.Millisecond, End: 400 * time.Millisecond}}},
		},
		RunDetails: map[string]flowi.RunDetail{
			"g1": {ID: "g1", Steps: map[string]flowi.RunStepDetail{
				"a": {Status: "passed", Sent: "GET https://x.test/a", Outputs: map[string]any{"status": 200, "body": "in stock"}},
				"b": {Status: "passed", Sent: "GET https://x.test/b", Outputs: map[string]any{"status": 200}}}},
			"r1": {ID: "r1", Steps: map[string]flowi.RunStepDetail{
				"a": {Status: "passed", Sent: "GET https://x.test/a", Outputs: map[string]any{"status": 200, "body": "sold out"}},
				"b": {Status: "failed", Sent: "GET https://x.test/b", Outputs: map[string]any{"status": 422}}}},
		},
	}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	flows := app.Flows()
	v, err := flows.Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return flows, v, pub, b
}

func TestFlowService_Run_should_say_which_saved_run_it_made(t *testing.T) {
	// Before: the run view held statuses but not the id of the report the run was saved as, so nothing on screen could
	// read that report back to compare it.
	flows, v, pub, _ := openInspectable(t)

	flows.Run(v.Node, nil)
	got := pub.last["flowrun"].(bridge.FlowRunEvent).Run

	if got.RunID != "r1" {
		t.Fatalf("run id %q", got.RunID)
	}
}

func TestFlowService_LoadHistory_should_say_which_runs_are_runs_of_the_flow_itself(t *testing.T) {
	// Before: a row had only a label and a status, so a part run that passed looked like a green run to compare with.
	flows, v, pub, _ := openInspectable(t)

	flows.LoadHistory(v.Node)
	rows := pub.last["flowhistory"].(bridge.HistoryEvent).Runs

	if len(rows) != 3 || !rows[0].Counted || rows[1].Counted || !rows[2].Counted {
		t.Fatalf("rows %+v", rows)
	}
}

func TestFlowService_InspectRun_should_name_the_first_step_that_differs_from_the_baseline(t *testing.T) {
	flows, v, _, _ := openInspectable(t)

	got, err := flows.InspectRun(v.Node, "r1", "g1")

	if err != nil || got.First == nil || got.First.Step != "a" || got.First.What != "received" || got.First.Failing {
		t.Fatalf("inspection %+v err %v", got, err)
	}
	if got.Failure == nil || got.Failure.Step != "b" || len(got.Steps) != 2 || !got.Steps[0].Changed || got.Steps[1].BaseDurationMs != 50 {
		t.Errorf("inspection %+v", got)
	}
}

func TestFlowService_InspectStep_should_diff_one_step_and_report_an_unreadable_run(t *testing.T) {
	flows, v, _, _ := openInspectable(t)

	got, err := flows.InspectStep(v.Node, "r1", "g1", "a")
	_, gone := flows.InspectStep(v.Node, "r1", "missing", "a")

	if err != nil || len(got.Received) == 0 || len(got.Sent) != 1 || got.Sent[0].Kind != "same" {
		t.Fatalf("step %+v err %v", got, err)
	}
	if gone == nil {
		t.Error("an unreadable baseline was not reported")
	}
}

// openRerunnable opens a flow whose step "a" sets vars.x and whose step "b" logs it, and runs it once.
func openRerunnable(t *testing.T) (*bridge.FlowService, bridge.FlowView, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "{{vars.x}}"}}},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	flows := app.Flows()
	v, err := flows.Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed, RunID: "r1", Report: report.Run{Vars: map[string]any{"x": "1"}}}}
	flows.Run(v.Node, nil)
	return flows, v, b
}

func TestFlowService_PartInputs_should_offer_the_variable_a_run_from_that_step_reads(t *testing.T) {
	// Before: the window could re-run from a step but not with another value, so "would it pass with this input?" meant
	// editing and saving the flow.
	flows, v, _ := openRerunnable(t)

	got, err := flows.PartInputs(v.Node, "b", "from")
	_, bad := flows.PartInputs(v.Node, "b", "sideways")

	if err != nil || len(got) != 1 || got[0].Name != "x" || got[0].Value != "1" || len(got[0].Readers) != 1 || got[0].Readers[0] != "b" {
		t.Fatalf("inputs %+v err %v", got, err)
	}
	if bad == nil {
		t.Error("an unknown scope was accepted")
	}
}

func TestFlowService_RunPartEdited_should_run_from_the_step_with_the_edit_and_refuse_an_unknown_step(t *testing.T) {
	flows, v, b := openRerunnable(t)
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed, RunID: "r2"}}

	err := flows.RunPartEdited(v.Node, "b", "from", nil, map[string]string{"x": "MUG-01"})
	got := b.LastRunOptions
	missing := flows.RunPartEdited(v.Node, "zzz", "from", nil, nil)

	if err != nil || got.PriorVars["x"] != "MUG-01" || got.Purpose != engine.PurposeStep || len(got.Only) == 0 || got.Only[0] != "b" {
		t.Fatalf("err %v options %+v", err, got)
	}
	if missing == nil {
		t.Error("an unknown step was accepted")
	}
}

func TestFlowService_InspectStep_should_give_the_variables_extracted_values_and_routed_outcomes_of_the_step(t *testing.T) {
	// Before: the inspector's Variables tab held only the variables at the end of a run, and nothing said which outcome
	// a step ended with or where it went.
	// Arrange
	flows, v, _, b := openInspectable(t)
	g, r := b.RunDetails["g1"], b.RunDetails["r1"]
	ga, ra := g.Steps["a"], r.Steps["a"]
	ga.Vars, ga.HasVars, ra.Vars, ra.HasVars = map[string]any{"x": 1}, true, map[string]any{"x": 2}, true
	ra.Outcomes = []string{"success"}
	ra.Outputs = map[string]any{"status": 200, "sku": "TEE"}
	g.Steps["a"], r.Steps["a"] = ga, ra
	b.RunDetails["g1"], b.RunDetails["r1"] = g, r

	// Act
	got, err := flows.InspectStep(v.Node, "r1", "g1", "a")

	// Assert
	if err != nil || !got.HasVars || len(got.Vars) != 1 || !got.Vars[0].Changed || got.Vars[0].Before != "1" || got.Vars[0].Value != "2" {
		t.Fatalf("vars %+v err %v", got.Vars, err)
	}
	if len(got.Extracted) != 1 || got.Extracted[0].Name != "sku" {
		t.Errorf("extracted %+v", got.Extracted)
	}
	if len(got.Outcomes) != 1 || got.Outcomes[0].Name != "success" || len(got.Outcomes[0].To) != 1 || got.Outcomes[0].To[0] != "b" {
		t.Errorf("outcomes %+v: success of a leads to b", got.Outcomes)
	}
}

func TestFlowService_RunBugReport_should_write_the_run_as_masked_markdown(t *testing.T) {
	// Arrange
	flows, v, _, b := openInspectable(t)
	r := b.RunDetails["r1"]
	rb := r.Steps["b"]
	rb.Request = &report.SentRequest{Headers: []report.Header{{Name: "Authorization", Value: "Bearer typed-in"}}}
	rb.Outputs = map[string]any{"status": 422, "access_token": "tok-1"}
	r.Steps["b"] = rb
	b.RunDetails["r1"] = r

	// Act
	got, err := flows.RunBugReport(v.Node, "r1", "g1", "last green run (14:03)")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"Signup run r1: failed", "#### b (failed)", "first difference from the last green run (14:03)"} {
		if !containsText(got.Text, kept) {
			t.Errorf("missing %q:\n%s", kept, got.Text)
		}
	}
	for _, leaked := range []string{"typed-in", "tok-1"} {
		if containsText(got.Text, leaked) {
			t.Errorf("%q leaked:\n%s", leaked, got.Text)
		}
	}
	if len(got.Masked) == 0 {
		t.Error("no list of what was masked")
	}
}

func TestFlowService_SaveRunBundle_Given_no_file_dialogs_Then_it_says_so_and_writes_nothing(t *testing.T) {
	// Arrange
	flows, v, _, _ := openInspectable(t)

	// Act
	path, err := flows.SaveRunBundle(v.Node, "r1", "g1", "last green run")

	// Assert
	if err == nil || path != "" {
		t.Errorf("path %q err %v", path, err)
	}
}

func TestFlowService_RunPartEditedFrom_should_re_run_from_a_saved_run_and_list_its_inputs(t *testing.T) {
	// Before: edit and re-run was offered only for the run just made in this window.
	// Arrange
	flows, v, _, b := openInspectable(t)
	b.RunDetails["r1"] = flowi.RunDetail{ID: "r1", Vars: map[string]any{"x": "7"}, Outputs: map[string]map[string]any{"a": {"n": 1}}, Steps: b.RunDetails["r1"].Steps}
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed, RunID: "r2"}}

	// Act
	inputs, err := flows.SavedPartInputs(v.Node, "r1", "b")
	rerr := flows.RunPartEditedFrom(v.Node, "r1", "b", nil, map[string]string{"x": "9"})
	missing := flows.RunPartEditedFrom(v.Node, "gone", "b", nil, nil)

	// Assert
	if err != nil || rerr != nil || missing == nil {
		t.Fatalf("errors %v %v %v", err, rerr, missing)
	}
	if len(inputs) != 0 {
		t.Errorf("inputs %+v: step b reads no variable", inputs)
	}
	if got := b.LastRunOptions; got.PriorVars["x"] != float64(9) || got.Prior["a"]["n"] != 1 || got.Purpose != "step" {
		t.Errorf("options %+v", got)
	}
}

func containsText(s, sub string) bool { return strings.Contains(s, sub) }
