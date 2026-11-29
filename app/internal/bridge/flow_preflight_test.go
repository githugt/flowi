// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// Before: a missing variable or secret was found in the middle of a run, after the earlier steps had made their requests.
func TestFlowServicePreflight_should_say_what_the_environment_lacks_before_the_run(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{{ID: "a", Type: "log"}}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, Needs: []flowi.Need{{Kind: flowi.NeedSecretValue, Name: "token"}}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}

	lines, err := app.Flows().Preflight(v.Node)

	if err != nil || !slices.Equal(lines, []string{"The secret token has no value in staging."}) || !b.Called("PreflightFlow") {
		t.Fatalf("lines %q err %v calls %v", lines, err, b.CallLog())
	}
}

func TestFlowServicePreflight_Given_nothing_is_missing_Then_the_list_is_empty_not_null(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, _ := app.Flows().Open(flow.ID)

	lines, err := app.Flows().Preflight(v.Node)

	if err != nil || lines == nil || len(lines) != 0 {
		t.Fatalf("lines %#v err %v", lines, err)
	}
}

// Before: a run in a protected environment asked a generic question; the window could not say which steps write.
func TestFlowServiceWrites_should_name_the_steps_that_change_data_and_be_empty_not_null_for_a_read_only_flow(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{{ID: "a", Type: "log"}}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, FlowWritesOf: []flowi.FlowWrite{{Step: "login", Request: "auth/login", What: "POST"}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, _ := app.Flows().Open(flow.ID)

	lines, err := app.Flows().Writes(v.Node)
	b.Mu.Lock()
	b.FlowWritesOf = nil
	b.Mu.Unlock()
	none, errNone := app.Flows().Writes(v.Node)

	if err != nil || errNone != nil || !slices.Equal(lines, []string{"login: POST (auth/login)"}) || none == nil || len(none) != 0 || !b.Called("FlowWrites") {
		t.Fatalf("lines %q %v, none %#v %v", lines, err, none, errNone)
	}
}

// Before: a step run alone in a flow that had never run failed halfway with a template error.
func TestFlowServicePartProblems_Given_a_step_reads_one_that_has_not_run_Then_it_is_named_before_the_run(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "log"},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "{{nodes.a.status}}"}}},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().Select(v.Node, "b")

	// Act
	only, onlyErr := app.Flows().PartProblems(v.Node, "only")
	bad, badErr := app.Flows().PartProblems(v.Node, "sideways")

	// Assert
	if onlyErr != nil || len(only) != 1 || !strings.Contains(only[0], "b reads nodes.a.status") {
		t.Errorf("only: %q err %v", only, onlyErr)
	}
	if badErr == nil {
		t.Errorf("an unknown scope gave %q and no error", bad)
	}
}

// Before: a part run of a flow with no run in the window read the saved run without saying so.
func TestFlowServicePartSeedNote_Given_only_a_saved_run_has_the_earlier_results_Then_it_names_that_run(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "log"},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "{{nodes.a.status}}"}}},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	b.RunList = []flowi.RunSummary{{ID: "run1", Status: "passed", Started: time.Date(2026, 1, 2, 14, 3, 0, 0, time.UTC)}}
	b.RunDetails = map[string]flowi.RunDetail{"run1": {ID: "run1", Outputs: map[string]map[string]any{"a": {"status": "ok"}}}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().Select(v.Node, "b")

	// Act
	note, noteErr := app.Flows().PartSeedNote(v.Node, "only")
	_, badErr := app.Flows().PartSeedNote(v.Node, "sideways")

	// Assert
	if noteErr != nil || !strings.Contains(note, "saved run at") {
		t.Errorf("note %q err %v", note, noteErr)
	}
	if badErr == nil {
		t.Error("an unknown scope gave no error")
	}
}
