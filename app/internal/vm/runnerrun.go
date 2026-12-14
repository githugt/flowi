// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

// How a step of the list stands during and after a run.
const (
	ResultWaiting = ""        // not reached yet
	ResultRunning = "running" //
	ResultPassed  = "passed"
	ResultFailed  = "failed"
	ResultSkipped = "skipped" // left out, or not reached because an earlier step failed
)

// RunnerStepResult is how one step got on, over every time round when the run repeats the list.
type RunnerStepResult struct {
	State   string
	Passed  int // times it passed
	Failed  int // times it failed
	Millis  int64
	Since   time.Time // when the call in flight started; set while State is running
	Method  string    // what it sent, with the address without its query; "" when it sent nothing
	URL     string
	HTTP    int    // the response's status of the last call; 0 when none came back
	Problem string // why the first failure failed, in a sentence
	Code    string // the diagnostic code behind Problem
	Lane    string // which time round that failure was: "[2]" for the third; "" when the list ran once
}

// RunnerResult is how a run of the list went.
type RunnerResult struct {
	Steps    map[string]*RunnerStepResult // by the step's id in the flow
	Status   string                       // the run's: passed, failed, error, cancelled or aborted; "" while it goes
	Duration time.Duration
	// Problem is what stopped the run when no step is to blame (the flow did not validate, an output could not be worked out).
	Problem string
}

// FoldRun reads the events of a run until it ends and says how each of the steps (by id in the flow) got on. progress is
// called, on the caller's goroutine, each time a step starts or ends, with the result so far; it must copy what it keeps.
func FoldRun(running Running, nodes []string, progress func(*RunnerResult)) RunnerResult {
	res := RunnerResult{Steps: make(map[string]*RunnerStepResult, len(nodes))}
	for _, n := range nodes {
		res.Steps[n] = &RunnerStepResult{}
	}
	notify := func() {
		if progress != nil {
			progress(&res)
		}
	}
	for e := range running.Events() {
		switch ev := e.(type) {
		case engine.NodeStarted:
			if st, ok := res.Steps[ev.Node]; ok {
				st.State, st.Since = ResultRunning, time.Now()
				notify()
			}
		case engine.RecordCaptured:
			if st, ok := res.Steps[ev.Node]; ok {
				st.Method, st.URL, st.HTTP = ev.Record.Request.Method, withoutQuery(ev.Record.Request.URL), ev.Record.Status
			}
		case engine.NodeFinished:
			if st, ok := res.Steps[ev.Node]; ok {
				st.finish(ev)
				notify()
			}
		case engine.RunFinished:
			res.Duration = ev.Duration
		}
	}
	out := running.Wait()
	res.Status = string(out.Status)
	if !slices.ContainsFunc(nodes, func(n string) bool { return res.Steps[n].Failed > 0 }) && out.Status != engine.StatusPassed && out.Status != engine.StatusCancelled && out.Status != engine.StatusAborted {
		res.Problem = problemOf(out.Status, out.Diags)
	}
	for _, st := range res.Steps {
		if st.State == ResultRunning { // cancelled while it went
			st.State = ResultSkipped
		}
	}
	return res
}

// finish adds one time round of the step to its result.
func (st *RunnerStepResult) finish(ev engine.NodeFinished) {
	st.Millis += ev.Duration.Milliseconds()
	switch ev.Status {
	case engine.StatusPassed:
		st.Passed++
		// One failed time round is enough to call the step failed. Before: it stayed "running" when a later round passed.
		st.State = ResultPassed
		if st.Failed > 0 {
			st.State = ResultFailed
		}
	case engine.StatusFailed, engine.StatusError:
		st.Failed++
		st.State = ResultFailed
		if st.Problem == "" {
			st.Problem, st.Code = stepProblem(ev, st.HTTP)
			st.Lane = ev.Lane
		}
	default: // skipped or cancelled
		switch {
		case st.Failed > 0:
			st.State = ResultFailed
		case st.Passed > 0:
			st.State = ResultPassed
		default:
			st.State = ResultSkipped
		}
	}
}
