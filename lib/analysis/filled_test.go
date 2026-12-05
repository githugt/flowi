// SPDX-License-Identifier: Apache-2.0

package analysis

import "testing"

// Before: a declared default did not count as filling a read, so {{page}} was reported as "nothing here fills it"
// although the engine resolves it, and vars.<name> looked only at variables pre-hooks write.
func TestFilled_has_Given_a_declared_default_Then_bare_and_vars_reads_are_filled_but_with_reads_are_not(t *testing.T) {
	f := filled{with: map[string]bool{}, vars: map[string]bool{}, env: map[string]bool{}, defaults: map[string]bool{"page": true}}

	bare := f.has(need{name: "page", expr: "page"})
	viaVars := f.has(need{name: "page", expr: "vars.page", root: "vars"})
	viaWith := f.has(need{name: "page", expr: "with.page", root: "with"})

	if !bare || !viaVars || viaWith {
		t.Fatalf("bare %v, vars. %v, with. %v", bare, viaVars, viaWith)
	}
}

func TestFilled_has_Given_an_env_key_Then_only_a_bare_read_is_filled(t *testing.T) {
	// env keeps its own namespace: the catch-all behind vars.<name> does not include it.
	f := filled{with: map[string]bool{}, vars: map[string]bool{}, env: map[string]bool{"region": true}, defaults: map[string]bool{}}

	bare := f.has(need{name: "region", expr: "region"})
	viaVars := f.has(need{name: "region", expr: "vars.region", root: "vars"})

	if !bare || viaVars {
		t.Fatalf("bare %v, vars. %v", bare, viaVars)
	}
}

func TestFilled_has_Given_a_with_value_Then_vars_reads_are_filled_too(t *testing.T) {
	f := filled{with: map[string]bool{"tenant": true}, vars: map[string]bool{}, env: map[string]bool{}, defaults: map[string]bool{}}

	if !f.has(need{name: "tenant", expr: "vars.tenant", root: "vars"}) {
		t.Fatal("vars.tenant is a with: value, which the catch-all includes")
	}
}
