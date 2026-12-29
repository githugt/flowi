// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"sort"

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
			{Name: "when", Kind: ParamEnum, Enum: []string{cleanupAlways, cleanupFailed, cleanupNever}, Doc: "When the run removes it: always (default), only when the run did not pass, or never (it is only listed in the resource ledger, to be removed later)."},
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
	c := Cleanup{Step: n.ID, Request: stringParam(n, "request"), When: orDefault(stringParam(n, "when"), cleanupAlways), Label: label, With: with}
	c.Secret = holdsSecret(with, s.Masker)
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
func cleanupValues(n model.Node, s *State) (map[string]any, Outcome) {
	raw, ok := param(n, "with")
	if !ok {
		return nil, Outcome{}
	}
	v, err := eval(raw, s)
	if err != nil {
		return nil, Outcome{Diags: templateDiags(n, "with", err)}
	}
	m, _ := v.(map[string]any)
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
