// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"testing"
)

func steps(pairs ...string) []InspectedStep {
	out := []InspectedStep{}
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, InspectedStep{ID: pairs[i], Status: pairs[i+1]})
	}
	return out
}

func TestRunVerdictOf(t *testing.T) {
	cases := []struct {
		name     string
		steps    []InspectedStep
		status   string
		headline string
		tally    string
		failed   []string
	}{
		// Before: the header said "Failed: pay" and the counts were only in the footer panel.
		{"one failed step", steps("login", "passed", "create", "passed", "pay", "failed", "ship", "skipped"), "failed", "Failed at pay", "2 passed, 1 failed, 1 not run", []string{"pay"}},
		{"several failed steps", steps("a", "failed", "b", "passed", "c", "error"), "failed", "Failed at a and 1 more", "1 passed, 2 failed", []string{"a", "c"}},
		{"an aborted step counts as failed", steps("a", "passed", "b", "aborted"), "cancelled", "Failed at b", "1 passed, 1 failed", []string{"b"}},
		{"all passed", steps("a", "passed", "b", "passed"), "passed", "Passed", "2 passed", []string{}},
		{"stopped by the person with no failed step", steps("a", "passed", "b", ""), "cancelled", "Ended: cancelled", "1 passed, 1 not run", []string{}},
		{"no steps", nil, "", "Passed", "", []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RunVerdictOf(tc.steps, tc.status)

			if got.Headline != tc.headline || got.Tally != tc.tally || !slices.Equal(got.FailedSteps, tc.failed) {
				t.Errorf("got %+v, want %q / %q / %v", got, tc.headline, tc.tally, tc.failed)
			}
		})
	}
}
