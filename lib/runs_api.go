// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/report"
)

// RunSummary is one saved run of a flow, as much as a history list and a
// comparison need: the report's header and each top-level node's outcome.
type RunSummary struct {
	File    string // the report file
	ID      string
	Env     string
	Trigger string // what started the run, "" for a report that does not say
	// Partial says only some of the steps ran or some were left out for this run; Purpose says the run was made for
	// something else (engine.Purpose*). Neither is a run of the flow itself: see Counted.
	Partial bool
	Purpose string
	Status  string
	// Note says what did not pass, for a run of a notebook (Notebooks.Runs); "" for a flow's run.
	Note     string
	Seed     uint64
	Started  time.Time
	Duration time.Duration
	Nodes    []RunNodeSummary
	// Owed counts what the run made and did not remove. The report is the only record of it: deleting the run
	// makes the resource ledger forget it.
	Owed int
}

// Counted says the run is a run of the flow itself: not a part of it, a debug segment, a matrix cell or an access or
// drift check. Only those count for the trend, the last run that passed and the run count.
func (s RunSummary) Counted() bool { return !s.Partial && s.Purpose == "" }

// RunNodeSummary is a top-level node's outcome in a saved run.
type RunNodeSummary struct {
	ID       string
	Name     string
	Type     string
	Status   string
	Duration time.Duration
}

// maxFlowRuns bounds Runs.List when the caller gives no limit.
const maxFlowRuns = 50

// List lists the saved runs of flow t, newest first, at most limit of
// them (0: 50). Reports are a cache the engine wrote and nobody edits, so a
// file that cannot be read or parsed is left out rather than failing the list.
func (fa Runs) List(t FlowTarget, limit int) []RunSummary {
	w := fa.w

	if limit <= 0 {
		limit = maxFlowRuns
	}
	dir := filepath.Join(w.Collections().DataDir(t.Collection), "runs", string(t.Flow))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) { // a flow that never ran has no folder, and that is not worth a word
			// Before: any error returned an empty list, so a folder that could not be read looked like a flow that
			// never ran.
			slog.Warn("the saved runs of a flow could not be listed", "Event", "RunsListFailed", "Dir", dir, "Error", err)
		}
		return nil
	}
	// Run ids are time-ordered, so the names sort oldest first.
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	slices.Reverse(names)
	var out []RunSummary
	for _, name := range names {
		if len(out) == limit {
			break
		}
		if s, ok := readRunSummary(filepath.Join(dir, name)); ok {
			out = append(out, s)
		}
	}
	return out
}

func readRunSummary(file string) (RunSummary, bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		slog.Warn("a saved run could not be read and is left out", "Event", "RunReadFailed", "File", file, "Error", err)
		return RunSummary{}, false
	}
	var raw struct {
		ID         string    `json:"id"`
		Env        string    `json:"env"`
		Trigger    string    `json:"trigger"`
		Partial    bool      `json:"partial"`
		Purpose    string    `json:"purpose"`
		Status     string    `json:"status"`
		Note       string    `json:"note"`
		Seed       uint64    `json:"seed"`
		Started    time.Time `json:"started"`
		DurationMS int64     `json:"duration_ms"`
		Nodes      []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Type       string `json:"type"`
			Status     string `json:"status"`
			DurationMS int64  `json:"duration_ms"`
		} `json:"nodes"`
		Resources []struct {
			State string `json:"state"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(data, &raw); err != nil || raw.ID == "" {
		slog.Warn("a saved run is not a run report and is left out", "Event", "RunParseFailed", "File", file, "Error", err)
		return RunSummary{}, false
	}
	s := RunSummary{File: file, ID: raw.ID, Env: raw.Env, Trigger: raw.Trigger, Partial: raw.Partial, Purpose: raw.Purpose, Status: raw.Status, Note: raw.Note, Seed: raw.Seed, Started: raw.Started,
		Duration: time.Duration(raw.DurationMS) * time.Millisecond}
	for _, n := range raw.Nodes {
		s.Nodes = append(s.Nodes, RunNodeSummary{ID: n.ID, Name: n.Name, Type: n.Type, Status: n.Status,
			Duration: time.Duration(n.DurationMS) * time.Millisecond})
	}
	for _, r := range raw.Resources {
		if r.State != report.ResourceCleaned {
			s.Owed++
		}
	}
	return s, true
}

// RunDetail is what a saved run held at each top-level node, and the
// variables the flow ended with, for comparing two runs in depth.
type RunDetail struct {
	ID      string
	Outputs map[string]map[string]any // by node id
	Vars    map[string]any
	// Steps is what the run recorded at every step, steps inside batches, branches and conditions included, by step
	// id: for showing a saved run on the canvas. A step that ran more than once has its last instance's record.
	Steps map[string]RunStepDetail
	// Declared are the flow's declared outputs as the run ended, masked, in declared order: what the run produced.
	Declared []report.OutputValue
}

// RunStepDetail is what a saved run recorded at one step.
type RunStepDetail struct {
	Status  string
	Reason  string // why the step was skipped on purpose, when the person chose it
	Outputs map[string]any
	Checks  []report.Check
	// Problems are the diagnostics the step raised, one line each.
	Problems []string
	// Sent is the request the step's last attempt made, as "METHOD url" (masked, as the report keeps it); "" for a step
	// that sent nothing.
	Sent string
	// Request is what the step sent besides its address: the headers and body, masked and with credential values
	// redacted. Nil for a step that sent nothing and for a run saved before reports kept them.
	Request *report.SentRequest
	// Vars are the flow's variables as the step left them, masked; nil for a step that is not top level, was skipped,
	// or belongs to a run saved before reports kept them (HasVars is then false).
	Vars    map[string]any
	HasVars bool
	// Outcomes are the names of the outcomes the step ended with, in list order.
	Outcomes []string
}

// Detail reads the saved run id of flow t. The id is a report's file
// name without ".json": letters and digits only, so it cannot name a file
// outside the flow's runs folder.
func (fa Runs) Detail(t FlowTarget, id string) (RunDetail, error) {
	w := fa.w

	if id == "" || strings.IndexFunc(id, func(r rune) bool { return !isIDRune(r) }) >= 0 {
		return RunDetail{}, fmt.Errorf("%q is not a run id", id)
	}
	file := filepath.Join(w.Collections().DataDir(t.Collection), "runs", string(t.Flow), id+".json")
	data, err := os.ReadFile(file)
	if err != nil {
		return RunDetail{}, fmt.Errorf("reading run %s: %w", id, err)
	}
	var raw report.Run
	if err := json.Unmarshal(data, &raw); err != nil {
		return RunDetail{}, fmt.Errorf("reading run %s: %w", id, err)
	}
	out := RunDetail{ID: raw.ID, Outputs: map[string]map[string]any{}, Vars: raw.Vars, Steps: map[string]RunStepDetail{}, Declared: raw.Outputs}
	for _, n := range raw.Nodes {
		out.Outputs[n.ID] = n.Outputs
	}
	var walk func(nodes []report.Node)
	walk = func(nodes []report.Node) {
		for _, n := range nodes {
			d := RunStepDetail{Status: n.Status, Reason: n.Reason, Outputs: n.Outputs, Checks: n.Checks, Sent: sentLine(n.Attempts),
				Request: n.Request, Vars: n.Vars, HasVars: n.Vars != nil, Outcomes: n.Outcomes}
			for _, dg := range n.Diagnostics {
				d.Problems = append(d.Problems, dg.Message)
			}
			out.Steps[n.ID] = d
			for _, lane := range n.Lanes {
				walk(lane.Nodes)
			}
		}
	}
	walk(raw.Nodes)
	return out, nil
}

// sentLine words the last attempt of a request: "GET https://host/path?q=1"; "" when there was none.
func sentLine(attempts []report.Attempt) string {
	if len(attempts) == 0 {
		return ""
	}
	last := attempts[len(attempts)-1]
	return strings.TrimSpace(last.Method + " " + last.URL)
}

// RunStep is one step of a saved run, with every instance of it folded in (a step inside a batch ran once for each
// round): the worst status, how many times it ran, and when it ran on the run's clock.
type RunStep struct {
	ID        string
	Status    string
	Instances int
	// Start and End bracket every instance: the first start and the last finish, counted from the start of the run.
	Start, End time.Duration
	// Code is the HTTP status of the last attempt of the last instance, 0 for a step that sent nothing.
	Code int
}

// RunSteps is what a saved run did at each step, in the order the steps first ran.
type RunSteps struct {
	ID     string
	Status string
	Steps  []RunStep
}

// Steps reads the saved run id of flow t step by step, steps inside batches, branches and conditions included,
// for showing the run as a list or a timeline. The id is checked as Runs.Detail checks it.
func (fa Runs) Steps(t FlowTarget, id string) (RunSteps, error) {
	w := fa.w

	if id == "" || strings.IndexFunc(id, func(r rune) bool { return !isIDRune(r) }) >= 0 {
		return RunSteps{}, fmt.Errorf("%q is not a run id", id)
	}
	file := filepath.Join(w.Collections().DataDir(t.Collection), "runs", string(t.Flow), id+".json")
	data, err := os.ReadFile(file)
	if err != nil {
		return RunSteps{}, fmt.Errorf("reading run %s: %w", id, err)
	}
	var raw savedRun
	if err := json.Unmarshal(data, &raw); err != nil {
		return RunSteps{}, fmt.Errorf("reading run %s: %w", id, err)
	}
	out := RunSteps{ID: raw.ID, Status: raw.Status}
	at := map[string]int{}
	var walk func(nodes []savedNode)
	walk = func(nodes []savedNode) {
		for _, n := range nodes {
			i, seen := at[n.ID]
			if !seen {
				i = len(out.Steps)
				at[n.ID] = i
				out.Steps = append(out.Steps, RunStep{ID: n.ID})
			}
			out.Steps[i].fold(n, raw.Started)
			for _, lane := range n.Lanes {
				walk(lane.Nodes)
			}
		}
	}
	walk(raw.Nodes)
	return out, nil
}

// savedRun and savedNode are the parts of a report Runs.Steps reads; report.Run has no decoder of its own, since
// a report is written by the engine and read only here and by the tools that compare runs.
type savedRun struct {
	ID      string      `json:"id"`
	Status  string      `json:"status"`
	Started time.Time   `json:"started"`
	Nodes   []savedNode `json:"nodes"`
}

type savedNode struct {
	ID         string    `json:"id"`
	Status     string    `json:"status"`
	Started    time.Time `json:"started"`
	DurationMS int64     `json:"duration_ms"`
	Attempts   []struct {
		Status int `json:"status"`
	} `json:"attempts"`
	Lanes []struct {
		Nodes []savedNode `json:"nodes"`
	} `json:"lanes"`
}

// fold adds one instance of the step to s.
func (s *RunStep) fold(n savedNode, runStart time.Time) {
	s.Instances++
	if rank(n.Status) > rank(s.Status) {
		s.Status = n.Status
	}
	if k := len(n.Attempts); k > 0 {
		s.Code = n.Attempts[k-1].Status
	}
	if n.Started.IsZero() || runStart.IsZero() {
		return
	}
	start := max(n.Started.Sub(runStart), 0)
	end := start + time.Duration(n.DurationMS)*time.Millisecond
	if s.Instances == 1 || start < s.Start {
		s.Start = start
	}
	s.End = max(s.End, end)
}

// rank orders statuses by how much a person needs to see them: the worst instance names the step.
func rank(status string) int {
	switch status {
	case "failed", "error":
		return 5
	case "aborted":
		return 4
	case "cancelled":
		return 3
	case "passed":
		return 2
	case "":
		return 0
	}
	return 1
}

// Delete deletes the saved run id of flow t. The id is checked as Runs.Detail checks it. A run that is
// already gone is not an error: the list the person clicked in may be a moment old.
func (fa Runs) Delete(t FlowTarget, id string) error {
	w := fa.w

	if id == "" || strings.IndexFunc(id, func(r rune) bool { return !isIDRune(r) }) >= 0 {
		return fmt.Errorf("%q is not a run id", id)
	}
	file := filepath.Join(w.Collections().DataDir(t.Collection), "runs", string(t.Flow), id+".json")
	if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("deleting run %s: %w", id, err)
	}
	return nil
}

// Clear deletes every saved run of flow t, the ones Runs.List leaves out as unreadable too, and says how many
// files it removed. Other files in the folder are left alone.
func (fa Runs) Clear(t FlowTarget) (int, error) {
	w := fa.w

	dir := filepath.Join(w.Collections().DataDir(t.Collection), "runs", string(t.Flow))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("reading the runs of %s: %w", t.Flow, err)
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !os.IsNotExist(err) {
			return removed, fmt.Errorf("deleting run %s: %w", strings.TrimSuffix(e.Name(), ".json"), err)
		}
		removed++
	}
	return removed, nil
}

func isIDRune(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}
