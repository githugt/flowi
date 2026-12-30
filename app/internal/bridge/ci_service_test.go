// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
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

func TestCIService_Plan_Given_an_environment_with_secrets_Then_the_job_names_the_variables_and_never_a_value(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, SecretList: []flowi.SecretInfo{
		{Environment: "staging", Name: "api_key", Set: true},
		{Environment: "prod", Name: "other", Set: true},
	}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	// Act
	plan, err := app.CI().Plan([]string{"screen:home"}, "staging")
	other, _ := app.CI().Plan([]string{"screen:home"}, "")

	// Assert
	if err != nil || len(plan.Secrets) != 1 || plan.Secrets[0] != "FLOWI_SECRET_STAGING_API_KEY" {
		t.Fatalf("secrets %v (%v)", plan.Secrets, err)
	}
	if !strings.Contains(plan.GitHub, "FLOWI_SECRET_STAGING_API_KEY") || strings.Contains(plan.GitHub, "FLOWI_SECRET_PROD_OTHER") {
		t.Errorf("job:\n%s", plan.GitHub)
	}
	if len(other.Secrets) != 0 {
		t.Errorf("no environment, yet secrets %v", other.Secrets)
	}
}

func TestCIService_PlanTest_Given_options_Then_the_flowi_test_command_carries_them_and_the_exit_codes_are_listed(t *testing.T) {
	// Arrange
	app, _ := fixture(t)
	app.Start(t.Context())

	// Act
	plan, err := app.CI().PlanTest("staging", vm.CITestOptions{Jobs: 4, Tags: []string{"smoke"}, SkipTags: []string{"slow"}, FailUnder: 80, Drift: true, FailFast: true})
	plain, plainErr := app.CI().PlanTest("", vm.CITestOptions{})

	// Assert
	if err != nil || !strings.HasPrefix(plan.Command, "flowi test") {
		t.Fatalf("command %q (%v)", plan.Command, err)
	}
	for _, want := range []string{"--env staging", "--jobs 4", "--tag smoke", "--skip-tag slow", "--fail-under 80", "--fail-fast"} {
		if !strings.Contains(plan.Command, want) {
			t.Errorf("%q is missing from %q", want, plan.Command)
		}
	}
	if len(plan.Exits) < 7 || plan.GitHub == "" || plan.GitLab == "" || plan.Reports == "" {
		t.Errorf("plan %+v", plan)
	}
	if plainErr != nil || strings.Contains(plain.Command, "--jobs") || strings.Contains(plain.Command, "--fail-under") {
		t.Errorf("a plan with no options: %q (%v)", plain.Command, plainErr)
	}
}
