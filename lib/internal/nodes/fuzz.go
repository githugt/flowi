// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/fuzzcases"
	"github.com/githugt/flowi/lib/model"
)

const (
	defaultFuzzCases = 20
	maxFuzzCases     = 200
	maxFailuresShown = 3
	maxFailuresKept  = 50      // how many failures keep the body sent and the answer
	maxKeptBytes     = 4 << 10 // of each
	maxPlanShown     = 400     // how many planned cases a plan run lists: a form has no use for more than it can show
)

func fuzzSpec() Spec {
	return Spec{
		Type: "fuzz", Group: "Check", Summary: "Send a request with bad bodies made from its good one, and fail when the server breaks. Say where bad values go and, if you like, what they are.",
		Typed: []string{"request", "version", "overlay", "hooks", "with", "headers"},
		Params: []Param{
			{Name: "count", Kind: ParamInt, Min: 1, Max: maxFuzzCases, Doc: "The most bad bodies to send in all (default 20), not for each field. Each has one thing wrong, in one place. They are taken one place at a time, round after round, in a fixed order, so a small count still touches many fields once before it touches any twice."},
			{Name: "places", Kind: ParamAny, Doc: "Where bad values go, as a list of `{path, values, only, skip}`. `path` is owner.email, tags[0] or body (the whole body). `skip: true` leaves the place and what is under it out. `values` are your own bad values for it, added to the built-in ones or, with `only: true`, instead of them. A value that is valid JSON is that value (`null`, `12`, `true`, `[]`; `\"12\"` is the text 12); anything else is text. In text, `${long:5000}`, `${repeat:ab:300}`, `${nul}`, `${crlf}`, `${rtl}` and `${emoji}` stand for what they say. A path the body does not have is added to its parent. Without `places`, every field gets the built-in values."},
			{Name: "plan", Kind: ParamBool, Doc: "Send nothing: list what would be sent (the fields and each bad body's place and value) in the step's outputs."},
			{Name: "case", Kind: ParamString, Doc: "Send only the bad body with this name (a failure's case), to try it again."},
			{Name: "expect", Kind: ParamEnum, Enum: []string{"no_server_error", "rejected"}, Default: "no_server_error",
				Doc: "What passes: no_server_error (default) fails on a 5xx or no answer; rejected also fails when the server accepts a bad body (a 2xx or 3xx)."},
		},
		Run: runFuzz,
	}
}

// runFuzz sends the request once for each bad body made from its good one and fails when the server answers any
// of them with a server error or not at all, or, with expect: rejected, accepts one. The step's outputs hold
// the number of cases, the failures (each with its case name and status) and how many cases got each status.
func runFuzz(ctx context.Context, n model.Node, s *State) Outcome {
	call := n.Request
	if call == nil {
		return failed(n, diag.CodeNodeMissingField, map[string]string{"type": "fuzz", "field": "request"})
	}
	with, diags := renderValues(n, "with ", call.With, s)
	headers, headerDiags := renderTexts(n, "header ", call.Headers, s)
	if diags = append(diags, headerDiags...); diags.HasErrors() {
		return Outcome{Diags: diags}
	}
	base := RequestCall{Ref: call.Request, Version: call.Version, Overlay: call.Overlay, Hooks: call.Hooks, With: with, Headers: headers}
	subject, err := s.Runtime.FuzzSubject(ctx, base)
	if err != nil {
		return fuzzProblem(n, err)
	}
	places, err := placesParam(n)
	if err != nil {
		return fuzzProblem(n, err)
	}
	planned, err := fuzzcases.Plan(subject.Body, subject.Schema, places)
	if err != nil {
		return fuzzProblem(n, err)
	}
	if onlyPlan, _ := param(n, "plan"); onlyPlan == true {
		return Outcome{Outputs: planOutputs(planned)}
	}
	count := intParam(n, "count", defaultFuzzCases)
	rejected := stringParam(n, "expect") == "rejected"
	var failures []any
	statuses := map[string]int{}
	cases := planned.Cases[:min(count, len(planned.Cases))]
	if only := stringParam(n, "case"); only != "" {
		i := slices.IndexFunc(planned.Cases, func(c fuzzcases.Case) bool { return c.Name == only })
		if i < 0 {
			return fuzzProblem(n, fmt.Errorf("there is no bad body named %q any more: the request or the places have changed", only))
		}
		cases = planned.Cases[i : i+1]
	}
	for _, c := range cases {
		if ctx.Err() != nil {
			return Outcome{Status: StatusCancelled}
		}
		body := c.Body
		attempt := base
		attempt.Body = &body
		got := s.Runtime.Request(ctx, attempt)
		status, why := judgeFuzz(got, rejected)
		statuses[strconv.Itoa(status)]++
		if why != "" {
			failure := map[string]any{"case": c.Name, "status": status, "why": why}
			if len(failures) < maxFailuresKept {
				failure["body"] = keptText(c.Body)
				failure["response"] = keptText(got.Outputs["body"])
			}
			failures = append(failures, failure)
		}
	}
	outputs := map[string]any{"request": call.Request.Label(), "cases": len(cases), "planned": len(planned.Cases), "failed": len(failures), "failures": failures, "statuses": statuses}
	if len(failures) == 0 {
		return Outcome{Outputs: outputs}
	}
	return Outcome{Outputs: outputs, Status: StatusFailed, Diags: diag.List{fuzzDiag(n.ID, len(cases), failures)}}
}

// judgeFuzz is the status a case got and, when it breaks the expectation, why.
func judgeFuzz(o Outcome, rejected bool) (status int, why string) {
	status = statusOfOutputs(o.Outputs)
	switch {
	case status == 0:
		return 0, "no answer"
	case status >= 500:
		return status, fmt.Sprintf("the server failed (%d)", status)
	case rejected && status >= 200 && status < 400:
		return status, fmt.Sprintf("the server accepted the bad body (%d)", status)
	}
	return status, ""
}

// keptText is a body as a failure keeps it: JSON, or the text as it came, with the fields named like a credential
// left out and cut at maxKeptBytes.
func keptText(body any) string {
	if body == nil {
		return ""
	}
	text, isText := body.(string)
	if !isText {
		clean, _ := importers.RedactJSON(body)
		data, err := json.Marshal(clean)
		if err != nil {
			return ""
		}
		text = string(data)
	}
	if len(text) <= maxKeptBytes {
		return text
	}
	return strings.ToValidUTF8(text[:maxKeptBytes], "") + "… (cut)"
}

func statusOfOutputs(out map[string]any) int {
	switch v := out["status"].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func fuzzDiag(node string, cases int, failures []any) diag.Diagnostic {
	var first []string
	for _, f := range failures[:min(len(failures), maxFailuresShown)] {
		m := f.(map[string]any)
		first = append(first, fmt.Sprintf("%v → %v", m["case"], m["why"]))
	}
	return diag.New(diag.CodeRunFuzzFailed, diag.Location{}, map[string]string{
		"node": node, "failed": strconv.Itoa(len(failures)), "cases": strconv.Itoa(cases), "first": strings.Join(first, "; ")})
}

// fuzzProblem is a step that could not send anything: the reason is the first thing it says.
func fuzzProblem(n model.Node, err error) Outcome {
	return Outcome{Status: StatusError, Diags: diag.List{diag.New(diag.CodeRunFuzzFailed, diag.Location{}, map[string]string{
		"node": n.ID, "failed": "0", "cases": "0", "first": err.Error()})}}
}

// placesParam reads the places of a fuzz step: a list of mappings with path, values, only and skip.
func placesParam(n model.Node) ([]fuzzcases.Place, error) {
	raw, ok := param(n, "places")
	if !ok || raw == nil {
		return nil, nil
	}
	list, isList := raw.([]any)
	if !isList {
		return nil, errors.New("places is a list: - path: owner.email, values: [...]")
	}
	var out []fuzzcases.Place
	for i, item := range list {
		m, isMap := item.(map[string]any)
		if !isMap {
			return nil, fmt.Errorf("place %d is not a mapping: write path, values, only or skip", i+1)
		}
		pl := fuzzcases.Place{Path: fmt.Sprint(m["path"])}
		pl.Only, _ = m["only"].(bool)
		pl.Skip, _ = m["skip"].(bool)
		if m["path"] == nil {
			pl.Path = ""
		}
		switch vals := m["values"].(type) {
		case nil:
		case []any:
			for _, v := range vals {
				pl.Values = append(pl.Values, valueText(v))
			}
		default:
			pl.Values = []string{valueText(vals)}
		}
		out = append(out, pl)
	}
	return out, nil
}

// valueText is a value written in a file as the text ParseValue reads back: a string as it is, anything else as JSON.
func valueText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// planOutputs is what a plan run reports: the places that can be tried and every bad body that would be sent, in order.
func planOutputs(p fuzzcases.Result) map[string]any {
	fields := make([]any, len(p.Fields))
	for i, f := range p.Fields {
		fields[i] = map[string]any{"path": f.Path, "kind": f.Kind, "tries": f.Tries}
	}
	shown := p.Cases[:min(len(p.Cases), maxPlanShown)]
	cases := make([]any, len(shown))
	for i, c := range shown {
		cases[i] = map[string]any{"case": c.Name, "path": c.Path, "what": c.What, "shown": c.Shown, "mine": c.Mine}
	}
	return map[string]any{"planned": len(p.Cases), "fields": fields, "plan": cases}
}
