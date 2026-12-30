// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// openWithRuns opens the Signup flow of a collection whose saved runs are runs (newest first), with the per-run
// records the Runs tab reads when one is opened.
func openWithRuns(t *testing.T, runs []flowi.RunSummary, details map[string]flowi.RunDetail, steps map[string]flowi.RunSteps) (*bridge.FlowService, bridge.FlowView, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, RunList: runs, RunDetails: details, RunStepList: steps}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().LoadHistory(v.Node)
	return app.Flows(), v, b
}

func twoRuns() []flowi.RunSummary {
	return []flowi.RunSummary{
		{ID: "new", Status: "failed", Nodes: []flowi.RunNodeSummary{{ID: "a", Status: "passed"}, {ID: "b", Status: "failed", Duration: 20 * time.Millisecond}}},
		{ID: "old", Status: "passed", Nodes: []flowi.RunNodeSummary{{ID: "a", Status: "passed"}, {ID: "b", Status: "passed", Duration: 50 * time.Millisecond}}},
	}
}

func TestFlowService_CompareRuns_Given_two_saved_runs_Then_the_step_that_changed_is_marked_and_a_bad_index_gives_nothing(t *testing.T) {
	// Arrange
	flows, v, _ := openWithRuns(t, twoRuns(), nil, nil)

	// Act
	rows := flows.CompareRuns(v.Node, 1, 0)
	none := flows.CompareRuns(v.Node, 0, 7)

	// Assert
	if len(rows) != 2 || rows[0].Changed || !rows[1].Changed || rows[1].Before != "passed" || rows[1].After != "failed" {
		t.Fatalf("rows %+v", rows)
	}
	if none == nil || len(none) != 0 {
		t.Errorf("an index that is not a run: %#v", none)
	}
}

func TestFlowService_CompareRunDetail_Given_two_runs_Then_the_outputs_and_the_variables_that_differ_are_listed_and_a_missing_record_is_an_error(t *testing.T) {
	// Arrange
	details := map[string]flowi.RunDetail{
		"old": {ID: "old", Outputs: map[string]map[string]any{"b": {"status": 200}}, Vars: map[string]any{"x": "1"}},
		"new": {ID: "new", Outputs: map[string]map[string]any{"b": {"status": 500}}, Vars: map[string]any{"x": "2"}},
	}
	flows, v, _ := openWithRuns(t, twoRuns(), details, nil)
	flowsMissing, vMissing, _ := openWithRuns(t, twoRuns(), nil, nil)

	// Act
	got, err := flows.CompareRunDetail(v.Node, 1, 0)
	_, missing := flowsMissing.CompareRunDetail(vMissing.Node, 1, 0)

	// Assert
	if err != nil || len(got.Steps["b"]) == 0 || len(got.Vars) != 1 || got.Vars[0].Name != "x" || got.Vars[0].Before != "1" || got.Vars[0].After != "2" {
		t.Fatalf("comparison %+v, err %v", got, err)
	}
	if missing == nil || !strings.Contains(missing.Error(), "no run") {
		t.Errorf("a run whose record is gone: %v", missing)
	}
}

func TestFlowService_DeleteRun_Given_a_run_Then_only_that_run_goes_and_ClearRuns_says_how_many_it_removed(t *testing.T) {
	// Arrange
	flows, v, b := openWithRuns(t, twoRuns(), nil, nil)

	// Act
	err := flows.DeleteRun(v.Node, "new")
	left := flows.CompareRuns(v.Node, 0, 0) // one run left: compared with itself
	n, clearErr := flows.ClearRuns(v.Node)
	nothing, secondErr := flows.ClearRuns(v.Node)

	// Assert
	if err != nil || len(left) != 2 || left[0].Changed {
		t.Fatalf("delete: %v, rows %+v", err, left)
	}
	if clearErr != nil || n != 1 || secondErr != nil || nothing != 0 {
		t.Errorf("cleared %d (%v), then %d (%v)", n, clearErr, nothing, secondErr)
	}
	if got := countCalls(b, "DeleteFlowRun new"); got != 1 {
		t.Errorf("the run was deleted %d times", got)
	}
}

func TestFlowService_DeleteRun_Given_the_store_refuses_Then_the_error_reaches_the_caller(t *testing.T) {
	// Arrange
	flows, v, b := openWithRuns(t, twoRuns(), nil, nil)
	b.Mu.Lock()
	b.NewErr = errors.New("disk full")
	b.Mu.Unlock()

	// Act
	err := flows.DeleteRun(v.Node, "new")
	_, clearErr := flows.ClearRuns(v.Node)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "disk full") || clearErr == nil {
		t.Fatalf("delete %v, clear %v", err, clearErr)
	}
}

func TestFlowService_RunSteps_Given_a_saved_run_Then_the_steps_list_reads_like_a_live_run_and_an_unknown_run_is_an_error(t *testing.T) {
	// Arrange
	steps := map[string]flowi.RunSteps{"new": {ID: "new", Status: "failed", Steps: []flowi.RunStep{
		{ID: "a", Status: "passed", Instances: 1, End: 10 * time.Millisecond},
		{ID: "b", Status: "failed", Instances: 1, Code: 500, Start: 10 * time.Millisecond, End: 40 * time.Millisecond},
	}}}
	flows, v, _ := openWithRuns(t, twoRuns(), nil, steps)

	// Act
	got, err := flows.RunSteps(v.Node, "new")
	_, missing := flows.RunSteps(v.Node, "gone")
	line, timelineErr := flows.RunTimelineOf(v.Node, "new")
	_, noTimeline := flows.RunTimelineOf(v.Node, "gone")

	// Assert
	if err != nil || !got.Failed || len(got.FailedSteps) != 1 || got.FailedSteps[0] != "b" || got.Statuses["a"] != "passed" || len(got.Timeline) != 2 {
		t.Fatalf("saved run %+v, err %v", got, err)
	}
	if missing == nil || noTimeline == nil {
		t.Errorf("a run that is not saved: steps %v, timeline %v", missing, noTimeline)
	}
	if timelineErr != nil || len(line.Steps) != 2 {
		t.Errorf("timeline %+v, err %v", line, timelineErr)
	}
}

func TestFlowService_SavedStepData_Given_a_saved_run_Then_a_step_shows_its_outputs_and_an_unknown_run_is_an_error(t *testing.T) {
	// Arrange
	details := map[string]flowi.RunDetail{"new": {ID: "new", Steps: map[string]flowi.RunStepDetail{"b": {Status: "failed", Outputs: map[string]any{"status": 500}}}}}
	steps := map[string]flowi.RunSteps{"new": {ID: "new", Status: "failed", Steps: []flowi.RunStep{{ID: "b", Status: "failed", Instances: 1}}}}
	flows, v, _ := openWithRuns(t, twoRuns(), details, steps)

	// Act
	got, err := flows.SavedStepData(v.Node, "new", "b")
	_, missing := flows.SavedStepData(v.Node, "gone", "b")

	// Assert
	if err != nil || got.Status != "failed" || len(got.Output) != 1 {
		t.Fatalf("step data %+v, err %v", got, err)
	}
	if missing == nil {
		t.Error("no error for a run that is not saved")
	}
}
