// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
)

// Before: the saved run view carried only status words and the front end decided which ones were failures.
func TestSavedRunViewOf_Given_an_aborted_and_a_passed_step_When_laid_out_Then_the_view_says_which_failed(t *testing.T) {
	steps := flowi.RunSteps{Steps: []flowi.RunStep{{ID: "a", Status: "passed"}, {ID: "b", Status: "aborted"}}}

	v := savedRunViewOf(steps)

	if !v.Failed || !slices.Equal(v.FailedSteps, []string{"b"}) {
		t.Fatalf("Failed=%v FailedSteps=%v", v.Failed, v.FailedSteps)
	}
}
