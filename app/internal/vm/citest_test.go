// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: the dialog offered only `flowi run`; nothing showed `flowi test`, its gates, merged reports or exit codes.
func TestPlanCITest_Given_every_option_When_planned_Then_the_command_uses_the_real_flags(t *testing.T) {
	o := vm.CITestOptions{Jobs: 4, SkipTags: []string{"slow"}, Tags: []string{"smoke"}, ValidateResponse: "error", FailUnder: 80, FailUndocumented: true, Drift: true, FailFast: true}

	p := vm.PlanCITest("ci", o, nil)

	want := "flowi test --env ci --jobs 4 --tag smoke --skip-tag slow --fail-fast --validate-responses error --fail-under 80 --fail-undocumented --drift"
	if p.Command != want {
		t.Fatalf("command = %q, want %q", p.Command, want)
	}
	if !strings.HasSuffix(p.Reports, "--report junit=flowi.xml --report html=flowi.html") {
		t.Fatalf("reports = %q", p.Reports)
	}
}

func TestPlanCITest_Given_no_options_When_planned_Then_it_is_plain_flowi_test(t *testing.T) {
	p := vm.PlanCITest("", vm.CITestOptions{Jobs: 1, ValidateResponse: "off"}, nil)

	if p.Command != "flowi test" {
		t.Fatalf("command = %q", p.Command)
	}
}

func TestPlanCITest_Given_secrets_When_planned_Then_github_uses_the_setup_action_and_passes_them(t *testing.T) {
	p := vm.PlanCITest("ci", vm.CITestOptions{}, []string{"FLOWI_SECRET_CI_KEY"})

	for _, w := range []string{"uses: githugt/flowi/.github/actions/setup-flowi@master", "FLOWI_SECRET_CI_KEY: ${{ secrets.FLOWI_SECRET_CI_KEY }}", "flowi test --env ci --report junit=flowi.xml"} {
		if !strings.Contains(p.GitHub, w) {
			t.Fatalf("github job lacks %q:\n%s", w, p.GitHub)
		}
	}
	if len(p.Exits) != 8 || p.Exits[6].Code != 6 {
		t.Fatalf("exits = %+v", p.Exits)
	}
}
