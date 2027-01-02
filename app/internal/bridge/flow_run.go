// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/app/internal/vm"
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// RunView is how the last run of a flow went, as the canvas and the header show it.
type RunView struct {
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
	Summary string `json:"summary,omitempty"` // "passed · seed 7 · report file"
	// RunID is the saved report of the run that last finished, "" before one has: the run inspector reads it.
	RunID string `json:"runId,omitempty"`
	// Seed is the last run's seed as text, so a copied `flowi run` command can repeat its generated values.
	Seed     string            `json:"seed,omitempty"`
	Statuses map[string]string `json:"statuses"` // by step id
	// Failed says a step failed, errored or was aborted (vm.IsFailedStatus); FailedSteps names them, by step id.
	Failed      bool              `json:"failed"`
	FailedSteps []string          `json:"failedSteps"`
	Results     map[string]string `json:"results"`  // by step id: "passed · 120ms"
	Timeline    []TimelineBar     `json:"timeline"` // the steps on the run's clock, by start
	// Through lists the steps the run skipped on purpose (by you, in the flow, or by their when): the run goes on past
	// them, so the canvas lights the arrows into and out of them. A step that never started is not in it.
	Through []string `json:"through"`
}

// VarsView is what the flow does with variables and secrets.
type VarsView struct {
	Set     []string `json:"set"`
	Secrets []string `json:"secrets"`
	Unset   []string `json:"unset"`
	// Values are the variables as the last run ended, masked and shortened to one line each;
	// empty before a run.
	Values []VarValue `json:"values"`
	// Uses says which steps write and read each variable, by name.
	Uses []VarUse `json:"uses"`
}

// VarUse is the steps that write and read one variable, by step id.
type VarUse struct {
	Name    string   `json:"name"`
	Writers []string `json:"writers"`
	Readers []string `json:"readers"`
}

// varUsesOf lists the steps that write and read each variable, by name.
func varUsesOf(f vm.FlowVars) []VarUse {
	names := map[string]bool{}
	for n := range f.Writers {
		names[n] = true
	}
	for n := range f.Readers {
		names[n] = true
	}
	out := []VarUse{}
	for _, n := range slices.Sorted(maps.Keys(names)) {
		out = append(out, VarUse{Name: n, Writers: nonNil(f.Writers[n]), Readers: nonNil(f.Readers[n])})
	}
	return out
}

// VarValue is one variable and what it held when the run ended.
type VarValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// varValueWidth bounds a value shown in the variables bar.
const varValueWidth = 120

func varValuesOf(vars map[string]any) []VarValue {
	out := []VarValue{}
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		out = append(out, VarValue{Name: name, Value: oneLine(vars[name], varValueWidth)})
	}
	return out
}

// oneLine shows a value as text on one line, cut to width runes.
func oneLine(v any, width int) string {
	text, ok := v.(string)
	if !ok {
		data, err := json.Marshal(v)
		if err != nil {
			text = fmt.Sprint(v)
		} else {
			text = string(data)
		}
	}
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > width {
		return string(r[:width-1]) + "…"
	}
	return text
}

// PartView is one block of a step's input or output.
type PartView struct {
	Heading   string   `json:"heading"`
	Kind      string   `json:"kind"` // lines, table, code
	Lines     []string `json:"lines,omitempty"`
	Rows      []Pair   `json:"rows,omitempty"`
	Code      string   `json:"code,omitempty"`
	Lang      string   `json:"lang,omitempty"`
	Collapsed bool     `json:"collapsed,omitempty"`
}

// TestView is one check of a step.
type TestView struct {
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
	Passed bool   `json:"passed"`
}

// NodeData is what the last run did at a step: the Data tab.
type NodeData struct {
	Step      string     `json:"step"`
	Status    string     `json:"status"`
	Failed    bool       `json:"failed"` // vm.IsFailedStatus(Status)
	Instances int        `json:"instances"`
	Duration  string     `json:"duration"`
	Input     []PartView `json:"input"`
	Output    []PartView `json:"output"`
	Tests     []TestView `json:"tests"`
	Diags     []string   `json:"diags"`
	// Conformance is what the response check (validate_responses) said, shown apart from the other problems.
	Conformance []vm.ConformanceFinding `json:"conformance"`
	// Kind tells the dock which tabs to offer: "request" (Input, Output, Checks), "messages"
	// (Messages, Checks) or "step" (Output).
	Kind     string        `json:"kind"`
	Size     string        `json:"size,omitempty"` // how big the response (or the messages) were
	Messages []StepMessage `json:"messages"`
	// Table holds the rows of a dataset step, so the Output tab shows a table as the request's response pane does.
	Table *TableView `json:"table,omitempty"`
	// Head is the headline of the Data tab, Takes and Gives the values the step took from others and passed on.
	Head  HeadView    `json:"head"`
	Takes []ValueView `json:"takes"`
	Gives []ValueView `json:"gives"`
}

// HeadView is how a step's call ended, in big: see vm.Headline.
type HeadView struct {
	Code   string          `json:"code"`
	Text   string          `json:"text"`
	Bad    bool            `json:"bad"`
	Reason string          `json:"reason"`
	Phases []StepPhaseView `json:"phases"`
	After  string          `json:"after"` // for a skipped step: the failed step that stopped the run before it
}

// StepPhaseView is a part of the time a call took.
type StepPhaseView struct {
	Name string `json:"name"` // connect, waiting or download
	Ms   int64  `json:"ms"`
}

// ValueView is one value a step took from another, or passed on to one.
type ValueView struct {
	Name  string `json:"name"`
	Step  string `json:"step"` // where it came from, or who uses it
	Value string `json:"value"`
	Known bool   `json:"known"` // the last run made the value
}

// StepMessage is one message of a message request in a step, with the way it went.
type StepMessage struct {
	Direction string `json:"direction"` // sent or received
	Text      string `json:"text"`
	Lang      string `json:"lang,omitempty"`
	// The fields below are what the message feed shows, the same as a request's own messages.
	At   string `json:"at"`
	Body string `json:"body"`
	Key  string `json:"key,omitempty"`
	Kind string `json:"kind,omitempty"`
	Type string `json:"type,omitempty"`
}

// HistoryRow is a saved run in the Runs tab.
type HistoryRow struct {
	Label  string `json:"label"`
	Status string `json:"status"`
	Failed bool   `json:"failed"` // vm.IsFailedStatus(Status)
	// Unsettled says the run neither passed nor failed: vm.IsUnsettledStatus(Status).
	Unsettled bool   `json:"unsettled"`
	ID        string `json:"id"`
	// Counted says the run is a run of the flow itself, not a part of it or a check: only those can be the last green
	// run a failed one is compared with.
	Counted bool `json:"counted"`
	// Uncounted says why a run that is not Counted is not, as a sentence.
	Uncounted string `json:"uncounted,omitempty"`
	// The rest is what the Runs tab draws of the run: see vm.RunRow.
	Day        string `json:"day"`
	Clock      string `json:"clock"`
	Took       string `json:"took"`
	Ms         int64  `json:"ms"`
	Env        string `json:"env"`
	Source     string `json:"source"` // you, schedule or other
	Who        string `json:"who"`
	Note       string `json:"note"`
	Short      string `json:"short"` // the time to the minute: "15:30"
	Title      string `json:"title"` // "15:30: passed in 1.9 s, started by you"
	FailedStep string `json:"failedStep"`
	At         int    `json:"at"`
	Of         int    `json:"of"`
	// Owed counts what the run made and did not remove, which clearing it would make the Ledger forget.
	Owed int `json:"owed,omitempty"`
}

// RunOverviewView is what the latest runs of the flow add up to.
type RunOverviewView struct {
	Passed   int    `json:"passed"`
	Total    int    `json:"total"`
	Median   string `json:"median"`
	MedianMs int64  `json:"medianMs"`
	Flaky    bool   `json:"flaky"`
}

// RunFailingView is why the newest run failed; Step is "" when it did not.
type RunFailingView struct {
	RunID      string `json:"runId"`
	Step       string `json:"step"`
	Name       string `json:"name"`
	At         int    `json:"at"`
	Of         int    `json:"of"`
	Reason     string `json:"reason"`
	Change     string `json:"change"`
	Latest     int    `json:"latest"`     // index into the runs
	LastPassed int    `json:"lastPassed"` // index into the runs, -1 for none
}

// TimelineStepView is one step of a saved run on its clock; a line with Gap set stands for that many steps left out.
type TimelineStepView struct {
	Gap    int     `json:"gap"`
	Name   string  `json:"name"`
	Status string  `json:"status"`
	Took   string  `json:"took"`
	Left   float64 `json:"left"`
	Width  float64 `json:"width"`
	Failed bool    `json:"failed"`
	NotRun bool    `json:"notRun"`
}

// SavedTimelineView is a saved run's steps: all of them, and for a long flow the few that matter.
type SavedTimelineView struct {
	Steps []TimelineStepView `json:"steps"`
	Short []TimelineStepView `json:"short"`
}

// DiffView is one step in the comparison of a saved run with the newest.
type DiffView struct {
	Step    string `json:"step"`
	Name    string `json:"name"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Gap     string `json:"gap"`
	Changed bool   `json:"changed"`
}

// FlowRunEvent is published as the "flowrun" event while a flow runs.
type FlowRunEvent struct {
	Node string  `json:"node"`
	Run  RunView `json:"run"`
}

// RunBarView is one saved run, of the flow or of a step, as a bar.
type RunBarView struct {
	Status string `json:"status"`
	Failed bool   `json:"failed"` // vm.IsFailedStatus(Status)
	Ms     int64  `json:"ms"`
	Took   string `json:"took"`
}

// HistoryEvent is published as the "flowhistory" event when the saved runs load.
type HistoryEvent struct {
	Node string       `json:"node"`
	Runs []HistoryRow `json:"runs"`
	// Trend is the latest runs as one line ("✓✓✗✓ · flaky · median 1.2 s"), and SlowNote names a step that ran much
	// longer than usual in the latest run; both are "" when there is nothing to say.
	Trend    string `json:"trend"`
	SlowNote string `json:"slowNote"`
	// Bars are the latest runs of the flow and Steps those of each step by its id, both oldest first.
	Bars     []RunBarView            `json:"bars"`
	Steps    map[string][]RunBarView `json:"steps"`
	Overview RunOverviewView         `json:"overview"`
	Failing  RunFailingView          `json:"failing"`
}

// Run runs the saved flow in the selected environment. inputs override the
// flow's defaults.
func (s *FlowService) Run(node string, inputs map[string]string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.run.Run(s.app.workspace.SelectedEnv(), inputs)
		return nil
	})
}

// Preflight says what a run now would need that the selected environment does not have: one plain line each, none
// when the run is ready or no environment is selected. It reads the files, so it runs off the actor.
func (s *FlowService) Preflight(node string) ([]string, error) {
	var target flowi.FlowTarget
	var draft model.Flow
	if err := s.edit(node, func(o *openFlow) error { target, draft = o.doc.Target(), o.doc.Draft(); return nil }); err != nil {
		return nil, err
	}
	env := s.app.workspace.SelectedEnv()
	needs, err := s.app.backend.PreflightFlow(target, env, &draft)
	if err != nil {
		return nil, err
	}
	return append([]string{}, vm.PreflightLines(env, needs)...), nil
}

// Writes says which steps of the flow change data, one plain line each, none when it only reads. The window asks
// before a run in a protected environment, and shows these lines in the question.
func (s *FlowService) Writes(node string) ([]string, error) {
	var target flowi.FlowTarget
	var draft model.Flow
	if err := s.edit(node, func(o *openFlow) error { target, draft = o.doc.Target(), o.doc.Draft(); return nil }); err != nil {
		return nil, err
	}
	writes, err := s.app.backend.FlowWrites(target, &draft)
	if err != nil {
		return nil, err
	}
	return append([]string{}, vm.WriteLines(writes)...), nil
}

// RunPart runs part of the flow around the selected step: scope is only,
// until or from.
func (s *FlowService) RunPart(node, scope string, inputs map[string]string) error {
	return s.edit(node, func(o *openFlow) error {
		sc, ok := map[string]vm.RunScope{"only": vm.ScopeOnly, "until": vm.ScopeUntil, "from": vm.ScopeFrom}[scope]
		if !ok {
			return fmt.Errorf("unknown scope %q", scope)
		}
		if !o.run.RunPart(s.app.workspace.SelectedEnv(), inputs, o.selected, sc) {
			return fmt.Errorf("select a step to run")
		}
		return nil
	})
}

// PartInputView is a variable a part run reads from the last run, offered for a change before the run.
type PartInputView struct {
	Name    string   `json:"name"`
	Value   string   `json:"value"`  // what the last run ended with, on one line; "" for a masked one
	Masked  bool     `json:"masked"` // the last run's value held a secret, which a run does not keep
	Readers []string `json:"readers"`
}

// PartInputs lists the variables a run from (or only, or until) step would read from the last run and could be given
// another value: the inputs of "edit and re-run from here". None when the flow has not run in this window.
func (s *FlowService) PartInputs(node, step, scope string) ([]PartInputView, error) {
	out := []PartInputView{}
	if err := s.loadSavedSeed(node); err != nil {
		return out, err
	}
	err := s.edit(node, func(o *openFlow) error {
		sc, ok := map[string]vm.RunScope{"only": vm.ScopeOnly, "until": vm.ScopeUntil, "from": vm.ScopeFrom}[scope]
		if !ok {
			return fmt.Errorf("unknown scope %q", scope)
		}
		for _, in := range o.run.PartInputs(step, sc) {
			out = append(out, PartInputView{Name: in.Name, Value: in.Value, Masked: in.Masked, Readers: nonNil(in.Readers)})
		}
		return nil
	})
	return out, err
}

// RunPartEdited is RunPart around step with variables changed first: edits maps a name to the text it holds for this
// run. The run is kept as a part of the flow, so it never counts as a green run.
func (s *FlowService) RunPartEdited(node, step, scope string, inputs, edits map[string]string) error {
	return s.edit(node, func(o *openFlow) error {
		sc, ok := map[string]vm.RunScope{"only": vm.ScopeOnly, "until": vm.ScopeUntil, "from": vm.ScopeFrom}[scope]
		if !ok {
			return fmt.Errorf("unknown scope %q", scope)
		}
		if !o.run.RunPartEdited(s.app.workspace.SelectedEnv(), inputs, step, sc, edits) {
			return fmt.Errorf("no step %q to run", step)
		}
		return nil
	})
}

// loadSavedSeed has the flow's latest saved run read off the actor (the view-model keeps it), so the part-run questions
// below answer from memory. Before: each read up to 50 run reports from disk on the actor.
func (s *FlowService) loadSavedSeed(node string) error {
	w := s.app.watch()
	ch := make(chan struct{}, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.run.LoadSavedSeed(func() { ch <- struct{}{} })
		return nil
	}); err != nil {
		return err
	}
	_, err := await(w, ch)
	return err
}

// PartProblems says what a partial run around the selected step would read that nothing has made yet: one plain
// sentence each, none when the run can go ahead as it is.
func (s *FlowService) PartProblems(node, scope string) ([]string, error) {
	var lines []string
	if err := s.loadSavedSeed(node); err != nil {
		return []string{}, err
	}
	err := s.edit(node, func(o *openFlow) error {
		sc, ok := map[string]vm.RunScope{"only": vm.ScopeOnly, "until": vm.ScopeUntil, "from": vm.ScopeFrom}[scope]
		if !ok {
			return fmt.Errorf("unknown scope %q", scope)
		}
		lines = o.run.PartProblems(o.selected, sc)
		return nil
	})
	return append([]string{}, lines...), err
}

// PartSeedNote says when a part run around the selected step reads the results of the flow's latest saved run,
// because this window has none ("The steps left out use the results of the saved run at 14:03."); "" when it does not.
func (s *FlowService) PartSeedNote(node, scope string) (string, error) {
	var note string
	if err := s.loadSavedSeed(node); err != nil {
		return "", err
	}
	err := s.edit(node, func(o *openFlow) error {
		sc, ok := map[string]vm.RunScope{"only": vm.ScopeOnly, "until": vm.ScopeUntil, "from": vm.ScopeFrom}[scope]
		if !ok {
			return fmt.Errorf("unknown scope %q", scope)
		}
		note = o.run.PartSeedNote(o.selected, sc)
		return nil
	})
	return note, err
}

// Cancel stops a run in progress.
func (s *FlowService) Cancel(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.run.Cancel(); return nil })
}

// ClearResults forgets the last run's statuses and data.
func (s *FlowService) ClearResults(node string) {
	_ = s.edit(node, func(o *openFlow) error {
		if !o.run.Running() {
			o.run.ClearResults()
		}
		return nil
	})
}

// NodeData is what the last run did at a step; format is json, text or raw.
func (s *FlowService) NodeData(node, step, format string) (NodeData, error) {
	var data NodeData
	err := s.edit(node, func(o *openFlow) error {
		n, ok := o.doc.Node(step)
		if !ok {
			return fmt.Errorf("no step %q", step)
		}
		d, ran := o.run.Detail(step)
		if edited := o.run.Changed(step) && !o.run.Running(); !ran || edited {
			data = NodeData{Step: step, Input: []PartView{}, Output: []PartView{}, Tests: []TestView{}, Diags: []string{}, Conformance: []vm.ConformanceFinding{}, Messages: []StepMessage{}, Head: HeadView{Phases: []StepPhaseView{}}}
			if ran && edited {
				data.Head.Reason = "This step was edited after it last ran. Run it to see how it goes."
			}
			data.Takes, data.Gives = stepValuesOf(o, step)
			return nil
		}
		f := map[string]vm.ViewFormat{"json": vm.ViewJSON, "text": vm.ViewText, "raw": vm.ViewRaw}[format]
		data = NodeData{
			Step: step, Status: d.Status, Failed: vm.IsFailedStatus(d.Status), Instances: d.Instances, Duration: d.Duration.Round(time.Millisecond).String(),
			Input: partsOf(vm.InputParts(n, d)), Output: partsOf(vm.OutputParts(n, d, f)),
			Tests: testsOf(vm.TestRows(n, d)), Diags: append([]string{}, d.Diags...), Conformance: append([]vm.ConformanceFinding{}, d.Conformance...),
			Kind: dataKind(d), Size: vm.RecordSize(d), Messages: stepMessagesOf(vm.MessageRows(d), d), Table: stepTable(d),
			Head: headViewOf(vm.HeadlineOf(n, d)),
		}
		if d.Status == "skipped" {
			data.Head.Reason = d.Reason
			if d.Reason == "" {
				data.Head.After = vm.StoppedBy(o.doc.Draft().Nodes, step, o.run.Detail)
			}
		}
		data.Takes, data.Gives = stepValuesOf(o, step)
		return nil
	})
	return data, err
}

// LoadHistory reads the saved runs; the "flowhistory" event delivers them.
func (s *FlowService) LoadHistory(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.history.Load(); return nil })
}

// DeleteRun deletes the saved run id of the flow. The Runs tab gets the new list.
func (s *FlowService) DeleteRun(node, id string) error {
	w := s.app.watch()
	done := make(chan error, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.history.Delete(id, func(err error) { done <- err })
		return nil
	}); err != nil {
		return err
	}
	return awaitErr(w, done)
}

// ClearRuns deletes every saved run of the flow and says how many there were. The Runs tab gets the empty list.
func (s *FlowService) ClearRuns(node string) (int, error) {
	type result struct {
		n   int
		err error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.history.Clear(func(n int, err error) { done <- result{n, err} })
		return nil
	}); err != nil {
		return 0, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return 0, werr
	}
	return r.n, r.err
}

// CompareRuns compares saved run from with saved run to (indexes, newest
// first): the status and time of each top-level step.
func (s *FlowService) CompareRuns(node string, from, to int) []DiffView {
	out := []DiffView{}
	_ = s.edit(node, func(o *openFlow) error {
		for _, r := range o.history.Between(from, to) {
			out = append(out, DiffView{Step: r.Node, Name: r.Name, Before: r.Before, After: r.After, Gap: r.DurationGap, Changed: r.Changed})
		}
		return nil
	})
	return out
}

// BodyLineView is one line of a step's outputs in a comparison.
type BodyLineView struct {
	Kind string `json:"kind"` // same, add (only in the later run) or del (only in the earlier)
	Text string `json:"text"`
}

// VarChangeView is a variable that ended differently in two runs.
type VarChangeView struct {
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
	// Had says which runs had the variable at all.
	HadBefore bool `json:"hadBefore"`
	HadAfter  bool `json:"hadAfter"`
}

// RunComparisonView is what two runs output at each step, line by line, and
// which variables ended differently.
type RunComparisonView struct {
	Steps map[string][]BodyLineView `json:"steps"` // only steps whose outputs differ
	Vars  []VarChangeView           `json:"vars"`
}

// CompareRunDetail reads two saved runs and compares what each step output
// and the variables the flow ended with. The earlier run is from.
func (s *FlowService) CompareRunDetail(node string, from, to int) (RunComparisonView, error) {
	type result struct {
		v   RunComparisonView
		err error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	if err := s.edit(node, func(o *openFlow) error {
		o.history.CompareInDepth(from, to, func(c vm.RunComparison, err error) { done <- result{runComparisonViewOf(c), err} })
		return nil
	}); err != nil {
		return RunComparisonView{}, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return RunComparisonView{}, werr
	}
	return r.v, r.err
}

func runComparisonViewOf(c vm.RunComparison) RunComparisonView {
	out := RunComparisonView{Steps: map[string][]BodyLineView{}, Vars: []VarChangeView{}}
	for id, lines := range c.Nodes {
		for _, l := range lines {
			out.Steps[id] = append(out.Steps[id], BodyLineView{Kind: l.Kind, Text: l.Text})
		}
	}
	for _, v := range c.Vars {
		out.Vars = append(out.Vars, VarChangeView{Name: v.Name, Before: v.Before, After: v.After, HadBefore: v.HadBefore, HadAfter: v.HadAfter})
	}
	return out
}

// runViewOf builds the RunView; call it on the actor.
func runViewOf(o *openFlow) RunView {
	v := RunView{Running: o.run.Running(), Error: o.run.Err(), Statuses: map[string]string{}, FailedSteps: []string{}, Results: map[string]string{}, Through: []string{}}
	v.Timeline = timelineOf(o.doc.NodeIDs(), o.run.Detail, o.run.Began(), time.Now())
	for _, id := range o.doc.NodeIDs() {
		d, ok := o.run.Detail(id)
		if !ok || d.Status == "" {
			continue
		}
		if o.run.Changed(id) && !v.Running {
			v.Results[id] = editedResult
			continue
		}
		v.Statuses[id] = d.Status
		v.Results[id] = resultLine(d)
		if d.Status == "skipped" && d.Reason != "" {
			v.Through = append(v.Through, id)
		}
	}
	v.FailedSteps = vm.FailedSteps(v.Statuses)
	v.Failed = len(v.FailedSteps) > 0
	r := o.run.Result()
	if r.RunID != "" && !v.Running {
		v.RunID = r.RunID
	}
	if r.RunID != "" && v.Error == "" && !v.Running {
		v.Summary = runSummary(string(r.Status), r.Seed, v.Statuses, o.run.Warnings())
		if r.Seed != 0 {
			v.Seed = strconv.FormatUint(r.Seed, 10)
		}
	}
	return v
}

// editedResult is what a step says in place of a result that is no longer about it.
const editedResult = "edited since it ran"

// runSummary is the line after a run: how it ended, how many steps passed, failed or were left out, and the seed.
// Before: only "passed · seed 7", so a failed run did not say how much of it had failed.
func runSummary(status string, seed uint64, steps map[string]string, warnings int) string {
	var passed, failed, left int
	for _, st := range steps {
		switch st {
		case "passed":
			passed++
		case "failed", "error", "aborted":
			failed++
		case "skipped", "cancelled":
			left++
		}
	}
	var counts []string
	if passed > 0 {
		counts = append(counts, fmt.Sprintf("%d passed", passed))
	}
	if failed > 0 {
		counts = append(counts, fmt.Sprintf("%d failed", failed))
	}
	if left > 0 {
		counts = append(counts, fmt.Sprintf("%d not run", left))
	}
	// Before: a check set to warn passed with no sign, so a run with warnings looked the same as one without.
	if warnings > 0 {
		counts = append(counts, fmt.Sprintf("%d %s", warnings, map[bool]string{true: "warning", false: "warnings"}[warnings == 1]))
	}
	if len(counts) == 0 {
		return fmt.Sprintf("%s · seed %d", status, seed)
	}
	return fmt.Sprintf("%s · %s · seed %d", status, strings.Join(counts, ", "), seed)
}

func varsOf(o *openFlow) VarsView {
	f := vm.ScanFlow(o.doc.Draft())
	return VarsView{Set: nonNil(f.Set), Secrets: nonNil(f.Secrets), Unset: nonNil(f.Unset), Values: varValuesOf(o.run.Vars()), Uses: varUsesOf(f)}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func partsOf(parts []vm.Part) []PartView {
	out := make([]PartView, 0, len(parts))
	for _, p := range parts {
		pv := PartView{Heading: p.Heading, Lines: p.Lines, Rows: pairsOf(p.Rows), Code: p.Code, Lang: p.Lang, Collapsed: p.Collapsed}
		switch p.Kind {
		case vm.PartTable:
			pv.Kind = "table"
		case vm.PartCode:
			pv.Kind = "code"
		default:
			pv.Kind = "lines"
		}
		out = append(out, pv)
	}
	return out
}

func testsOf(rows []vm.TestRow) []TestView {
	out := make([]TestView, 0, len(rows))
	for _, r := range rows {
		out = append(out, TestView{Name: r.Name, Detail: r.Detail, Passed: r.Passed})
	}
	return out
}

func historyOf(h *vm.RunHistory) []HistoryRow {
	out := []HistoryRow{}
	now := time.Now()
	for i, r := range h.Runs() {
		row := h.Row(i, now)
		out = append(out, HistoryRow{Label: vm.RunLabel(r), Status: r.Status, Failed: vm.IsFailedStatus(r.Status), Unsettled: vm.IsUnsettledStatus(r.Status), ID: r.ID, Counted: r.Counted(), Uncounted: vm.UncountedNote(r),
			Day: row.Day, Clock: row.Clock, Took: row.Took, Ms: row.Ms, Env: r.Env, Source: row.Source, Who: row.Who, Note: row.Note, Short: row.Short, Title: row.Title, FailedStep: row.FailedStep, At: row.At, Of: row.Of, Owed: r.Owed})
	}
	return out
}

func runBarViews(bars []vm.RunBar) []RunBarView {
	out := []RunBarView{}
	for _, b := range bars {
		out = append(out, RunBarView{Status: b.Status, Failed: vm.IsFailedStatus(b.Status), Ms: b.Took.Milliseconds(), Took: vm.TookText(b.Took)})
	}
	return out
}

// historyEvent is what the saved runs of a flow say, as the window shows it.
func historyEvent(node string, h *vm.RunHistory) HistoryEvent {
	trend := vm.RunTrendOf(h.Runs())
	steps := map[string][]RunBarView{}
	for id, bars := range vm.StepBarsOf(h.Runs()) {
		steps[id] = runBarViews(bars)
	}
	return HistoryEvent{Node: node, Runs: historyOf(h), Trend: trend.Text(), SlowNote: trend.SlowNote(), Bars: runBarViews(vm.RunBarsOf(h.Runs())), Steps: steps,
		Overview: RunOverviewView(vm.RunOverviewOf(h.Runs())), Failing: failingViewOf(h.Failing())}
}

// dataKind says which tabs the output dock offers for a step.
func dataKind(d vm.NodeDetail) string {
	switch {
	case d.Record != nil && d.Record.HasMessages():
		return "messages"
	case d.Record != nil:
		return "request"
	}
	return "step"
}

// stepMessagesOf joins each message row to the feed fields of the same message in the record, so the output dock
// shows the same feed as the request's response pane. Before, the dock listed bare text with no time, type or search.
func stepMessagesOf(rows []vm.MessageRow, d vm.NodeDetail) []StepMessage {
	var feed []MessageView
	if d.Record != nil {
		feed = messagesOf(d.Record.Messages)
	}
	out := make([]StepMessage, 0, len(rows))
	for i, r := range rows {
		m := StepMessage{Direction: r.Direction, Text: r.Text, Lang: r.Lang, Body: r.Text}
		if i < len(feed) {
			f := feed[i]
			m.At, m.Body, m.Key, m.Kind, m.Type = f.At, f.Body, f.Key, f.Kind, f.Type
		}
		out = append(out, m)
	}
	return out
}

// stepTable is the dataset table of a step's record; nil for any other step.
// Before: a dataset step's rows showed in the dock as a block of JSON.
func stepTable(d vm.NodeDetail) *TableView {
	if d.Record == nil {
		return nil
	}
	return tableOf(d.Record)
}

func failingViewOf(f *vm.RunFailing) RunFailingView {
	if f == nil {
		return RunFailingView{LastPassed: -1}
	}
	return RunFailingView{RunID: f.RunID, Step: f.Step, Name: f.Name, At: f.At, Of: f.Of, Reason: f.Reason, Change: f.Change, Latest: f.Latest, LastPassed: f.LastPassed}
}

// historyOf is the saved runs of a flow: the open tab's, or for a flow that is not open (Home shows its runs too) a
// list of its own, without opening it. Call it on the actor.
func (s *FlowService) historyOf(node string) (*vm.RunHistory, error) {
	if o, ok := s.docs[node]; ok {
		return o.history, nil
	}
	n := s.app.workspace.Node(node)
	c, ok := s.app.workspace.Collection(n.Collection)
	if n.Kind != vm.NodeFlow || !ok {
		return nil, fmt.Errorf("%q is not a flow of a loaded collection", node)
	}
	for _, f := range c.Flows {
		if f.ID == n.Flow {
			return vm.NewRunHistory(s.app.backend, s.app.worker, vm.NewFlowDoc(s.app.backend, s.app.worker, c, f)), nil
		}
	}
	return nil, fmt.Errorf("flow of %q not found", node)
}

// RunTimelineOf reads the saved run id of the flow as the Runs tab draws it.
func (s *FlowService) RunTimelineOf(node, id string) (SavedTimelineView, error) {
	type result struct {
		v   vm.RunTimelineView
		err error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	var err error
	s.app.actor.Do(func() {
		var h *vm.RunHistory
		if h, err = s.historyOf(node); err == nil {
			h.Timeline(id, func(v vm.RunTimelineView, err error) { done <- result{v, err} })
		}
	})
	if err != nil {
		return SavedTimelineView{}, err
	}
	r, werr := await(w, done)
	if werr != nil {
		return SavedTimelineView{}, werr
	}
	if r.err != nil {
		return SavedTimelineView{}, r.err
	}
	out := SavedTimelineView{Steps: []TimelineStepView{}, Short: []TimelineStepView{}}
	for _, st := range r.v.Steps {
		out.Steps = append(out.Steps, timelineStepViewOf(0, st))
	}
	for _, l := range r.v.Short {
		out.Short = append(out.Short, timelineStepViewOf(l.Gap, l.Step))
	}
	return out, nil
}

func timelineStepViewOf(gap int, s vm.TimelineStep) TimelineStepView {
	return TimelineStepView{Gap: gap, Name: s.Name, Status: s.Status, Took: s.Took, Left: s.Left, Width: s.Width, Failed: s.Failed, NotRun: s.NotRun}
}

func headViewOf(h vm.Headline) HeadView {
	out := HeadView{Code: h.Code, Text: h.Text, Bad: h.Bad, Reason: h.Reason, Phases: []StepPhaseView{}}
	for _, p := range h.Phases {
		out.Phases = append(out.Phases, StepPhaseView{Name: p.Name, Ms: p.Took.Milliseconds()})
	}
	return out
}

// stepValuesOf are the values step took from other steps and passed on, with what the last run made them.
func stepValuesOf(o *openFlow, step string) (takes, gives []ValueView) {
	reads, readBy := usesOf(o.doc, o.run, step)
	value := func(use Use, other string) ValueView {
		v := ValueView{Name: use.Name, Step: other}
		if d, ran := o.run.Detail(use.From); ran {
			_, path, _ := strings.Cut(use.Name, ".")
			v.Value, v.Known = vm.OutputValue(d, path)
		}
		return v
	}
	takes, gives = []ValueView{}, []ValueView{}
	for _, u := range reads {
		takes = append(takes, value(u, u.From))
	}
	for _, u := range readBy {
		gives = append(gives, value(u, u.To))
	}
	return takes, gives
}
