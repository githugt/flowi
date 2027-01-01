// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

var updateFixtures = flag.Bool("update", false, "rewrite the view fixtures the front-end tests render") //nolint:gochecknoglobals // the standard golden-file flag

// The flow the front-end renders in its tests: every kind of card the canvas draws, inputs and outputs, a group, a
// note, a colour and the results of a run with one failed step.
func fixtureFlow() model.Flow {
	set := func(id string) model.Node {
		return model.Node{ID: id, Type: "set", Params: []model.Field{{Key: "target", Value: "vars." + id}, {Key: "value", Value: "1"}}}
	}
	return model.Flow{
		Meta: model.Meta{ID: "F1", Name: "Checkout"}, Path: "checkout", File: "/c/flows/checkout.arazzo.yaml",
		Inputs:  []model.Input{{Name: "user", Type: "string", Default: "ann"}},
		Outputs: []model.Output{{Name: "order", Value: "{{vars.prepare}}"}},
		Nodes: []model.Node{
			{ID: "prepare", Type: "set", Note: "Starts the basket", Color: "teal", Group: "Setup", Params: set("prepare").Params},
			{ID: "login", Type: "request", Group: "Setup", Retries: 2, RetryWait: time.Second, Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}}},
			{ID: "paid", Type: "condition", Params: []model.Field{{Key: "if", Value: "vars.prepare == 1"}}, Then: []model.Node{set("yes")}, Else: []model.Node{set("no")}},
			{ID: "both", Type: "parallel", Branches: []model.Branch{{ID: "left", Nodes: []model.Node{set("l")}}, {ID: "right", Nodes: []model.Node{set("r")}}}},
			{ID: "each", Type: "batch", Params: []model.Field{{Key: "items", Value: "[1,2]"}}, Body: []model.Node{set("item")}},
			{ID: "check", Type: "assert", Params: []model.Field{{Key: "that", Value: "vars.prepare == 1"}}},
			{ID: "pause", Type: "delay", Skipped: true, Params: []model.Field{{Key: "duration", Value: "1s"}}},
			{ID: "say", Type: "log", Params: []model.Field{{Key: "value", Value: "done"}}},
		},
	}
}

// Before: the canvas, the step panel and the run panels were tested by reading their source, so a screen that threw
// while drawing a real view passed. The front-end now renders this view; a change in its shape in Go fails here
// until the fixture is rewritten with -update, and the front-end tests then run against the new shape.
func TestFlowView_Given_the_fixture_flow_after_a_run_Then_it_matches_what_the_front_end_tests_render(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{fixtureFlow()}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	events := []engine.Event{
		engine.NodeStarted{Path: "prepare", Node: "prepare", Type: "set", At: at},
		engine.NodeFinished{Path: "prepare", Node: "prepare", Type: "set", Status: engine.StatusPassed, Duration: 4 * time.Millisecond, Outputs: map[string]any{"value": "1"}},
		engine.NodeStarted{Path: "login", Node: "login", Type: "request", At: at.Add(5 * time.Millisecond)},
		engine.NodeFinished{Path: "login", Node: "login", Type: "request", Status: engine.StatusFailed, Duration: 30 * time.Millisecond},
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}, NextRun: &vmtest.Running{EventList: events, Result: engine.RunResult{Status: engine.StatusFailed, RunID: "r1", Seed: 7}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	if _, err := app.Flows().Open(flow.ID); err != nil {
		t.Fatal(err)
	}

	// Act
	app.Flows().Select(flow.ID, "login")
	app.Flows().Run(flow.ID, map[string]string{"user": "ann"})
	got, err := json.MarshalIndent(lastView(pub), "", " ")
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	dir := filepath.Join("..", "..", "frontend", "src", "components", "flow", "testdata")
	checkFixture(t, filepath.Join(dir, "flowview.json"), append(got, '\n'))
	catalogs, err := json.MarshalIndent(app.Flows().Catalogs(), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	checkFixture(t, filepath.Join(dir, "catalogs.json"), append(catalogs, '\n'))
}

// Before: the step panel's fields per step type were only checked in Go, and the panel that draws them by reading its
// source.
func TestFlowView_Given_each_step_selected_Then_its_form_matches_what_the_front_end_tests_render(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{fixtureFlow()}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	if _, err := app.Flows().Open(flow.ID); err != nil {
		t.Fatal(err)
	}

	// Act
	forms := map[string]bridge.Form{}
	for _, step := range []string{"prepare", "login", "paid", "both", "each", "check", "pause", "say"} {
		app.Flows().Select(flow.ID, step)
		forms[step] = lastView(pub).Form
	}
	got, err := json.MarshalIndent(forms, "", " ")
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	checkFixture(t, filepath.Join("..", "..", "frontend", "src", "components", "flow", "testdata", "forms.json"), append(got, '\n'))
}

// checkFixture compares got with the fixture at path, or writes it with -update.
func checkFixture(t *testing.T, path string, got []byte) {
	t.Helper()
	if *updateFixtures {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: run go test ./internal/bridge -run %s -update", err, t.Name())
	}
	if string(want) != string(got) {
		t.Fatalf("%s is out of date: run go test ./internal/bridge -run %s -update", path, t.Name())
	}
}
