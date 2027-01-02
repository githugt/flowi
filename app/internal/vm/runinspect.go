// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// maxFirstLines bounds the changed lines the first difference quotes: enough to name what moved, not a whole body.
const maxFirstLines = 6

// Where a first difference is: what about the step differs from the baseline run.
const (
	DiffStatus   = "status"   // the step ended differently (passed there, failed here)
	DiffSent     = "sent"     // the step asked for something else
	DiffReceived = "received" // the step got something else back
)

// InspectedStep is one step of a run laid beside the same step of the baseline run (the last green one).
type InspectedStep struct {
	ID     string
	Status string
	// Start and Duration place the step on the run's clock; the Base ones are the baseline's, zero when it had no
	// such step or the step did not run there.
	Start, Duration         time.Duration
	BaseStatus              string
	BaseStart, BaseDuration time.Duration
	// Changed says the step's status, request or result differs from the baseline's. Headers are left out of the
	// judgement: a date or a request id differs on every run and would mark every step.
	Changed bool
}

// FirstDifference is the first step, in the order the run took them, whose status, request or result differs from the
// baseline run's: where to start reading when the run went wrong.
type FirstDifference struct {
	Step string
	What string // DiffStatus, DiffSent or DiffReceived: the first of these that differs
	// Lines are the changed lines (added: this run, deleted: the baseline), at most maxFirstLines.
	Lines []BodyLine
	// Failing is true when the step is the one that failed: nothing before it differs, so its own request or result
	// is the place to look.
	Failing bool
	// Text says what differs in a clause that follows the step's name: "got something else back".
	Text string
}

// FailedStep is the first step of a run that went wrong, and what it said about it in plain words.
type FailedStep struct {
	Step string
	Text string // "create failed: check status == 201 (was 422)"
}

// RunInspection is a run read against the baseline run: each step beside its twin, and the first difference.
type RunInspection struct {
	RunID, BaselineID string
	Steps             []InspectedStep
	First             *FirstDifference // nil when there is no baseline or nothing differs
	Failure           *FailedStep      // nil when no step went wrong
	Vars              []VarChange      // variables the two runs ended with differently
	Produced          []ValueRow       // the flow's declared outputs as the run ended, beside the baseline's
	Verdict           RunVerdict       // how the run ended: the header's headline and counts
}

// ValueRow is one named value of a step or a run laid beside the same value in the baseline run.
type ValueRow struct {
	Name, Value, Before string
	HadBefore           bool // the baseline run had the value
	Changed             bool // there is a baseline and the value differs from it (or is new, or is gone)
	Gone                bool // the baseline had it and this run does not
}

// OutcomeRow is an outcome the step ended with, and the steps that follow it.
type OutcomeRow struct {
	Name string
	// To are the steps the outcome leads to, in flow order; empty when it leads nowhere.
	To []string
	// Dangling says a named outcome of the request (not success or failure) fired with no step connected to it: the
	// flow goes on as if nothing happened, which is rarely what the person drew.
	Dangling bool
}

// StepInspection is one step of a run, line by line against the baseline run's.
type StepInspection struct {
	Sent, Received []BodyLine
	Checks         []report.Check
	Problems       []string
	// Vars are the flow's variables as the step left them, beside the baseline's; HasVars says this run kept them for
	// the step (an older run, a skipped step or one inside a batch did not: the run's final variables are then the
	// nearest there is).
	Vars    []ValueRow
	HasVars bool
	// SentFull says this and the baseline's step both kept the request's headers and body, so Sent compares them.
	SentFull bool
	// HasRequest says this run kept the request's headers and body for the step.
	HasRequest bool
	Outcomes   []OutcomeRow
	// Extracted are the values the step took from its response (the outputs besides status, headers and body).
	Extracted []ValueRow
}

// InspectRuns lays run beside baseline step by step. A zero baseline (no run to compare with) still lists the steps.
func InspectRuns(baseline, run SavedRun) RunInspection {
	out := RunInspection{RunID: run.Steps.ID, BaselineID: baseline.Steps.ID, Steps: []InspectedStep{}}
	hasBase := baseline.Steps.ID != ""
	out.Failure = failureOf(run)
	out.Produced = declaredRows(baseline, run, hasBase)
	twins := map[string]flowi.RunStep{}
	for _, st := range baseline.Steps.Steps {
		twins[st.ID] = st
	}
	for _, st := range run.Steps.Steps {
		step := InspectedStep{ID: st.ID, Status: st.Status, Start: st.Start, Duration: st.End - st.Start}
		if twin, ok := twins[st.ID]; ok {
			step.BaseStatus, step.BaseStart, step.BaseDuration = twin.Status, twin.Start, twin.End-twin.Start
		}
		if what := stepDifference(baseline.Detail, run.Detail, st.ID); hasBase && what != "" {
			step.Changed = true
			if out.First == nil {
				out.First = firstDifferenceOf(baseline.Detail, run.Detail, st.ID, what)
			}
		}
		out.Steps = append(out.Steps, step)
	}
	if hasBase {
		out.Vars = varChanges(baseline.Detail.Vars, run.Detail.Vars)
		if out.First != nil {
			out.First.Failing = IsFailedStatus(run.Detail.Steps[out.First.Step].Status)
		}
	}
	out.Verdict = RunVerdictOf(out.Steps, run.Steps.Status)
	return out
}

// stepDifference says what differs at step between baseline and run: "" when nothing does, or when the step did not
// run in one of them (a step the failure cut off is not a difference to chase).
func stepDifference(baseline, run flowi.RunDetail, step string) string {
	was, ok := baseline.Steps[step]
	now, ran := run.Steps[step]
	if !ok || !ran || !didRun(was) || !didRun(now) {
		return ""
	}
	switch {
	case was.Status != now.Status:
		return DiffStatus
	case !slices.Equal(stableSentLines(was, now), stableSentLines(now, was)):
		return DiffSent
	case !slices.Equal(OutputLines(stableOutputs(was.Outputs)), OutputLines(stableOutputs(now.Outputs))):
		return DiffReceived
	}
	return ""
}

func didRun(d flowi.RunStepDetail) bool { return d.Status != "" && d.Status != "skipped" }

// stableOutputs is a step's outputs without the response headers, which differ on every run (a date, a request id).
// OutputLines already leaves out the time the step took. Outputs are compared by the lines they show, so 200 and 200.0
// from a re-read file agree.
func stableOutputs(outputs map[string]any) map[string]any {
	shown := maps.Clone(outputs)
	delete(shown, "headers")
	return shown
}

func firstDifferenceOf(baseline, run flowi.RunDetail, step, what string) *FirstDifference {
	was, now := baseline.Steps[step], run.Steps[step]
	_, received := diffStep(was, now)
	sent := ShownSentDiff(was, now)
	lines := map[string][]BodyLine{DiffSent: sent, DiffReceived: received}[what]
	if what == DiffStatus {
		lines = []BodyLine{{LineDel, baseline.Steps[step].Status}, {LineAdd, run.Steps[step].Status}}
	}
	text := map[string]string{
		DiffStatus:   "it ended differently",
		DiffSent:     "it asked for something else",
		DiffReceived: "it got something else back",
	}[what]
	return &FirstDifference{Step: step, What: what, Lines: changedLines(lines, maxFirstLines), Text: text}
}

// ShownSentDiff is how what a step sent differs, without the headers made for each call.
//
// Before: the "first difference" card showed two X-Trace ids as part of what differed.
func ShownSentDiff(was, now flowi.RunStepDetail) []BodyLine {
	return LineDiff(stableSentLines(was, now), stableSentLines(now, was))
}

// failureOf finds the first step of run, in the order the steps ran, that went wrong, and says why: the first check
// that failed, else the first problem it raised.
func failureOf(run SavedRun) *FailedStep {
	for _, st := range run.Steps.Steps {
		d := run.Detail.Steps[st.ID]
		if !IsFailedStatus(d.Status) {
			continue
		}
		text := st.ID + " failed"
		for _, c := range d.Checks {
			if c.Verdict == "passed" {
				continue
			}
			text += ": check " + c.Line
			if c.Note != "" {
				if strings.HasPrefix(c.Note, "(") {
					text += " " + c.Note // "(saw: …)" comes bracketed. Before: it was bracketed twice.
				} else {
					text += fmt.Sprintf(" (%s)", c.Note)
				}
			}
			return &FailedStep{Step: st.ID, Text: text}
		}
		if len(d.Problems) > 0 {
			text += ": " + d.Problems[0]
		}
		return &FailedStep{Step: st.ID, Text: text}
	}
	return nil
}

// changedLines keeps the added and deleted lines of a diff, at most limit.
func changedLines(lines []BodyLine, limit int) []BodyLine {
	out := []BodyLine{}
	for _, l := range lines {
		if l.Kind != LineSame && len(out) < limit {
			out = append(out, l)
		}
	}
	return out
}

// InspectStep reads one step of run against the same step of baseline, line by line: what it sent, what came back, and
// what its checks and problems were in this run. With no baseline every line is shown as it is.
func InspectStep(baseline, run SavedRun, step string) StepInspection {
	now := run.Detail.Steps[step]
	hasBase := baseline.Steps.ID != ""
	was := baseline.Detail.Steps[step]
	out := StepInspection{Checks: withFailedAsserts(now.Checks, now.Problems), Problems: now.Problems, HasRequest: now.Request != nil,
		HasVars: now.HasVars, Outcomes: outcomeRows(now.Outcomes), Extracted: extractedRows(was.Outputs, now.Outputs, hasBase && didRun(was))}
	if !hasBase {
		// Nothing to compare with: the lines are shown as they are, not as all added.
		out.Sent, out.Received = tagged(LineSame, sentLines(now, now.Request != nil)), tagged(LineSame, OutputLines(now.Outputs))
		out.Vars = stepVarRows(flowi.RunStepDetail{}, now, false)
		return out
	}
	out.SentFull = now.Request != nil && was.Request != nil
	out.Sent, out.Received = diffStep(was, now)
	out.Vars = stepVarRows(was, now, true)
	return out
}

// stepVarRows lays the variables a step left beside the ones the baseline's step left. When either run did not keep
// them for the step, the final variables of both runs are not used here: the caller says so.
func stepVarRows(was, now flowi.RunStepDetail, hasBase bool) []ValueRow {
	if !now.HasVars {
		return nil
	}
	if hasBase && !was.HasVars {
		hasBase = false // the baseline kept none for this step: nothing honest to compare with
	}
	return valueRows(was.Vars, now.Vars, hasBase)
}

// valueRows lays two sets of named values side by side, sorted by name: every value of now, and those only before had.
func valueRows(before, now map[string]any, hasBase bool) []ValueRow {
	names := slices.Sorted(maps.Keys(now))
	if hasBase {
		for name := range before {
			if _, has := now[name]; !has {
				names = append(names, name)
			}
		}
		slices.Sort(names)
	}
	out := make([]ValueRow, 0, len(names))
	for _, name := range names {
		b, hadB := before[name]
		a, hadA := now[name]
		row := ValueRow{Name: name, Value: oneLineValue(a), Before: oneLineValue(b), HadBefore: hasBase && hadB, Gone: hasBase && hadB && !hadA}
		row.Changed = hasBase && (hadB != hadA || row.Value != row.Before)
		out = append(out, row)
	}
	return out
}

// declaredRows are the flow's declared outputs as run ended them, beside the baseline's.
func declaredRows(baseline, run SavedRun, hasBase bool) []ValueRow {
	toMap := func(list []report.OutputValue) map[string]any {
		m := make(map[string]any, len(list))
		for _, o := range list {
			m[o.Name] = o.Value
		}
		return m
	}
	rows := valueRows(toMap(baseline.Detail.Declared), toMap(run.Detail.Declared), hasBase)
	// Declared order is the flow's, not alphabetical.
	order := map[string]int{}
	for i, o := range run.Detail.Declared {
		order[o.Name] = i
	}
	slices.SortStableFunc(rows, func(a, b ValueRow) int {
		ia, oka := order[a.Name]
		ib, okb := order[b.Name]
		switch {
		case oka && okb:
			return ia - ib
		case oka:
			return -1
		case okb:
			return 1
		}
		return 0
	})
	return rows
}

// notExtracted are the outputs a request step always has; any other output was taken from the response by name.
func notExtracted() []string {
	return []string{"status", "headers", "body", "time", "vars", "ratelimit"}
}

// extractedRows are the values a step took from its response (extract rules), beside the baseline's.
func extractedRows(before, now map[string]any, hasBase bool) []ValueRow {
	keep := func(m map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range m {
			if !slices.Contains(notExtracted(), k) {
				out[k] = v
			}
		}
		return out
	}
	return valueRows(keep(before), keep(now), hasBase)
}

// outcomeRows lists the outcomes a step ended with; their routes are added by RouteOutcomes.
func outcomeRows(names []string) []OutcomeRow {
	out := make([]OutcomeRow, 0, len(names))
	for _, n := range names {
		out = append(out, OutcomeRow{Name: n})
	}
	return out
}

// RouteOutcomes fills in where each outcome of step leads in flow f (the top-level steps' arrows), and marks a named
// outcome that leads nowhere.
func RouteOutcomes(rows []OutcomeRow, f model.Flow, step string) []OutcomeRow {
	out := slices.Clone(rows)
	for i := range out {
		previous := ""
		for _, n := range f.Nodes {
			for _, a := range n.Arrows(previous) {
				if a.From == step && a.Takes(out[i].Name) {
					out[i].To = append(out[i].To, n.ID)
				}
			}
			previous = n.ID
		}
		named := out[i].Name != model.OutcomeSuccess && out[i].Name != model.OutcomeFailure
		out[i].Dangling = named && len(out[i].To) == 0
	}
	return out
}

// diffStep lines up what a step sent and got back in two runs, with the response headers as they are. The request's
// headers and body are compared only when both runs kept them: an older run keeps just the method and address, and
// laying new lines over none would show every header as added.
func diffStep(was, now flowi.RunStepDetail) (sent, received []BodyLine) {
	full := was.Request != nil && now.Request != nil
	return LineDiff(sentLines(was, full), sentLines(now, full)), LineDiff(OutputLines(was.Outputs), OutputLines(now.Outputs))
}

// sentLines is what a step sent as lines: "METHOD url", then (when full) the headers by name, a blank line and the body.
func sentLines(d flowi.RunStepDetail, full bool) []string {
	return requestLines(d, full, nil)
}

// volatileRequestHeaders differ on every send without the request being different: an id made for the call.
func volatileRequestHeaders() []string {
	return []string{"date", "x-request-id", "request-id", "x-correlation-id", "x-trace", "x-trace-id", "x-b3-traceid", "x-b3-spanid", "traceparent", "tracestate", "idempotency-key", "x-amzn-trace-id"}
}

// stableSentLines is sentLines for judging whether two runs sent the same thing: the headers that differ on every send
// are left out. other says whether the run compared with kept a request too.
func stableSentLines(d, other flowi.RunStepDetail) []string {
	return requestLines(d, d.Request != nil && other.Request != nil, volatileRequestHeaders())
}

func requestLines(d flowi.RunStepDetail, full bool, skip []string) []string {
	if d.Sent == "" {
		return nil
	}
	lines := []string{d.Sent}
	r := d.Request
	if !full || r == nil {
		return lines
	}
	headers := slices.Clone(r.Headers)
	slices.SortStableFunc(headers, func(a, b report.Header) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	for _, h := range headers {
		if !slices.Contains(skip, strings.ToLower(h.Name)) {
			lines = append(lines, h.Name+": "+h.Value)
		}
	}
	switch {
	case r.Body != "":
		lines = append(lines, "")
		lines = append(lines, strings.Split(r.Body, "\n")...)
	case r.BodyNote != "":
		lines = append(lines, "", "("+r.BodyNote+")")
	}
	return lines
}

// Inspect reads the saved run id, and the baseline run beside it when baselineID is not "", and lays them side by side,
// off the UI goroutine.
func (h *RunHistory) Inspect(id, baselineID string, done func(RunInspection, error)) {
	type result struct {
		v   RunInspection
		err error
	}
	Run(h.w, func() result {
		run, baseline, err := h.readPair(id, baselineID)
		if err != nil {
			return result{err: err}
		}
		return result{v: InspectRuns(baseline, run)}
	}, func(r result) { done(r.v, r.err) })
}

// InspectOne reads the saved run id, and the baseline beside it when baselineID is not "", and compares one step of
// them line by line, off the UI goroutine.
func (h *RunHistory) InspectOne(id, baselineID, step string, done func(StepInspection, error)) {
	type result struct {
		v   StepInspection
		err error
	}
	Run(h.w, func() result {
		run, baseline, err := h.readPair(id, baselineID)
		if err != nil {
			return result{err: err}
		}
		return result{v: InspectStep(baseline, run, step)}
	}, func(r result) { done(r.v, r.err) })
}

// readPair reads the run and its baseline; a baseline of "" is the zero SavedRun, which compares as nothing.
func (h *RunHistory) readPair(id, baselineID string) (run, baseline SavedRun, err error) {
	if run, err = h.read(id); err != nil || baselineID == "" {
		return run, baseline, err
	}
	baseline, err = h.read(baselineID)
	return run, baseline, err
}

// read reads a saved run both ways on the calling goroutine (it is for use inside Run).
func (h *RunHistory) read(id string) (SavedRun, error) {
	steps, err := h.b.FlowRunSteps(h.target, id)
	if err != nil {
		return SavedRun{}, err
	}
	detail, err := h.b.FlowRunDetail(h.target, id)
	return SavedRun{Steps: steps, Detail: detail}, err
}

// withFailedAsserts adds a failed row for each assertion the step's problems name and its checks do not: one written in
// a hook, or a Check step's own.
//
// Before: "Assertions 0" on a step that had failed with "assertion failed".
func withFailedAsserts(checks []report.Check, problems []string) []report.Check {
	out := slices.Clone(checks)
	for _, p := range problems {
		if !strings.HasPrefix(p, assertFailedPrefix) {
			continue
		}
		line := plainProblem(p)
		if !slices.ContainsFunc(checks, func(c report.Check) bool { return c.Verdict != "passed" && strings.HasPrefix(line, c.Line) }) {
			out = append(out, report.Check{Line: line, Verdict: "failed"})
		}
	}
	return out
}
