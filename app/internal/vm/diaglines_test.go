// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/diag"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: any 404 read "assertion failed" to a person who had written no assertion.
func TestDiagLines_Given_the_seeded_status_check_Then_it_says_where_that_check_is(t *testing.T) {
	failed := func(node, check string) diag.Diagnostic {
		return diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"node": node, "check": check, "message": ""})
	}

	got := vm.DiagLines(diag.List{failed("is-success", blueprint.StatusCheck), failed("mine", "response.status == 201")})

	if !strings.Contains(got[0], "default status check, under Hooks") || strings.Contains(got[1], "under Hooks") {
		t.Errorf("lines %q", got)
	}
}

// Before: the values a 404 lacked were listed above the status check that failed.
func TestDiagLines_Given_a_missing_value_and_a_failed_check_Then_the_check_comes_first(t *testing.T) {
	got := vm.DiagLines(diag.List{
		diag.New(diag.CodeRunExtractEmpty, diag.Location{}, map[string]string{"name": "token", "detail": "no match"}),
		diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"node": "assert", "check": "response.status == 200", "saw": "404"}),
	})

	if len(got) != 2 || !strings.HasPrefix(got[0], string(diag.CodeRunAssertFailed)) {
		t.Fatalf("%q", got)
	}
}
