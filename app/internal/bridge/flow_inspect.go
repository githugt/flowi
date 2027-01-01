// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"os"

	"github.com/githugt/flowi/lib/bugreport"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// InspectedStepView is a step of a run beside the same step of the baseline run (the last green one), for the run
// dock's list and its waterfall: where each step sat on its run's clock, and whether it differs.
type InspectedStepView struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Failed bool   `json:"failed"` // vm.IsFailedStatus(Status)
	// StartMs and DurationMs are on this run's clock; the Base ones are the baseline's, 0 when it had no such step.
	StartMs        float64 `json:"startMs"`
	DurationMs     float64 `json:"durationMs"`
	BaseStatus     string  `json:"baseStatus,omitempty"`
	BaseStartMs    float64 `json:"baseStartMs"`
	BaseDurationMs float64 `json:"baseDurationMs"`
	Changed        bool    `json:"changed"`
}

// FirstDifferenceView is the first step whose status, request or result differs from the baseline's.
type FirstDifferenceView struct {
	Step    string         `json:"step"`
	What    string         `json:"what"` // status, sent or received
	Text    string         `json:"text"` // "it got something else back": follows the step's name
	Lines   []BodyLineView `json:"lines"`
	Failing bool           `json:"failing"` // the step is the one that failed
}

// FailedStepView is the first step that went wrong, in plain words.
type FailedStepView struct {
	Step string `json:"step"`
	Text string `json:"text"`
}

// RunInspectionView is a run laid against the baseline run: the steps, the first difference and the variables that
// ended differently.
type RunInspectionView struct {
	RunID      string               `json:"runId"`
	BaselineID string               `json:"baselineId"`
	Steps      []InspectedStepView  `json:"steps"`
	First      *FirstDifferenceView `json:"first,omitempty"`
	Failure    *FailedStepView      `json:"failure,omitempty"`
	Vars       []VarChangeView      `json:"vars"`
	// Produced are the flow's declared outputs as the run ended, beside the baseline's.
	Produced []ValueRowView `json:"produced"`
	// Verdict is how the run ended in the header's words: "Failed at pay", "3 passed, 1 failed, 1 not run".
	Verdict RunVerdictView `json:"verdict"`
}

// RunVerdictView is vm.RunVerdict for the window.
type RunVerdictView struct {
	Headline    string   `json:"headline"`
	Tally       string   `json:"tally"`
	Passed      int      `json:"passed"`
	Failed      int      `json:"failed"`
	NotRun      int      `json:"notRun"`
	FailedSteps []string `json:"failedSteps"`
}

// ValueRowView is a named value of a step or a run beside the baseline's.
type ValueRowView struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Before    string `json:"before"`
	HadBefore bool   `json:"hadBefore"`
	Changed   bool   `json:"changed"`
	Gone      bool   `json:"gone"`
}

// OutcomeRowView is an outcome a step ended with and the steps it leads to.
type OutcomeRowView struct {
	Name     string   `json:"name"`
	To       []string `json:"to"`
	Dangling bool     `json:"dangling"` // a named outcome fired with no step connected to it
}

// StepInspectionView is one step of a run line by line against the baseline's.
type StepInspectionView struct {
	Sent     []BodyLineView `json:"sent"`
	Received []BodyLineView `json:"received"`
	Checks   []TestView     `json:"checks"`
	Problems []string       `json:"problems"`
	// Vars are the flow's variables as the step left them, beside the baseline's; HasVars says this run kept them for
	// the step (an older run, or a step inside a batch, did not).
	Vars    []ValueRowView `json:"vars"`
	HasVars bool           `json:"hasVars"`
	// SentFull says both runs kept the request's headers and body, so Sent compares them; HasRequest says this run did.
	SentFull   bool `json:"sentFull"`
	HasRequest bool `json:"hasRequest"`
	// Outcomes are the outcomes the step ended with and where each leads; Extracted what it took from its response.
	Outcomes  []OutcomeRowView `json:"outcomes"`
	Extracted []ValueRowView   `json:"extracted"`
}

// InspectRun reads the saved run id and the saved run baseline (the last green one; "" for none) and lays them side by
// side: each step with its twin, the first difference and the variables that moved. The front end picks the baseline
// with the same rule the Runs tab uses, so there is one idea of "last green".
func (s *FlowService) InspectRun(node, id, baseline string) (RunInspectionView, error) {
	type result struct {
		v   vm.RunInspection
		err error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.history.Inspect(id, baseline, func(v vm.RunInspection, err error) { done <- result{v, err} })
		return nil
	}); err != nil {
		return RunInspectionView{}, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return RunInspectionView{}, werr
	}
	if r.err != nil {
		return RunInspectionView{}, r.err
	}
	return runInspectionViewOf(r.v), nil
}

// InspectStep reads one step of the saved run id line by line against the same step of the saved run baseline.
func (s *FlowService) InspectStep(node, id, baseline, step string) (StepInspectionView, error) {
	type result struct {
		v   vm.StepInspection
		err error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	var flow model.Flow
	if err := s.edit(node, func(o *openFlow) error {
		flow = o.doc.Draft()
		o.history.InspectOne(id, baseline, step, func(v vm.StepInspection, err error) { done <- result{v, err} })
		return nil
	}); err != nil {
		return StepInspectionView{}, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return StepInspectionView{}, werr
	}
	if r.err != nil {
		return StepInspectionView{}, r.err
	}
	r.v.Outcomes = vm.RouteOutcomes(r.v.Outcomes, flow, step)
	return stepInspectionViewOf(r.v), nil
}

func runInspectionViewOf(in vm.RunInspection) RunInspectionView {
	out := RunInspectionView{RunID: in.RunID, BaselineID: in.BaselineID, Steps: []InspectedStepView{}, Vars: []VarChangeView{}}
	for _, st := range in.Steps {
		out.Steps = append(out.Steps, InspectedStepView{
			ID: st.ID, Status: st.Status, Failed: vm.IsFailedStatus(st.Status), StartMs: ms(st.Start), DurationMs: ms(st.Duration),
			BaseStatus: st.BaseStatus, BaseStartMs: ms(st.BaseStart), BaseDurationMs: ms(st.BaseDuration), Changed: st.Changed,
		})
	}
	if f := in.First; f != nil {
		out.First = &FirstDifferenceView{Step: f.Step, What: f.What, Text: f.Text, Lines: bodyLinesOf(f.Lines), Failing: f.Failing}
	}
	if f := in.Failure; f != nil {
		out.Failure = &FailedStepView{Step: f.Step, Text: f.Text}
	}
	for _, v := range in.Vars {
		out.Vars = append(out.Vars, VarChangeView{Name: v.Name, Before: v.Before, After: v.After, HadBefore: v.HadBefore, HadAfter: v.HadAfter})
	}
	out.Produced = inspectedRowsOf(in.Produced)
	v := in.Verdict
	out.Verdict = RunVerdictView{Headline: v.Headline, Tally: v.Tally, Passed: v.Passed, Failed: v.Failed, NotRun: v.NotRun, FailedSteps: append([]string{}, v.FailedSteps...)}
	return out
}

func stepInspectionViewOf(in vm.StepInspection) StepInspectionView {
	out := StepInspectionView{Sent: bodyLinesOf(in.Sent), Received: bodyLinesOf(in.Received), Checks: []TestView{}, Problems: append([]string{}, in.Problems...),
		Vars: inspectedRowsOf(in.Vars), HasVars: in.HasVars, SentFull: in.SentFull, HasRequest: in.HasRequest, Extracted: inspectedRowsOf(in.Extracted), Outcomes: []OutcomeRowView{}}
	for _, o := range in.Outcomes {
		out.Outcomes = append(out.Outcomes, OutcomeRowView{Name: o.Name, To: nonNil(o.To), Dangling: o.Dangling})
	}
	for _, c := range in.Checks {
		out.Checks = append(out.Checks, TestView{Name: c.Line, Detail: c.Note, Passed: c.Verdict == "passed"})
	}
	return out
}

func bodyLinesOf(lines []vm.BodyLine) []BodyLineView {
	out := make([]BodyLineView, 0, len(lines))
	for _, l := range lines {
		out = append(out, BodyLineView{Kind: l.Kind, Text: l.Text})
	}
	return out
}

func inspectedRowsOf(rows []vm.ValueRow) []ValueRowView {
	out := make([]ValueRowView, 0, len(rows))
	for _, r := range rows {
		out = append(out, ValueRowView{Name: r.Name, Value: r.Value, Before: r.Before, HadBefore: r.HadBefore, Changed: r.Changed, Gone: r.Gone})
	}
	return out
}

// RunReportView is a run written for a bug report or a bundle, and what was masked in it.
type RunReportView struct {
	Text   string   `json:"text"`
	Masked []string `json:"masked"`
}

// runReportInput reads the saved run id and the baseline (label names it: "last green run (14:03)") for a report.
func (s *FlowService) runReportInput(node, id, baseline, label string) (bugreport.RunInput, error) {
	type result struct {
		v   bugreport.RunInput
		err error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.history.ReportInput(id, baseline, o.doc.Draft().Name, label, func(v bugreport.RunInput, err error) { done <- result{v, err} })
		return nil
	}); err != nil {
		return bugreport.RunInput{}, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return bugreport.RunInput{}, werr
	}
	return r.v, r.err
}

// RunBugReport writes the saved run id as Markdown for a bug report: how it ended, the first difference from the
// baseline run, the steps, and for the step that failed and the first that differs its request, response, checks and
// problems. Every credential-named header, query parameter and JSON field is masked, as for a single request's report.
func (s *FlowService) RunBugReport(node, id, baseline, label string) (RunReportView, error) {
	in, err := s.runReportInput(node, id, baseline, label)
	if err != nil {
		return RunReportView{}, err
	}
	rep := bugreport.BuildRun(in, bugreport.Options{})
	return RunReportView{Text: rep.Markdown, Masked: append([]string{}, rep.Masked...)}, nil
}

// SaveRunBundle asks where to save the saved run id as a bundle, a JSON file of its steps, diffs and failures with
// credentials masked, and writes it there. It returns the file, "" when the person cancelled. The file is for a person or
// a tool to read: it is not a recording that can be replayed.
func (s *FlowService) SaveRunBundle(node, id, baseline, label string) (string, error) {
	if s.app.pickers.Save == nil {
		return "", errNoDialogs
	}
	in, err := s.runReportInput(node, id, baseline, label)
	if err != nil {
		return "", err
	}
	path, err := s.app.pickers.Save("Save the run bundle", "run-"+id+".bundle.json")
	if err != nil || path == "" {
		return "", err
	}
	data, masked, err := bugreport.BuildBundle(in)
	if err != nil {
		return "", errors.New(vm.ErrorText(err))
	}
	_ = masked // the file lists what it masked itself
	// 0600: a bundle holds response bodies, which may hold data that is not a credential but is not for everyone.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("saving the bundle: %w", err)
	}
	return path, nil
}

// SavedPartInputs lists the variables a re-run from step would read from the saved run id: the inputs of "edit and
// re-run" for a run picked from the history. A variable that held a secret is listed as masked, without its value.
func (s *FlowService) SavedPartInputs(node, run, step string) ([]PartInputView, error) {
	out := []PartInputView{}
	err := s.edit(node, func(o *openFlow) error {
		got, err := o.run.SavedPartInputs(run, step, vm.ScopeFrom)
		for _, in := range got {
			out = append(out, PartInputView{Name: in.Name, Value: in.Value, Masked: in.Masked, Readers: nonNil(in.Readers)})
		}
		return err
	})
	return out, err
}

// RunPartEditedFrom runs from step, as RunPartEdited does, reading the steps before it and the variables from the saved
// run id instead of this window's results. A secret masked out of that run is not passed on; a value given in edits is.
func (s *FlowService) RunPartEditedFrom(node, run, step string, inputs, edits map[string]string) error {
	return s.edit(node, func(o *openFlow) error {
		ok, err := o.run.RunPartEditedFrom(run, s.app.workspace.SelectedEnv(), inputs, step, vm.ScopeFrom, edits)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("no step %q to run", step)
		}
		return nil
	})
}
