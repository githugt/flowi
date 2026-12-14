// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

// SavedRunView is a saved run laid out the way the live run is, so the Steps list and the Timeline show either one:
// each step's status and result line, and the bars on the run's clock.
type SavedRunView struct {
	Statuses map[string]string `json:"statuses"`
	// Failed says a step failed, errored or was aborted (vm.IsFailedStatus); FailedSteps names them.
	Failed      bool              `json:"failed"`
	FailedSteps []string          `json:"failedSteps"`
	Results     map[string]string `json:"results"`
	Timeline    []TimelineBar     `json:"timeline"`
}

// RunSteps reads the saved run id of the flow step by step.
func (s *FlowService) RunSteps(node, id string) (SavedRunView, error) {
	type result struct {
		steps flowi.RunSteps
		err   error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.history.Steps(id, func(r flowi.RunSteps, err error) { done <- result{r, err} })
		return nil
	}); err != nil {
		return SavedRunView{}, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return SavedRunView{}, werr
	}
	if r.err != nil {
		return SavedRunView{}, r.err
	}
	return savedRunViewOf(r.steps), nil
}

// SavedStepData is what the saved run id recorded at a step, for the box under the step's card while the run is shown
// on the canvas. A report holds the step's outputs, checks and problems but not its request and response, so only
// those tabs are offered.
func (s *FlowService) SavedStepData(node, id, step string) (NodeData, error) {
	type result struct {
		run vm.SavedRun
		err error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.history.Read(id, func(r vm.SavedRun, err error) { done <- result{r, err} })
		return nil
	}); err != nil {
		return NodeData{}, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return NodeData{}, werr
	}
	if r.err != nil {
		return NodeData{}, r.err
	}
	return savedStepDataOf(r.run, step), nil
}

// savedStepDataOf lays one step of a saved run out as the box under a card shows a live one. A step the run did not
// reach has no status, so the box says it did not run.
func savedStepDataOf(run vm.SavedRun, id string) NodeData {
	data := NodeData{Step: id, Kind: "step", Input: []PartView{}, Output: []PartView{}, Tests: []TestView{}, Diags: []string{}, Conformance: []vm.ConformanceFinding{}, Messages: []StepMessage{}}
	for _, st := range run.Steps.Steps {
		if st.ID == id {
			data.Instances = st.Instances
			data.Duration = (st.End - st.Start).Round(time.Millisecond).String()
		}
	}
	d, ok := run.Detail.Steps[id]
	if !ok {
		return data
	}
	data.Status = d.Status
	data.Failed = vm.IsFailedStatus(d.Status)
	if len(d.Outputs) > 0 {
		if pretty, err := json.MarshalIndent(d.Outputs, "", "  "); err == nil {
			data.Output = append(data.Output, PartView{Heading: "Outputs", Kind: "code", Code: string(pretty), Lang: vm.LangJSON})
		}
	}
	if d.Reason != "" {
		data.Output = append(data.Output, PartView{Heading: "Skipped", Kind: "lines", Lines: []string{d.Reason}})
	}
	for _, c := range d.Checks {
		data.Tests = append(data.Tests, TestView{Name: c.Line, Detail: c.Note, Passed: c.Verdict == "passed"})
	}
	data.Diags = append(data.Diags, d.Problems...)
	return data
}

// savedRunViewOf lays the steps of a saved run out for the Steps list and the Timeline. A step with no start time
// (a report from before steps carried one) is listed but has no bar.
func savedRunViewOf(r flowi.RunSteps) SavedRunView {
	v := SavedRunView{Statuses: map[string]string{}, FailedSteps: []string{}, Results: map[string]string{}, Timeline: []TimelineBar{}}
	for _, st := range r.Steps {
		v.Statuses[st.ID] = st.Status
		v.Results[st.ID] = savedResultLine(st)
		if st.End > 0 || st.Start > 0 {
			v.Timeline = append(v.Timeline, TimelineBar{Step: st.ID, Status: st.Status, StartMs: ms(st.Start), EndMs: ms(max(st.End, st.Start))})
		}
	}
	v.FailedSteps = vm.FailedSteps(v.Statuses)
	v.Failed = len(v.FailedSteps) > 0
	slices.SortStableFunc(v.Timeline, func(a, b TimelineBar) int { return int(a.StartMs - b.StartMs) })
	return v
}

// savedResultLine is a step's line in the list, as resultLine words it for a live run: the status when it is not a
// plain pass, the HTTP code, how many times it ran, and how long.
func savedResultLine(st flowi.RunStep) string {
	var parts []string
	if st.Status != "passed" || st.Code == 0 {
		parts = append(parts, st.Status)
	}
	if st.Code > 0 {
		parts = append(parts, fmt.Sprint(st.Code))
	}
	if st.Instances > 1 {
		parts = append(parts, fmt.Sprintf("%d runs", st.Instances))
	}
	if d := st.End - st.Start; d > 0 {
		parts = append(parts, d.Round(time.Millisecond).String())
	}
	return strings.Join(parts, " · ")
}
