// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "slices"

// BadStatuses are the statuses of a step or a run that went wrong.
func BadStatuses() []string { return []string{"failed", "error", "aborted"} }

// IsFailedStatus is the one rule for "this step did not finish well": it failed, hit an error, or was aborted. Every view
// that carries a step's or run's status carries this answer as `failed`; the front end does not compare the words.
func IsFailedStatus(status string) bool { return slices.Contains(BadStatuses(), status) }

// IsUnsettledStatus says a run ended with neither a pass nor a failure: it was cancelled or skipped, its report records
// no ending ("" or "unfinished"), or it is still going. A view must not draw it as a pass.
func IsUnsettledStatus(status string) bool { return status != "passed" && !IsFailedStatus(status) }

// IsRetryableStatus says a step is worth running again from here. "aborted" is left out on purpose: a step is aborted
// because something before it stopped the run (or the person stopped it), so the cause is the earlier failed step.
func IsRetryableStatus(status string) bool { return status == "failed" || status == "error" }

// FailedSteps lists, in sorted order, the ids of the steps whose status failed.
func FailedSteps(statuses map[string]string) []string {
	out := []string{}
	for id, s := range statuses {
		if IsFailedStatus(s) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}
