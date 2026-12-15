// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/lib/diag"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: a conformance problem (FLW-CONF-00x) was one more line among the notes on a response or step.
func TestSplitConformance_Given_a_mixed_list_When_split_Then_conformance_comes_out_with_its_severity(t *testing.T) {
	warn := diag.New(diag.CodeConformStatus, diag.Location{}, map[string]string{})
	warn.Severity = diag.SeverityWarning
	fail := diag.New(diag.CodeConformBody, diag.Location{}, map[string]string{})
	fail.Severity = diag.SeverityError
	nodocs := diag.New(diag.CodeConformNoDocs, diag.Location{}, map[string]string{})
	other := diag.New(diag.CodeHTTPFailed, diag.Location{}, map[string]string{})

	rest, found := vm.SplitConformance(diag.List{warn, other, fail, nodocs})

	if len(rest) != 1 || rest[0].Code != diag.CodeHTTPFailed || len(found) != 3 {
		t.Fatalf("rest %v found %+v", rest, found)
	}
	if found[0].Severity != "warning" || found[0].Code != "FLW-CONF-001" || found[1].Severity != "failure" || found[2].Severity != "notice" {
		t.Fatalf("found %+v", found)
	}
}
