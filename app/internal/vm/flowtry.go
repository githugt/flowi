// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// TryStep is how one step of a flow that has no file got on while it was tried.
type TryStep struct {
	Node     string // the step's id in the draft
	Status   string // "" (not reached), running, passed, failed, error, skipped or cancelled
	Duration time.Duration
	Method   string // what the step sent, with the address without its query; "" when it sent nothing
	URL      string
	HTTP     int    // the response's status; 0 when none came back
	Problem  string // why a step that did not pass did not, in a sentence
	Code     string // the diagnostic code behind Problem, when there is one
}

// TryResult is a finished try of a draft flow.
type TryResult struct {
	Status   string // the run's: passed, failed, error, cancelled or aborted
	Steps    []TryStep
	Values   map[string]string // the draft's declared outputs as the run ended, by name; the engine has masked its secrets
	Problem  string            // what stopped the run when no step is to blame (an output that could not be worked out, say)
	Duration time.Duration
	// Outputs are what each top-level step that ran produced, by id, as the run ended (masked), with the response body
	// it was given, and Vars the flow's variables: what a later run of only some of the steps reads. They stay in the
	// app and are never shown or sent.
	Outputs map[string]map[string]any
	Vars    map[string]any
}

// RunTry runs draft, a flow with no file, through b.TryFlow and folds the events into one TryStep per top-level step, in
// the draft's order. progress is called (on the caller's goroutine) with a step each time it starts or ends, so a
// window can show where the run is; it may be nil. It returns when the run has ended, also when ctx was cancelled (the
// result is then what had happened by then). An error is a refusal to start: nothing ran.
func RunTry(ctx context.Context, b RunnerBackend, collection model.ID, draft model.Flow, o flowi.RunOptions, progress func(TryStep)) (TryResult, error) {
	running, err := b.TryFlow(ctx, collection, draft, o)
	if err != nil {
		return TryResult{}, err
	}
	steps := make([]TryStep, len(draft.Nodes))
	at := map[string]int{}
	for i, n := range draft.Nodes {
		steps[i].Node = n.ID
		at[n.ID] = i
	}
	var duration time.Duration
	outputs := map[string]map[string]any{}
	// A step's event leaves the response body out; the record of what was sent has it, masked.
	bodies := map[string]any{}
	for e := range running.Events() {
		switch ev := e.(type) {
		case engine.NodeStarted:
			if i, ok := topLevel(at, ev.Depth, ev.Path, ev.Node); ok {
				steps[i].Status = "running"
				notify(progress, steps[i])
			}
		case engine.RecordCaptured:
			if i, ok := topLevel(at, ev.Depth, ev.Path, ev.Node); ok {
				steps[i].Method, steps[i].URL, steps[i].HTTP = ev.Record.Request.Method, withoutQuery(ev.Record.Request.URL), ev.Record.Status
				bodies[ev.Node] = ev.Record.Body.Parsed()
			}
		case engine.NodeFinished:
			if i, ok := topLevel(at, ev.Depth, ev.Path, ev.Node); ok {
				steps[i].Status, steps[i].Duration = string(ev.Status), ev.Duration
				if ev.Status == engine.StatusPassed {
					outputs[ev.Node] = withBody(ev.Outputs, bodies[ev.Node])
				}
				steps[i].Problem, steps[i].Code = stepProblem(ev, steps[i].HTTP)
				notify(progress, steps[i])
			}
		case engine.RunFinished:
			duration = ev.Duration
		}
	}
	res := running.Wait()
	out := TryResult{Status: string(res.Status), Steps: steps, Values: outputValues(res.Report.Outputs), Duration: duration, Outputs: outputs, Vars: res.Report.Vars}
	if i := firstFailed(steps); i < 0 && res.Status != engine.StatusPassed && res.Status != engine.StatusCancelled && res.Status != engine.StatusAborted {
		out.Problem = problemOf(res.Status, res.Diags)
	}
	return out, nil
}

// withBody is a step's outputs with the response body, so {{nodes.<id>.body…}} reads in a later run as it did here.
func withBody(outputs map[string]any, body any) map[string]any {
	out := map[string]any{}
	maps.Copy(out, outputs)
	if body != nil {
		out["body"] = body
	}
	return out
}

func notify(progress func(TryStep), s TryStep) {
	if progress != nil {
		progress(s)
	}
}

// topLevel says whether an event is one of the draft's own steps (not a step of a hook or a subflow) and which.
func topLevel(at map[string]int, depth int, path, node string) (int, bool) {
	i, ok := at[node]
	return i, ok && depth == 0 && path == node
}

// firstFailed is the index of the first step that went wrong, -1 when none did.
func firstFailed(steps []TryStep) int {
	for i, s := range steps {
		if s.Status == "failed" || s.Status == "error" {
			return i
		}
	}
	return -1
}

// FirstFailedTry is the index of the first step of r that failed or errored, -1 when none did.
func FirstFailedTry(r TryResult) int { return firstFailed(r.Steps) }

// stepProblem says in a sentence why a step did not pass: the first error the engine gave, else the first check that
// failed, else what the server answered. "" for a step that passed or did not run.
func stepProblem(ev engine.NodeFinished, httpStatus int) (text, code string) {
	if ev.Status == engine.StatusPassed || ev.Status == engine.StatusSkipped || ev.Status == engine.StatusCancelled {
		return "", ""
	}
	for _, d := range ev.Diags {
		if d.Severity == diag.SeverityError {
			return diag.Text(d), string(d.Code)
		}
	}
	for _, c := range ev.Checks {
		if c.Verdict == "failed" || c.Verdict == "error" {
			if c.Note != "" {
				return fmt.Sprintf("the check %q failed: %s", c.Line, c.Note), ""
			}
			return fmt.Sprintf("the check %q failed", c.Line), ""
		}
	}
	if httpStatus >= 400 {
		return fmt.Sprintf("the server answered %d", httpStatus), ""
	}
	return "the step did not pass", ""
}

// withoutQuery is the address as the window shows it: no query string (it may carry a token typed by hand) and no
// user:password.
func withoutQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return strings.SplitN(raw, "?", 2)[0]
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

// outputValues are the run's outputs as text, by name.
func outputValues(outs []report.OutputValue) map[string]string {
	vals := make(map[string]string, len(outs))
	for _, o := range outs {
		vals[o.Name] = tryValueText(o.Value)
	}
	return vals
}

// valueText is a value as the window shows it: a string as it is, anything else as compact JSON.
func tryValueText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v) // a value JSON cannot hold (a channel, say) is not expected from a response; say what it is
	}
	return string(b)
}

// CleanupSeed is what a run of only the steps in ids reads from this try: the outputs of the steps that passed and
// are not in ids, and the flow's variables, each without any value a secret was masked out of (a try keeps no
// secret, so a masked value would go out as a made-up credential). Steps that did not pass are not in it.
func (r TryResult) CleanupSeed(ids []string) (prior map[string]map[string]any, vars map[string]any) {
	prior = map[string]map[string]any{}
	for id, out := range r.Outputs {
		if !slices.Contains(ids, id) {
			prior[id] = withoutMaskedMap(out)
		}
	}
	return prior, withoutMaskedMap(r.Vars)
}

// WithStepsFrom is r with each step of later that ran taking the place of the step of the same id: the first try plus a
// cleanup run made after it, as one answer. The status stays the first try's (the chain did stop where it stopped).
func (r TryResult) WithStepsFrom(later TryResult) TryResult {
	out := r
	out.Steps = slices.Clone(r.Steps)
	for i, st := range out.Steps {
		for _, l := range later.Steps {
			if l.Node == st.Node && l.Status != "" {
				out.Steps[i] = l
			}
		}
	}
	out.Outputs = map[string]map[string]any{}
	maps.Copy(out.Outputs, r.Outputs)
	for id, o := range later.Outputs {
		out.Outputs[id] = o
	}
	return out
}
