// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/vault"
)

// holdsMask says a value, or something inside it, has a secret masked out of it.
func holdsMask(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.Contains(x, vault.Mask)
	case map[string]any:
		for k, val := range x {
			if strings.Contains(k, vault.Mask) || holdsMask(val) {
				return true
			}
		}
	case []any:
		for _, val := range x {
			if holdsMask(val) {
				return true
			}
		}
	}
	return false
}

// withoutMasked is v without what a secret was masked out of: a text that holds the mask is dropped from its map (a list
// keeps its length, with nil in place), and the rest is copied. v itself is not changed.
func withoutMasked(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if strings.Contains(k, vault.Mask) || isMaskedText(val) {
				continue
			}
			out[k] = withoutMasked(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			if !isMaskedText(val) {
				out[i] = withoutMasked(val)
			}
		}
		return out
	}
	return v
}

func isMaskedText(v any) bool {
	s, ok := v.(string)
	return ok && strings.Contains(s, vault.Mask)
}

// withoutMaskedMap is withoutMasked for a map; nil stays nil.
func withoutMaskedMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	return withoutMasked(m).(map[string]any)
}

// readSavedRun reads the saved run id of the flow, with its outputs and variables, to stand in for the results of this
// window. The id is checked by the library as it checks any run id.
func (r *FlowRun) readSavedRun(id string) (flowi.RunDetail, error) {
	d, err := r.b.FlowRunDetail(r.doc.Target(), id)
	if err != nil {
		return flowi.RunDetail{}, fmt.Errorf("reading run %s: %w", id, err)
	}
	return d, nil
}

// SavedPartInputs lists the variables a part run around node would read from the saved run id, as PartInputs does for
// the last run of this window: the inputs of "edit and re-run" for a run picked from the history. A variable the run
// ended with a secret in is listed as Masked, without its value.
func (r *FlowRun) SavedPartInputs(id, node string, scope RunScope) ([]PartInput, error) {
	d, err := r.readSavedRun(id)
	if err != nil {
		return nil, err
	}
	r.seed = &d
	defer func() { r.seed = nil }()
	return r.PartInputs(node, scope), nil
}

// RunPartEditedFrom is RunPartEdited reading the steps left out, and the variables, from the saved run id instead of
// this window's last results. A secret is not kept with a run, so a value masked out of it is not passed on (see
// priorVars); a variable the person gives in edits is. The new run is kept as a part of the flow, never a green run.
// It reports false when node is not in the flow.
func (r *FlowRun) RunPartEditedFrom(id, env string, inputs map[string]string, node string, scope RunScope, edits map[string]string) (bool, error) {
	d, err := r.readSavedRun(id)
	if err != nil {
		return false, err
	}
	r.seed = &d
	defer func() { r.seed = nil }() // start reads it before it returns; a later run must not
	return r.RunPartEdited(env, inputs, node, scope, edits), nil
}
