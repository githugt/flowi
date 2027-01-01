// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "fmt"

// RunVerdict is how a run ended, in the words the flow's header says: "Failed at pay" and "3 passed, 1 failed, 1 not run".
type RunVerdict struct {
	// Headline is "Failed at pay" (and "and 2 more" with several), or "Passed" or what the run's status was.
	Headline string
	// Tally counts the steps by how they ended; "" for a run with no steps.
	Tally string
	// Passed, Failed and NotRun count the steps; a skipped or never-reached step is not run.
	Passed, Failed, NotRun int
	// FailedSteps are the steps that did not finish well, in the order the run took them.
	FailedSteps []string
}

// RunVerdictOf reads the verdict from the steps of an inspection. status is the run's own status ("passed", "failed",
// "cancelled"…), used when no step failed but the run did not pass either.
func RunVerdictOf(steps []InspectedStep, status string) RunVerdict {
	v := RunVerdict{FailedSteps: []string{}}
	for _, s := range steps {
		switch {
		case IsFailedStatus(s.Status):
			v.Failed++
			v.FailedSteps = append(v.FailedSteps, s.ID)
		case s.Status == "passed":
			v.Passed++
		default:
			v.NotRun++
		}
	}
	v.Headline = headlineOf(v, status)
	if len(steps) > 0 {
		v.Tally = tallyOf(v)
	}
	return v
}

func headlineOf(v RunVerdict, status string) string {
	switch {
	case len(v.FailedSteps) == 1:
		return "Failed at " + v.FailedSteps[0]
	case len(v.FailedSteps) > 1:
		return fmt.Sprintf("Failed at %s and %d more", v.FailedSteps[0], len(v.FailedSteps)-1)
	case status == "" || status == "passed":
		return "Passed"
	}
	return "Ended: " + status
}

// tallyOf leaves out a count of nothing: "3 passed, 1 failed, 1 not run", "5 passed".
func tallyOf(v RunVerdict) string {
	text := ""
	add := func(n int, word string) {
		if n == 0 {
			return
		}
		if text != "" {
			text += ", "
		}
		text += fmt.Sprintf("%d %s", n, word)
	}
	add(v.Passed, "passed")
	add(v.Failed, "failed")
	add(v.NotRun, "not run")
	return text
}
