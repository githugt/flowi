// SPDX-License-Identifier: Apache-2.0

package nodes

import "testing"

func TestLookup_should_find_a_runner_for_every_registered_type_and_none_for_others(t *testing.T) {
	for _, s := range Specs() {
		run, ok := Lookup(s.Type)
		if !ok || run == nil {
			t.Errorf("no runner for %s", s.Type)
		}
	}

	if _, ok := Lookup("no-such-node"); ok {
		t.Error("an unknown type must not have a runner")
	}
}

func TestLookup_should_not_build_the_specs_again_for_each_call(t *testing.T) {
	// Before: Lookup built every node spec, with their parameter lists, to return one runner, for every node run.
	Lookup("request") // the first call builds the index

	allocs := testing.AllocsPerRun(100, func() { Lookup("request") })

	if allocs > 0 {
		t.Fatalf("Lookup allocates %.0f times per call", allocs)
	}
}
