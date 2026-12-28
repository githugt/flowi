// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
)

// What the Runs tab of the flow editor shows: a row for each saved run, what the runs add up to, why the latest one
// failed and a run's steps on its clock.
//
// Before: a saved run was one long line of text, so which step it failed at and why could only be found by opening it.

// Where a run came from, for the tab's filters.
const (
	SourceYou      = "you"
	SourceSchedule = "schedule"
	SourceOther    = "other"
)

// reasonWidth bounds the reason shown beside a run.
const reasonWidth = 100

// RunReason is what a saved run recorded at one step: the HTTP code and the first problem it raised.
type RunReason struct {
	Code int
	Text string
}

// String is the reason in one line: "402 · status is 402, want 201".
func (r RunReason) String() string {
	var parts []string
	if r.Code > 0 {
		parts = append(parts, fmt.Sprint(r.Code))
	}
	if r.Text != "" {
		parts = append(parts, oneLine(r.Text, reasonWidth))
	}
	return strings.Join(parts, " · ")
}

// RunRow is one saved run as the tab lists it.
type RunRow struct {
	Day, Clock, Took string
	Ms               int64
	Source, Who      string
	// FailedStep is the first top-level step that went wrong, "" for none; At is its place among the Of steps, from 1.
	FailedStep string
	At, Of     int
	// Note is the line beside the time: the failed step and why, else how the run ended.
	Note string
	// Short is the time to the minute, with the day when it is not today: "15:30", "Yesterday 15:30".
	Short string
	// Title says the run in a line: "15:30: passed in 1.9 s, started by you".
	Title string
}

// RunRowOf describes the run s; reason is what it recorded at its failed step, and now decides "Today".
func RunRowOf(s flowi.RunSummary, reason RunReason, now time.Time) RunRow {
	r := RunRow{Took: TookText(s.Duration), Ms: s.Duration.Milliseconds(), Of: len(s.Nodes), Source: runSource(s.Trigger), Who: whoOf(s.Trigger)}
	if !s.Started.IsZero() {
		r.Day, r.Clock = dayText(s.Started.Local(), now.Local()), s.Started.Local().Format("15:04:05")
	}
	if i := firstFailedNode(s.Nodes); i >= 0 {
		r.FailedStep, r.At = runStepTitle(s.Nodes[i]), i+1
	}
	r.Note = runNote(s, r.FailedStep, reason)
	r.Short = shortTime(r)
	r.Title = runTitle(r, s.Status)
	return r
}

// shortTime is a run's start to the minute, with the day when it is not today.
func shortTime(r RunRow) string {
	clock := r.Clock
	if len(clock) >= 5 {
		clock = clock[:5]
	}
	if clock == "" || r.Day == "" || r.Day == "Today" {
		return clock
	}
	return r.Day + " " + clock
}

// runTitle is "15:30: passed in 1.9 s, started by you": the run as a bar of the strip names itself.
func runTitle(r RunRow, status string) string {
	how := status
	if how == "" {
		how = "did not finish"
	}
	text := how
	if r.Took != "" {
		text += " in " + r.Took
	}
	if r.Who != "" {
		text += ", started by " + r.Who
	}
	if r.Short == "" {
		return text
	}
	return r.Short + ": " + text
}

func runNote(s flowi.RunSummary, failed string, reason RunReason) string {
	note := s.Status
	if note == "" {
		note = "did not finish"
	}
	if failed != "" {
		note = failed
		if why := reason.String(); why != "" {
			note += " · " + why
		} else {
			note += " failed"
		}
	}
	// A run that is not a run of the flow itself says so: it is kept out of the chart and the counts.
	if w := purposeWords(s); w != "" {
		note += " · " + w
	}
	return note
}

func firstFailedNode(nodes []flowi.RunNodeSummary) int {
	return slices.IndexFunc(nodes, func(n flowi.RunNodeSummary) bool { return IsFailedStatus(n.Status) })
}

func runStepTitle(n flowi.RunNodeSummary) string { return valueOr(n.Name, n.ID) }

func runSource(trigger string) string {
	switch {
	case trigger == "" || trigger == "app" || trigger == "cli":
		return SourceYou
	case strings.HasPrefix(trigger, "schedule:"):
		return SourceSchedule
	}
	return SourceOther
}

func whoOf(trigger string) string {
	switch trigger {
	case "", "app":
		return "you"
	case "cli":
		return "you, on the command line"
	}
	return triggerWords(trigger)
}

func dayText(at, now time.Time) string {
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch day(at) {
	case day(now):
		return "Today"
	case day(now.AddDate(0, 0, -1)):
		return "Yesterday"
	}
	if at.Year() != now.Year() {
		return at.Format("2 Jan 2006")
	}
	return at.Format("2 Jan")
}

// RunOverview is what the runs of the flow itself add up to, over the latest TrendRuns of them.
type RunOverview struct {
	Passed, Total int
	Median        string
	MedianMs      int64
	Flaky         bool
}

// RunOverviewOf adds up runs, newest first.
func RunOverviewOf(runs []flowi.RunSummary) RunOverview {
	latest := countedRuns(runs, TrendRuns)
	trend := RunTrendOf(runs)
	o := RunOverview{Total: len(latest), MedianMs: trend.Median.Milliseconds(), Flaky: trend.Flaky}
	if trend.Median > 0 {
		o.Median = TookText(trend.Median)
	}
	for _, r := range latest {
		if r.Status == "passed" {
			o.Passed++
		}
	}
	return o
}

// RunFailing says why the newest run of the flow failed.
type RunFailing struct {
	RunID      string
	Step, Name string // the failed step's id and title
	At, Of     int
	Reason     string
	// Change is what differs since the last run that passed.
	Change string
	// Latest and LastPassed index the runs given; LastPassed is -1 when no earlier run passed.
	Latest, LastPassed int
}

// FailingOf describes the newest run of the flow itself in runs (newest first), or nil when it did not fail. reasons
// holds what runs recorded at their failed step, and passed what the last passing run recorded at that same step.
func FailingOf(runs []flowi.RunSummary, reasons map[string]RunReason, passed RunReason) *RunFailing {
	latest, green := latestAndGreen(runs)
	if latest < 0 {
		return nil
	}
	s := runs[latest]
	i := firstFailedNode(s.Nodes)
	if !IsFailedStatus(s.Status) || i < 0 {
		return nil
	}
	reason := reasons[s.ID]
	f := &RunFailing{RunID: s.ID, Step: s.Nodes[i].ID, Name: runStepTitle(s.Nodes[i]), At: i + 1, Of: len(s.Nodes), Reason: reason.String(), Latest: latest, LastPassed: green}
	f.Change = changeSince(runs, f, reason.Code, passed.Code)
	return f
}

// latestAndGreen are the newest run of the flow itself and the newest passed one before it; -1 where there is none.
func latestAndGreen(runs []flowi.RunSummary) (latest, green int) {
	latest = slices.IndexFunc(runs, flowi.RunSummary.Counted)
	if latest < 0 {
		return -1, -1
	}
	for i := latest + 1; i < len(runs); i++ {
		if runs[i].Counted() && runs[i].Status == "passed" {
			return latest, i
		}
	}
	return latest, -1
}

func changeSince(runs []flowi.RunSummary, f *RunFailing, code, passedCode int) string {
	if f.LastPassed < 0 {
		return "No saved run has passed yet."
	}
	text := "It passed before. "
	if at := runs[f.LastPassed].Started; !at.IsZero() {
		text = fmt.Sprintf("Passed at %s. ", at.Local().Format("15:04"))
	}
	if code > 0 && passedCode > 0 && code != passedCode {
		text += fmt.Sprintf("Since then %s answers %d where it answered %d", f.Name, code, passedCode)
	} else {
		text += fmt.Sprintf("Since then %s fails", f.Name)
	}
	switch after := notRunAfter(runs[f.Latest].Nodes, f.At); after {
	case 0:
	case 1:
		text += ", so the step after it no longer runs"
	default:
		text += fmt.Sprintf(", so the %d steps after it no longer run", after)
	}
	return text + "."
}

func notRunAfter(nodes []flowi.RunNodeSummary, at int) int {
	n := 0
	for _, node := range nodes[at:] {
		if node.Status == "skipped" || node.Status == "" {
			n++
		}
	}
	return n
}

// slowShown is how many of the slowest steps a folded timeline keeps.
const slowShown = 3

// foldOver is how many steps a timeline shows before it folds.
const foldOver = 8

// TimelineStep is one step of a saved run on the run's clock. Left and Width are parts of the whole run, 0 to 1.
type TimelineStep struct {
	Name, Status, Took string
	Left, Width        float64
	Failed, NotRun     bool
}

// TimelineLine is a line of a folded timeline: a step, or how many steps are left out there.
type TimelineLine struct {
	Gap  int
	Step TimelineStep
}

// RunTimelineView is a saved run's steps in the flow's order. Short is set for a long flow: the failed step, the one
// before it and the slowest, with the others counted between them.
type RunTimelineView struct {
	Steps []TimelineStep
	Short []TimelineLine
}

// TimelineOf lays out the top-level steps of s with the times steps recorded.
func TimelineOf(s flowi.RunSummary, steps flowi.RunSteps) RunTimelineView {
	recorded := map[string]flowi.RunStep{}
	var end time.Duration
	for _, st := range steps.Steps {
		recorded[st.ID] = st
		end = max(end, st.End)
	}
	nodes := s.Nodes
	// A report without its list of steps still has what each step recorded.
	if len(nodes) == 0 {
		for _, st := range steps.Steps {
			nodes = append(nodes, flowi.RunNodeSummary{ID: st.ID, Status: st.Status})
		}
	}
	out := RunTimelineView{Steps: []TimelineStep{}}
	took := make([]time.Duration, len(nodes))
	for i, n := range nodes {
		st := recorded[n.ID]
		took[i] = max(st.End-st.Start, 0)
		step := TimelineStep{Name: runStepTitle(n), Status: n.Status, Failed: IsFailedStatus(n.Status), NotRun: n.Status == "skipped" || n.Status == ""}
		if !step.NotRun {
			step.Took = TookText(took[i])
			if end > 0 {
				step.Left, step.Width = float64(st.Start)/float64(end), float64(took[i])/float64(end)
			}
		}
		out.Steps = append(out.Steps, step)
	}
	if len(out.Steps) > foldOver {
		out.Short = foldSteps(out.Steps, took)
	}
	return out
}

func foldSteps(steps []TimelineStep, took []time.Duration) []TimelineLine {
	ran := []int{}
	for i, s := range steps {
		if !s.NotRun {
			ran = append(ran, i)
		}
	}
	slices.SortStableFunc(ran, func(a, b int) int { return int(took[b] - took[a]) })
	keep := map[int]bool{}
	for _, i := range ran[:min(slowShown, len(ran))] {
		keep[i] = true
	}
	if f := slices.IndexFunc(steps, func(s TimelineStep) bool { return s.Failed }); f >= 0 {
		keep[f], keep[max(f-1, 0)] = true, true
	}
	lines := []TimelineLine{}
	gap := 0
	for i, s := range steps {
		if !keep[i] {
			gap++
			continue
		}
		if gap > 0 {
			lines, gap = append(lines, TimelineLine{Gap: gap}), 0
		}
		lines = append(lines, TimelineLine{Step: s})
	}
	if gap > 0 {
		lines = append(lines, TimelineLine{Gap: gap})
	}
	return lines
}
