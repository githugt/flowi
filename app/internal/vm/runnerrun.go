// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/diag"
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
	// Calls is every time the step ran, in the order they ended: one for each time round of the list (and each lane of a
	// loop inside it). Append-only, and its elements are never changed once added, so a copy of the slice header is a
	// snapshot.
	Calls []*RunnerCall
	// Outputs are what the step left the last time it passed, and Extracted the values it read from its responses: what
	// a run of only some steps stands on. Masked, as the run reports them.
	Outputs, Extracted map[string]any
}

// RunnerCall is one time the step ran: what it sent and what came back, for the window to drill into.
type RunnerCall struct {
	Lane   string // "[2]" for the third time round; "" when the list ran once
	Status engine.Status
	Millis int64
	// Reason says why it did not run, for a call that was skipped.
	Reason  string
	Tries   int
	Problem string // why it failed, in a sentence
	Code    string // the diagnostic code behind Problem
	Diags   diag.List
	Checks  []engine.CheckEval
	// Record is the request as sent and the response; nil when the step sent nothing, and for the calls past
	// MaxKeptRecords of a run, whose bodies are not kept so a very long run does not fill the memory.
	Record *engine.Record
}

// MaxKeptRecords is how many calls of one run keep their request and response for the window to show.
const MaxKeptRecords = 2000

// CallAt names a call: the step (by its id in the flow) and the place of the call in that step's Calls.
type CallAt struct {
	Node  string
	Index int
}

// RunnerResult is how a run of the list went.
type RunnerResult struct {
	Steps    map[string]*RunnerStepResult // by the step's id in the flow
	Status   string                       // the run's: passed, failed, error, cancelled or aborted; "" while it goes
	Duration time.Duration
	// Order is every call of every step in the order they ended: what happened, in sequence. Append-only like Calls.
	Order []CallAt
	// Problem is what stopped the run when no step is to blame (the flow did not validate, an output could not be worked out).
	Problem string
	// Held is the step a stepped run is waiting before, and HeldLane which time round that is; "" when it is not waiting.
	Held, HeldLane string
	// Vars are the flow's variables as the run ended, masked.
	Vars map[string]any
}

// FoldRun reads the events of a run until it ends and says how each of the steps (by id in the flow) got on. progress is
// called, on the caller's goroutine, each time a step starts or ends, with the result so far; it must copy what it keeps.
func FoldRun(running Running, nodes []string, progress func(*RunnerResult)) RunnerResult {
	res := RunnerResult{Steps: make(map[string]*RunnerStepResult, len(nodes))}
	for _, n := range nodes {
		res.Steps[n] = &RunnerStepResult{}
	}
	records := map[string]*engine.Record{} // by the path of the node instance, until it finishes
	kept := 0
	notify := func() {
		if progress != nil {
			progress(&res)
		}
	}
	for e := range running.Events() {
		switch ev := e.(type) {
		case engine.StepHeld:
			if _, ok := res.Steps[ev.Node]; ok {
				res.Held, res.HeldLane = ev.Node, roundOf(ev.Path)
				notify()
			}
		case engine.NodeStarted:
			if res.Held == ev.Node {
				res.Held, res.HeldLane = "", ""
			}
			if st, ok := res.Steps[ev.Node]; ok {
				st.State, st.Since = ResultRunning, time.Now()
				notify()
			}
		case engine.RecordCaptured:
			if st, ok := res.Steps[ev.Node]; ok {
				st.Method, st.URL, st.HTTP = ev.Record.Request.Method, withoutQuery(ev.Record.Request.URL), ev.Record.Status
				rec := ev.Record
				records[ev.Path] = &rec // a retry's record replaces the one before it
				if len(rec.Outputs) > 0 {
					st.Extracted = maps.Clone(rec.Outputs)
				}
			}
		case engine.NodeFinished:
			if st, ok := res.Steps[ev.Node]; ok {
				st.finish(ev)
				call := st.Calls[len(st.Calls)-1]
				res.Order = append(res.Order, CallAt{Node: ev.Node, Index: len(st.Calls) - 1})
				if rec := records[ev.Path]; rec != nil && kept < MaxKeptRecords {
					call.Record = rec
					kept++
				}
				delete(records, ev.Path)
				notify()
			}
		case engine.RunFinished:
			res.Duration = ev.Duration
		}
	}
	out := running.Wait()
	res.Vars = out.Report.Vars
	res.Status, res.Held, res.HeldLane = string(out.Status), "", ""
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
	call := &RunnerCall{Lane: ev.Lane, Status: ev.Status, Millis: ev.Duration.Milliseconds(), Reason: ev.Reason, Tries: ev.Tries, Diags: ev.Diags, Checks: ev.Checks}
	if ev.Status == engine.StatusFailed || ev.Status == engine.StatusError {
		call.Problem, call.Code = stepProblem(ev, st.HTTP)
	}
	st.Calls = append(st.Calls, call)
	switch ev.Status {
	case engine.StatusPassed:
		st.Passed++
		st.Outputs = ev.Outputs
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

// roundOf is the time round an instance path says it is in ("[2]" for each_run[2]/call), "" for none.
func roundOf(path string) string {
	if i := strings.IndexByte(path, '['); i >= 0 {
		if j := strings.IndexByte(path[i:], ']'); j >= 0 {
			return path[i : i+j+1]
		}
	}
	return ""
}
