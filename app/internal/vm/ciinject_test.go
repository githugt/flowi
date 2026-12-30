// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"
	"testing"
)

// Before: a name with a line break ended the command block of the job file, so what followed was read as more of the
// job; and GitHub fills in ${{ … }} even inside quotes.
func TestPlanCITest_Given_names_that_could_change_the_job_Then_they_stay_one_quoted_word(t *testing.T) {
	plan := PlanCITest("a\n      - run: INJECTED", CITestOptions{Tags: []string{"${{ secrets.TOKEN }}"}}, nil)

	for _, file := range []string{plan.GitHub, plan.GitLab, plan.Command} {
		if strings.Contains(file, "\n      - run: INJECTED") || strings.Contains(file, "${{ secrets.TOKEN") {
			t.Fatalf("a name changed the job:\n%s", file)
		}
	}
}
