// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: the CLI command for a run was one "Copy as flowi command" item in the Run menu; nothing showed the JUnit report,
// a CI job or the secrets the job has to be given.
func TestPlanCI_Given_one_flow_When_planned_Then_the_command_and_the_junit_line_use_only_real_flags(t *testing.T) {
	in := vm.CIInput{Flows: []vm.CIFlow{{Collection: "Petstore", Path: "user creation"}}, Env: "staging"}

	p := vm.PlanCI(in, nil)

	if want := "flowi run 'user creation' --collection Petstore --env staging"; p.Commands[0] != want {
		t.Fatalf("command = %q, want %q", p.Commands[0], want)
	}
	if want := "flowi run 'user creation' --collection Petstore --env staging --report junit=flowi-report.xml"; p.JUnit[0] != want {
		t.Fatalf("junit = %q, want %q", p.JUnit[0], want)
	}
	if p.Scope != "the flow user creation" {
		t.Fatalf("scope = %q", p.Scope)
	}
}

func TestPlanCI_Given_a_collection_When_planned_Then_it_runs_every_flow_of_it(t *testing.T) {
	p := vm.PlanCI(vm.CIInput{Collection: "Petstore"}, nil)

	if want := "flowi run --all --collection Petstore"; p.Commands[0] != want {
		t.Fatalf("command = %q, want %q", p.Commands[0], want)
	}
	if !strings.Contains(p.JUnit[0], "--report junit=flowi-report.xml") {
		t.Fatalf("junit = %q", p.JUnit[0])
	}
}

func TestPlanCI_Given_nothing_chosen_When_planned_Then_it_runs_every_flow_of_the_workspace(t *testing.T) {
	p := vm.PlanCI(vm.CIInput{}, nil)

	if p.Commands[0] != "flowi run --all" || p.Scope != "every flow in the workspace" {
		t.Fatalf("plan = %+v", p)
	}
}

func TestPlanCI_Given_several_flows_When_planned_Then_each_has_its_own_command_and_report_file(t *testing.T) {
	in := vm.CIInput{Flows: []vm.CIFlow{{Collection: "A", Path: "one"}, {Collection: "A", Path: "team/two"}}}

	p := vm.PlanCI(in, nil)

	if len(p.Commands) != 2 || p.ReportFiles[0] != "flowi-report-one.xml" || p.ReportFiles[1] != "flowi-report-team-two.xml" {
		t.Fatalf("plan = %+v", p)
	}
	if !strings.HasSuffix(p.JUnit[1], "--report junit=flowi-report-team-two.xml") {
		t.Fatalf("junit = %q", p.JUnit[1])
	}
}

func TestCISecrets_Given_an_environment_When_listed_Then_only_variable_names_come_back(t *testing.T) {
	infos := []flowi.SecretInfo{
		{Environment: "staging", Name: "api key", Set: true},
		{Environment: "staging", Name: "db_password"},
		{Environment: "prod", Name: "token"},
	}

	got := vm.CISecrets(infos, "staging")

	want := []string{"FLOWI_SECRET_STAGING_API_KEY", "FLOWI_SECRET_STAGING_DB_PASSWORD"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("secrets = %v, want %v", got, want)
	}
	if vm.CISecrets(infos, "") != nil {
		t.Fatal("no environment, no secrets")
	}
}

func TestPlanCI_Given_secrets_When_planned_Then_both_job_files_name_them_and_hold_no_value(t *testing.T) {
	p := vm.PlanCI(vm.CIInput{Collection: "A", Env: "staging"}, []string{"FLOWI_SECRET_STAGING_TOKEN"})

	if !strings.Contains(p.GitHub, "FLOWI_SECRET_STAGING_TOKEN: ${{ secrets.FLOWI_SECRET_STAGING_TOKEN }}") {
		t.Fatalf("github job lacks the secret:\n%s", p.GitHub)
	}
	if !strings.Contains(p.GitLab, "FLOWI_SECRET_STAGING_TOKEN") || !strings.Contains(p.GitLab, "junit: flowi-report*.xml") {
		t.Fatalf("gitlab job:\n%s", p.GitLab)
	}
	if !strings.Contains(p.GitHub, "flowi run --all --collection A --env staging --report junit=flowi-report.xml") {
		t.Fatalf("github job lacks the command:\n%s", p.GitHub)
	}
}
