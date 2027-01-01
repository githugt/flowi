// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// When a cleanup runs.
const (
	cleanupAlways = "always"
	cleanupFailed = "failed"
	cleanupNever  = "never"
)

func cleanupSpec() Spec {
	return Spec{
		Type: "cleanup", Group: "Control", Summary: "Remember how to remove what an earlier step created; the run removes it when it ends.",
		Params: []Param{
			{Name: "request", Kind: ParamString, Required: true, Doc: "The path of the request that removes it (a DELETE, a cancel)."},
			{Name: "with", Kind: ParamMap, Doc: "The values that request is sent with, read now: {id: \"{{nodes.create.body.id}}\"}. Read now, so a loop registers one cleanup for each item."},
			// Not "when": that is every step's own run condition, and a saved file cannot hold both under one name.
			{Name: "remove_when", Kind: ParamEnum, Enum: []string{cleanupAlways, cleanupFailed, cleanupNever}, Doc: "When the run removes it: always (default), only when the run did not pass (failed), or never (it is only listed in the resource ledger, to be removed later)."},
			{Name: "headers", Kind: ParamMap, Doc: "Headers for that request, such as a token from an earlier step, read now. They are not saved with the run, so an entry that had them can only be removed while the run goes."},
			{Name: "label", Kind: ParamString, Doc: "What it is, for the ledger. Default: the name of this step."},
		},
		Run: runCleanup,
	}
}

func runCleanup(_ context.Context, n model.Node, s *State) Outcome {
	with, out := cleanupValues(n, s)
	if out.Diags.HasErrors() {
		return out
	}
	label, out := cleanupLabel(n, s)
	if out.Diags.HasErrors() {
		return out
	}
	headers, out := cleanupHeaders(n, s)
	if out.Diags.HasErrors() {
		return out
	}
	c := Cleanup{Step: n.ID, Request: stringParam(n, "request"), When: orDefault(stringParam(n, "remove_when"), cleanupAlways), Label: label, With: with, Headers: headers}
	c.Secret = len(headers) > 0 || holdsSecret(with, s.Masker)
	if !s.Runtime.RegisterCleanup(c) {
		return failed(n, diag.CodeRunStepRequestUnknown, map[string]string{"request": c.Request})
	}
	return Outcome{Outputs: map[string]any{"registered": true, "request": c.Request}}
}

// cleanupLabel renders the label now, like the values: "thing {{item}}" names each item of a loop.
func cleanupLabel(n model.Node, s *State) (string, Outcome) {
	raw := stringParam(n, "label")
	if raw == "" {
		return stepName(s, n.ID), Outcome{}
	}
	v, err := eval(raw, s)
	if err != nil {
		return "", Outcome{Diags: templateDiags(n, "label", err)}
	}
	return template.String(v), Outcome{}
}

// cleanupValues renders the with values now. A value that is not text is kept as it is: a number stays a number.
// Before: a with that was not a list of names and values, such as text typed into a form, was dropped without a word,
// and the removal was sent without the id it needed.
func cleanupValues(n model.Node, s *State) (map[string]any, Outcome) {
	m, out := cleanupMap(n, "with", s)
	if out.Diags.HasErrors() {
		return nil, out
	}
	if key, ok := cameOutEmpty(n, m); ok {
		return nil, failed(n, diag.CodeNodeParam, map[string]string{"field": "with." + key, "node": n.ID, "detail": "it came out empty, and a removal sent without it could remove more than the run made"})
	}
	return m, Outcome{}
}

// cameOutEmpty names a value that was read from somewhere and came out as nothing. One written as empty in the file is
// meant. Before: a null id became "DELETE /orders/", which some APIs take as every order.
func cameOutEmpty(n model.Node, m map[string]any) (string, bool) {
	raw, _ := param(n, "with")
	written := map[string]any{}
	if fields, ok := raw.([]model.Field); ok {
		for _, f := range fields {
			written[f.Key] = f.Value
		}
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if m[k] != nil && m[k] != "" {
			continue
		}
		if text, ok := written[k].(string); len(written) == 0 || ok && strings.Contains(text, "{{") {
			return k, true
		}
	}
	return "", false
}

func cleanupHeaders(n model.Node, s *State) (map[string]string, Outcome) {
	m, out := cleanupMap(n, "headers", s)
	if len(m) == 0 {
		return nil, out
	}
	headers := make(map[string]string, len(m))
	for k, v := range m {
		headers[k] = template.String(v)
	}
	return headers, out
}

func cleanupMap(n model.Node, field string, s *State) (map[string]any, Outcome) {
	raw, ok := param(n, field)
	if !ok || raw == nil || raw == "" {
		return nil, Outcome{}
	}
	v, err := eval(raw, s)
	if err != nil {
		return nil, Outcome{Diags: templateDiags(n, field, err)}
	}
	m, isMap := v.(map[string]any)
	if !isMap && v != nil {
		return nil, failed(n, diag.CodeNodeParam, map[string]string{"field": field, "node": n.ID, "detail": `it must be names and values, such as id: "{{nodes.create.body.id}}"`})
	}
	return m, Outcome{}
}

// holdsSecret says a rendered value shows a secret: the masker changes it.
func holdsSecret(with map[string]any, m Masker) bool {
	if m == nil {
		return false
	}
	for _, v := range with {
		if text := template.String(v); m.String(text) != text {
			return true
		}
	}
	return false
}

// CleanupWith is the values of a cleanup as the report keeps them: text, in a stable order of keys.
func CleanupWith(with map[string]any, m Masker) map[string]string {
	if len(with) == 0 {
		return nil
	}
	keys := make([]string, 0, len(with))
	for k := range with {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		text := template.String(with[k])
		if m != nil {
			text = m.String(text)
		}
		out[k] = text
	}
	return out
}
