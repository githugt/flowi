// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
)

// TrendRuns is how many of the latest runs the trend looks at.
const TrendRuns = 10

// RunTrend is what the saved runs of a flow say together: how the last ones ended, whether the flow flips between
// passing and failing, how long it usually takes and whether its latest run was slower.
//
// Before: the runs were a list, and nothing added them up, so a flaky flow or one that was getting slower looked like
// any other.
type RunTrend struct {
	// Strip is one character for each of the latest runs, oldest first: "✓" passed, "✗" failed, "·" anything else.
	Strip string
	// Flips counts the changes between passing and failing in the strip.
	Flips int
	// Flaky is true when the flow has both passed and failed in these runs and flipped at least twice.
	Flaky bool
	// Median is the middle duration of the runs; zero for no runs.
	Median time.Duration
	// Slow says the latest run took at least 1.5 times the median of the runs before it, and by at least 100 ms.
	Slow bool
	// SlowStep names the step of the latest run that is furthest over its own median, and Factor says by how much.
	SlowStep   string
	SlowFactor float64
}

// RunTrendOf looks at the latest TrendRuns of runs (newest first, as RunHistory keeps them).
//
// Only runs of the flow itself count (flowi.RunSummary.Counted): a run of one step, a debug segment, a matrix cell or an
// access check says nothing about whether the flow passes, and would pull its median time down.
func RunTrendOf(runs []flowi.RunSummary) RunTrend {
	runs = slices.DeleteFunc(slices.Clone(runs), func(s flowi.RunSummary) bool { return !s.Counted() })
	if len(runs) > TrendRuns {
		runs = runs[:TrendRuns]
	}
	var t RunTrend
	if len(runs) == 0 {
		return t
	}
	var strip []rune
	var passed, failed bool
	last := ""
	for i := len(runs) - 1; i >= 0; i-- { // oldest first
		mark, kind := '·', ""
		switch runs[i].Status {
		case "passed":
			mark, kind, passed = '✓', "pass", true
		case "failed":
			mark, kind, failed = '✗', "fail", true
		}
		strip = append(strip, mark)
		if kind != "" {
			if last != "" && kind != last {
				t.Flips++
			}
			last = kind
		}
	}
	t.Strip = string(strip)
	t.Flaky = passed && failed && t.Flips >= 2
	t.Median = medianDuration(runs)
	if len(runs) >= 3 {
		before := medianDuration(runs[1:])
		d := runs[0].Duration
		t.Slow = before > 0 && d >= before*3/2 && d-before >= 100*time.Millisecond
	}
	t.SlowStep, t.SlowFactor = slowestStep(runs)
	return t
}

func medianDuration(runs []flowi.RunSummary) time.Duration {
	if len(runs) == 0 {
		return 0
	}
	ds := make([]time.Duration, len(runs))
	for i, r := range runs {
		ds[i] = r.Duration
	}
	slices.Sort(ds)
	return ds[len(ds)/2]
}

// slowestStep finds the step of the latest run that is furthest over the median of the same step in the runs before
// it. Steps with fewer than two earlier measurements, or under 100 ms, are not judged.
func slowestStep(runs []flowi.RunSummary) (string, float64) {
	if len(runs) < 3 {
		return "", 0
	}
	earlier := map[string][]time.Duration{}
	for _, r := range runs[1:] {
		for _, n := range r.Nodes {
			if n.Duration > 0 {
				earlier[n.ID] = append(earlier[n.ID], n.Duration)
			}
		}
	}
	name, factor := "", 0.0
	for _, n := range runs[0].Nodes {
		ds := earlier[n.ID]
		if len(ds) < 2 || n.Duration < 100*time.Millisecond {
			continue
		}
		slices.Sort(ds)
		med := ds[len(ds)/2]
		if med <= 0 {
			continue
		}
		if f := float64(n.Duration) / float64(med); f > factor {
			name, factor = n.Name, f
			if name == "" {
				name = n.ID
			}
		}
	}
	return name, factor
}

// Text is what the trend says beside its bars in the Runs tab: "flaky · median 1.2 s · slower than usual".
// Before: it also spelled the runs out as "✓✓✗✓", which the bars now show with how long each took.
func (t RunTrend) Text() string {
	var parts []string
	if t.Flaky {
		parts = append(parts, "flaky")
	}
	if t.Median > 0 {
		parts = append(parts, "median "+TookText(t.Median))
	}
	if t.Slow {
		parts = append(parts, "slower than usual")
	}
	return strings.Join(parts, " · ")
}

// SlowNote names the step that is furthest over its median, or "" when none stands out (under 1.5 times).
func (t RunTrend) SlowNote() string {
	if t.SlowStep == "" || t.SlowFactor < 1.5 {
		return ""
	}
	return fmt.Sprintf("%s took %.1f times its usual time in the latest run.", t.SlowStep, t.SlowFactor)
}

// StepBarRuns is how many of the latest runs a step's card shows.
const StepBarRuns = 8

// RunBar is one run, of a flow or of one of its steps, as a bar: how it ended and how long it took.
type RunBar struct {
	Status string
	Took   time.Duration
}

// countedRuns are the latest limit runs of the flow itself, oldest first.
func countedRuns(runs []flowi.RunSummary, limit int) []flowi.RunSummary {
	out := slices.DeleteFunc(slices.Clone(runs), func(s flowi.RunSummary) bool { return !s.Counted() })
	if len(out) > limit {
		out = out[:limit]
	}
	slices.Reverse(out)
	return out
}

// RunBarsOf are the latest TrendRuns runs of the flow, oldest first, from runs listed newest first.
func RunBarsOf(runs []flowi.RunSummary) []RunBar {
	out := []RunBar{}
	for _, r := range countedRuns(runs, TrendRuns) {
		out = append(out, RunBar{Status: r.Status, Took: r.Duration})
	}
	return out
}

// StepBarsOf are what each step did in the latest StepBarRuns runs of the flow, oldest first, by step id. A run that
// skipped a step adds nothing for it.
func StepBarsOf(runs []flowi.RunSummary) map[string][]RunBar {
	out := map[string][]RunBar{}
	for _, r := range countedRuns(runs, StepBarRuns) {
		for _, n := range r.Nodes {
			if n.Status != "skipped" {
				out[n.ID] = append(out[n.ID], RunBar{Status: n.Status, Took: n.Duration})
			}
		}
	}
	return out
}

// NewestCounted is when the newest run that counts for the flow began, zero when none does. Runs are listed newest first.
func NewestCounted(runs []flowi.RunSummary) time.Time {
	for _, r := range runs {
		if r.Counted() {
			return r.Started
		}
	}
	return time.Time{}
}

// BackToGreen says that the newest run of the flow passed after one or more failed ones, or "" when it did not.
func BackToGreen(runs []flowi.RunSummary) string {
	latest := countedRuns(runs, len(runs))
	if len(latest) < 2 || latest[len(latest)-1].Status != "passed" {
		return ""
	}
	failed := 0
	for i := len(latest) - 2; i >= 0 && IsFailedStatus(latest[i].Status); i-- {
		failed++
	}
	switch failed {
	case 0:
		return ""
	case 1:
		return "Back to green: the flow passes again after a failed run."
	}
	return fmt.Sprintf("Back to green: the flow passes again after %d failed runs.", failed)
}
