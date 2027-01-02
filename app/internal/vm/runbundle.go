// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"regexp"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/bugreport"
)

// RunReportInput lays run against baseline (the zero SavedRun for none) as the input of a bug report or a bundle: the
// verdict and first difference in the run inspector's words, and every step with what it sent, got and said. The
// step that failed and the first that differs get a section of their own in a bug report; a bundle holds them all.
// env and flow are what the history list knows of the run; label names the baseline ("last green run 14:03").
func RunReportInput(flow, env, label string, baseline, run SavedRun) bugreport.RunInput {
	insp := InspectRuns(baseline, run)
	hasBase := baseline.Steps.ID != ""
	in := bugreport.RunInput{Flow: flow, RunID: run.Steps.ID, Env: env, Status: run.Steps.Status, Vars: run.Detail.Vars}
	if hasBase {
		in.Baseline = label
	}
	if f := insp.Failure; f != nil {
		in.Failure = f.Text
	}
	if f := insp.First; f != nil {
		in.First = FirstDifferenceSentence(*f, label)
		for _, l := range f.Lines {
			in.FirstLines = append(in.FirstLines, linePrefix(l.Kind)+l.Text)
		}
	}
	about := map[string]bool{}
	if f := insp.Failure; f != nil {
		about = stepsRead(run.Detail.Steps[f.Step])
	}
	for _, st := range insp.Steps {
		d := run.Detail.Steps[st.ID]
		step := bugreport.RunStep{ID: st.ID, Status: st.Status, Sent: d.Sent, Request: d.Request, Outputs: d.Outputs, Checks: d.Checks, Problems: d.Problems, Changed: st.Changed}
		step.Detailed = (insp.Failure != nil && insp.Failure.Step == st.ID) || (insp.First != nil && insp.First.Step == st.ID) || about[st.ID]
		if st.Changed {
			sent, received := diffStep(baseline.Detail.Steps[st.ID], d)
			step.SentDiff, step.ReceivedDiff = prefixed(changedOnly(sent)), prefixed(changedOnly(received))
		}
		in.Steps = append(in.Steps, step)
	}
	return in
}

// stepRead finds the steps an expression reads: nodes.login.status reads login.
var stepRead = regexp.MustCompile(`\bnodes\.([A-Za-z0-9_-]+)`)

// stepsRead are the steps the failed checks of d were about.
//
// Before: a check on another step's answer failed and the report left that step's request and response out.
func stepsRead(d flowi.RunStepDetail) map[string]bool {
	texts := slices.Clone(d.Problems)
	for _, c := range d.Checks {
		if c.Verdict != "passed" {
			texts = append(texts, c.Line)
		}
	}
	out := map[string]bool{}
	for _, t := range texts {
		for _, m := range stepRead.FindAllStringSubmatch(t, -1) {
			out[m[1]] = true
		}
	}
	return out
}

// FirstDifferenceSentence says where a run first differs from the baseline, as the run inspector does.
func FirstDifferenceSentence(f FirstDifference, label string) string {
	if f.Failing {
		return f.Step + " is the first step that differs from the " + label + ": " + f.Text + ". Nothing before it does."
	}
	return "The first difference from the " + label + " is in " + f.Step + ": " + f.Text + "."
}

func linePrefix(kind string) string {
	switch kind {
	case LineAdd:
		return "+ "
	case LineDel:
		return "- "
	}
	return "  "
}

func prefixed(lines []BodyLine) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, linePrefix(l.Kind)+l.Text)
	}
	return out
}

// changedOnly keeps the added and deleted lines of a diff (a bundle is read by a person, who has the runs for the rest).
func changedOnly(lines []BodyLine) []BodyLine { return changedLines(lines, len(lines)) }

// ReportInput reads the saved run id, and the baseline beside it when baselineID is not "", and lays them out for a
// bug report or a bundle, off the UI goroutine. label names the baseline run in the words of the report.
func (h *RunHistory) ReportInput(id, baselineID, flow, label string, done func(bugreport.RunInput, error)) {
	type result struct {
		v   bugreport.RunInput
		err error
	}
	env := h.envOf(id)
	Run(h.w, func() result {
		run, baseline, err := h.readPair(id, baselineID)
		if err != nil {
			return result{err: err}
		}
		return result{v: RunReportInput(flow, env, strings.TrimSpace(label), baseline, run)}
	}, func(r result) { done(r.v, r.err) })
}

// envOf is the environment the listed run id ran in; "" when it is not listed.
func (h *RunHistory) envOf(id string) string {
	for _, r := range h.runs {
		if r.ID == id {
			return r.Env
		}
	}
	return ""
}
