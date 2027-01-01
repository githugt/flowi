// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidate_Given_a_kept_description_with_weak_spots_Then_each_is_a_warning_on_its_line_and_the_exit_is_0(t *testing.T) {
	e := mockEnv(t)

	code, out, errOut := e.run(context.Background(), "validate")

	for _, want := range []string{"pets.openapi.yaml:2:7: warning FLW-SPEC-001", "warning FLW-SPEC-002", "warning FLW-SPEC-005"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if code != 0 || !strings.Contains(errOut, "0 errors, 3 warnings") {
		t.Errorf("exit %d\nstderr: %s", code, errOut)
	}
}

func TestValidate_Given_a_lint_file_that_raises_one_rule_to_an_error_and_switches_another_off_Then_the_exit_and_the_findings_follow(t *testing.T) {
	e := mockEnv(t)
	writeFile(t, filepath.Join(e.dir, "tools", "descriptions", "lint.yaml"), "rules:\n  operation-security: error\n  info-description: off\n")

	code, out, errOut := e.run(context.Background(), "validate")

	if code == 0 || !strings.Contains(out, "error FLW-SPEC-005") {
		t.Errorf("a rule chosen as an error must fail validation: exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if strings.Contains(out, "FLW-SPEC-001") {
		t.Errorf("a rule that is off must say nothing:\n%s", out)
	}
}

func TestValidate_Given_a_lint_file_with_a_rule_that_does_not_exist_Then_the_typo_is_reported(t *testing.T) {
	e := mockEnv(t)
	writeFile(t, filepath.Join(e.dir, "tools", "descriptions", "lint.yaml"), "rules:\n  operation-securty: error\n")

	_, out, errOut := e.run(context.Background(), "validate")

	if !strings.Contains(out, "FLW-SPEC-010") || !strings.Contains(out, "operation-securty") {
		t.Errorf("a misspelt rule must be named, or it silently does nothing:\nstdout: %s\nstderr: %s", out, errOut)
	}
}
