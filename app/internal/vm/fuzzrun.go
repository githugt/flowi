// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Fuzz expectations: what makes a bad body count as a failure.
const (
	FuzzNoServerError = "no_server_error" // a 5xx or no answer fails
	FuzzRejected      = "rejected"        // a 2xx or 3xx fails too: the server should have said no
)

// FuzzFailure is one bad body that broke the expectation.
type FuzzFailure struct {
	Case   string `json:"case"`
	Status int    `json:"status"`
	Why    string `json:"why"`
	// Body is what was sent and Response what came back, both cut short when long; "" when not kept.
	Body     string `json:"body"`
	Response string `json:"response"`
	// Report is the failure as text to paste into a bug report.
	Report string `json:"report"`
}

// FuzzStatus is how many bad bodies got one status.
type FuzzStatus struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// FuzzResult is what sending bad bodies to a request found.
type FuzzResult struct {
	Cases    int           `json:"cases"`   // how many bad bodies were sent
	Planned  int           `json:"planned"` // how many there were to send: more than Cases when the count cut the plan short
	Failed   int           `json:"failed"`
	Failures []FuzzFailure `json:"failures"`
	Statuses []FuzzStatus  `json:"statuses"` // in status order
	Problem  string        `json:"problem"`  // why nothing could be sent (no JSON body, a missing sign-in): "" when the cases ran
	// Ask is a question to put to the person before anything is sent (the environment is protected); nothing was sent while it is set.
	Ask string `json:"ask"`
}

// FuzzPlace steers where bad values go in the body (see the fuzz step's places): Path is owner.email, tags[0] or body; Skip
// leaves it out; Values are the person's own bad values for it, after the built-in ones or, with Only, instead of them.
type FuzzPlace struct {
	Path   string   `json:"path"`
	Values []string `json:"values"`
	Only   bool     `json:"only"`
	Skip   bool     `json:"skip"`
}

// FuzzField is a place in the body that bad values can go, and how many built-in ones it gets.
type FuzzField struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"` // text, number, true/false, object, list or null
	Tries int    `json:"tries"`
}

// FuzzCase is one bad body that would be sent: where it is wrong, and what is put there.
type FuzzCase struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	What  string `json:"what"`
	Shown string `json:"shown"`
	Mine  bool   `json:"mine"` // from a value the person wrote
}

// FuzzPlan is what a fuzz would send, without sending it: the places of the body and every bad body, in the order they
// are sent. The first count of them are the ones a send of that count makes.
type FuzzPlan struct {
	Fields  []FuzzField `json:"fields"`
	Cases   []FuzzCase  `json:"cases"`   // at most the first few hundred; Planned says how many there are
	Planned int         `json:"planned"` // all of them
	Problem string      `json:"problem"` // why there is nothing to plan (no JSON body, a place that cannot be used)
}

// FuzzMaxCount is the most bad bodies one fuzz sends (the step's own limit).
const FuzzMaxCount = 200

func fuzzStep(request model.Request, count int, expect string, places []FuzzPlace, plan bool) model.Node {
	step := model.Node{ID: "fuzz", Type: "fuzz",
		Request: &model.RequestCall{Request: model.Ref{ID: request.ID, Path: request.Path}},
		Params:  []model.Field{{Key: "expect", Value: expect}}}
	if count > 0 {
		step.Params = append(step.Params, model.Field{Key: "count", Value: int64(min(count, FuzzMaxCount))})
	}
	if list := fuzzPlacesParam(places); len(list) > 0 {
		step.Params = append(step.Params, model.Field{Key: "places", Value: list})
	}
	if plan {
		step.Params = append(step.Params, model.Field{Key: "plan", Value: true})
	}
	return step
}

// fuzzPlacesParam is places as the step reads them. A place that says nothing (no values, not skipped) is left out.
func fuzzPlacesParam(places []FuzzPlace) []any {
	var out []any
	for _, p := range places {
		if !p.Skip && len(p.Values) == 0 {
			continue
		}
		values := make([]any, len(p.Values))
		for i, v := range p.Values {
			values[i] = v
		}
		out = append(out, map[string]any{"path": p.Path, "values": values, "only": p.Only, "skip": p.Skip})
	}
	return out
}

// tryFuzzStep runs one fuzz step as a flow that is never saved and hands back the step's finished event.
func tryFuzzStep(ctx context.Context, b RunnerBackend, collection model.ID, request model.Request, step model.Node, o flowi.RunOptions) (engine.NodeFinished, bool, error) {
	draft := model.Flow{Meta: model.Meta{Name: "Fuzz " + request.Name}, Nodes: []model.Node{step}}
	o.DraftRequests = append(o.DraftRequests, request)
	running, err := b.TryFlow(ctx, collection, draft, o)
	if err != nil {
		return engine.NodeFinished{}, false, err
	}
	var out engine.NodeFinished
	var found bool
	for e := range running.Events() {
		if ev, ok := e.(engine.NodeFinished); ok && ev.Node == step.ID && ev.Depth == 0 {
			out, found = ev, true
		}
	}
	running.Wait()
	return out, found, nil
}

// RunFuzz (with only set, just the bad body of that name, to try a failure again) sends request, as the draft has it, with bad bodies made from its good one, through a one-step flow that is
// never saved: the same fuzz step a flow has, so a request tab and a flow find the same things. count is the most bad
// bodies in all (not for each field); places say where they go and what they are.
func RunFuzz(ctx context.Context, b RunnerBackend, collection model.ID, request model.Request, count int, expect string, places []FuzzPlace, only string, o flowi.RunOptions) (FuzzResult, error) {
	if expect != FuzzRejected {
		expect = FuzzNoServerError
	}
	step := fuzzStep(request, count, expect, places, false)
	if only != "" {
		step.Params = append(step.Params, model.Field{Key: "case", Value: only})
	}
	ev, found, err := tryFuzzStep(ctx, b, collection, request, step, o)
	if err != nil {
		return FuzzResult{}, err
	}
	var out FuzzResult
	if found {
		out = FuzzResultOf(ev)
	}
	if out.Cases == 0 && out.Problem == "" && ctx.Err() != nil {
		return out, errors.New("cancelled")
	}
	return out, nil
}

// PlanFuzz says what RunFuzz would send for the same request and places, and sends nothing.
func PlanFuzz(ctx context.Context, b RunnerBackend, collection model.ID, request model.Request, places []FuzzPlace, o flowi.RunOptions) (FuzzPlan, error) {
	ev, found, err := tryFuzzStep(ctx, b, collection, request, fuzzStep(request, 0, FuzzNoServerError, places, true), o)
	if err != nil {
		return FuzzPlan{}, err
	}
	out := FuzzPlan{Fields: []FuzzField{}, Cases: []FuzzCase{}}
	if !found {
		return out, errors.New("the plan did not come back")
	}
	if fields, ok := ev.Outputs["fields"].([]any); ok {
		for _, f := range fields {
			if m, ok := f.(map[string]any); ok {
				out.Fields = append(out.Fields, FuzzField{Path: fmt.Sprint(m["path"]), Kind: fmt.Sprint(m["kind"]), Tries: intOf(m["tries"])})
			}
		}
	}
	if cases, ok := ev.Outputs["plan"].([]any); ok {
		for _, c := range cases {
			if m, ok := c.(map[string]any); ok {
				mine, _ := m["mine"].(bool)
				out.Cases = append(out.Cases, FuzzCase{Name: fmt.Sprint(m["case"]), Path: fmt.Sprint(m["path"]), What: fmt.Sprint(m["what"]), Shown: fmt.Sprint(m["shown"]), Mine: mine})
			}
		}
	}
	out.Planned = intOf(ev.Outputs["planned"])
	if len(out.Fields) == 0 && len(out.Cases) == 0 {
		out.Problem, _ = stepProblem(ev, 0)
	}
	return out, nil
}

// FuzzResultOf is what a finished fuzz step found: the numbers, the failures and how the server answered, or why nothing was sent.
func FuzzResultOf(ev engine.NodeFinished) FuzzResult {
	out := FuzzResult{Failures: []FuzzFailure{}, Statuses: []FuzzStatus{}}
	out.Cases, out.Failed, out.Planned = intOf(ev.Outputs["cases"]), intOf(ev.Outputs["failed"]), intOf(ev.Outputs["planned"])
	if list, ok := ev.Outputs["failures"].([]any); ok {
		for _, f := range list {
			if m, ok := f.(map[string]any); ok {
				failure := FuzzFailure{Case: fmt.Sprint(m["case"]), Status: intOf(m["status"]), Why: fmt.Sprint(m["why"])}
				failure.Body, _ = m["body"].(string)
				failure.Response, _ = m["response"].(string)
				request, _ := ev.Outputs["request"].(string)
				failure.Report = fuzzReport(request, failure)
				out.Failures = append(out.Failures, failure)
			}
		}
	}
	if m, ok := ev.Outputs["statuses"].(map[string]int); ok {
		for k, n := range m {
			out.Statuses = append(out.Statuses, FuzzStatus{Status: k, Count: n})
		}
	} else if m, ok := ev.Outputs["statuses"].(map[string]any); ok {
		for k, n := range m {
			out.Statuses = append(out.Statuses, FuzzStatus{Status: k, Count: intOf(n)})
		}
	}
	sort.Slice(out.Statuses, func(i, j int) bool { return out.Statuses[i].Status < out.Statuses[j].Status })
	if out.Cases == 0 {
		out.Problem, _ = stepProblem(ev, 0)
	}
	return out
}

// fuzzReport is a failure as text: what was sent, what came back and why that is wrong.
func fuzzReport(request string, f FuzzFailure) string {
	var b strings.Builder
	if request != "" {
		fmt.Fprintf(&b, "Request: %s\n", request)
	}
	fmt.Fprintf(&b, "Bad body: %s\nResult: %s\n", f.Case, f.Why)
	if f.Body != "" {
		fmt.Fprintf(&b, "\nSent body:\n%s\n", f.Body)
	}
	if f.Response != "" {
		fmt.Fprintf(&b, "\nAnswer:\n%s\n", f.Response)
	}
	return b.String()
}

func intOf(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}
