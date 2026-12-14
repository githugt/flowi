// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
)

// Before: nothing in the window built the CI command, the report option or the job files for what was open.
func TestCIService_Plan_Given_a_flow_row_When_planned_Then_the_command_runs_that_flow(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")

	plan, err := app.CI().Plan([]string{flow.ID}, "")

	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Commands) != 1 || !strings.HasPrefix(plan.Commands[0], "flowi run signup --collection ") {
		t.Fatalf("commands = %v", plan.Commands)
	}
	if !strings.Contains(plan.JUnit[0], "--report junit=flowi-report.xml") {
		t.Fatalf("junit = %v", plan.JUnit)
	}
}

func TestCIService_Plan_Given_a_request_row_When_planned_Then_it_runs_every_flow_of_its_collection(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	plan, err := app.CI().Plan([]string{req.ID}, "")

	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Commands) != 1 || !strings.HasPrefix(plan.Commands[0], "flowi run --all --collection ") {
		t.Fatalf("commands = %v", plan.Commands)
	}
}

func TestCIService_Plan_Given_a_screen_node_When_planned_Then_it_runs_every_flow_of_the_workspace(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())

	plan, err := app.CI().Plan([]string{"screen:home"}, "")

	if err != nil {
		t.Fatal(err)
	}
	if plan.Commands[0] != "flowi run --all" {
		t.Fatalf("commands = %v", plan.Commands)
	}
}
