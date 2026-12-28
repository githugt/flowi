// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func compareSpec() Spec {
	return Spec{
		Type: "compare", Group: "Check", Summary: "Compare two values (two responses, or a response and a saved good one) and list what differs; ignore the fields that always change.",
		Params: []Param{
			{Name: "a", Kind: ParamExpr, Required: true, Doc: "The value to check, written without braces, e.g. nodes.create.body."},
			{Name: "b", Kind: ParamExpr, Required: true, Doc: "What it is compared with, e.g. nodes.expected.body."},
			{Name: "ignore", Kind: ParamAny, Doc: "Paths left out of the comparison, e.g. [$.id, $.items[*].createdAt]. [*] stands for any position of a list."},
			{Name: "on_fail", Kind: ParamEnum, Enum: []string{"error", "warn"}, Default: "error"},
		},
		Run: runCompare,
	}
}

// Difference is one place where the two values of a compare step are not the same.
type Difference struct {
	Path string
	Kind string // changed, added (only in b) or removed (only in a)
	A, B any
}

// runCompare lists what differs between a and b. Outputs: equal, count and differences (path, kind, a, b). A value that
// was built from a secret is compared like any other, but its values are left out of the message and the outputs.
func runCompare(_ context.Context, n model.Node, s *State) Outcome {
	a, aSecret, err := evalExpr(stringParam(n, "a"), s)
	if err != nil {
		return Outcome{Diags: templateDiags(n, "a", err)}
	}
	b, bSecret, err := evalExpr(stringParam(n, "b"), s)
	if err != nil {
		return Outcome{Diags: templateDiags(n, "b", err)}
	}
	var ignore []string
	if raw, ok := param(n, "ignore"); ok {
		if list, isList := raw.([]any); isList {
			for _, item := range list {
				ignore = append(ignore, fmt.Sprint(item))
			}
		}
	}
	diffs := Compare(a, b, ignore)
	hide := aSecret || bSecret
	rows := make([]any, len(diffs))
	for i, d := range diffs {
		row := map[string]any{"path": d.Path, "kind": d.Kind}
		if !hide {
			row["a"], row["b"] = d.A, d.B
		}
		rows[i] = row
	}
	outputs := map[string]any{"equal": len(diffs) == 0, "count": int64(len(diffs)), "differences": rows}
	if len(diffs) == 0 {
		return Outcome{Outputs: outputs}
	}
	first := describeDifference(diffs[0], hide)
	if len(diffs) > 1 {
		first += " (and " + strconv.Itoa(len(diffs)-1) + " more)"
	}
	d := diag.New(diag.CodeRunCompareFailed, diag.Location{}, map[string]string{"node": n.Label(), "count": strconv.Itoa(len(diffs)), "first": first})
	if stringParam(n, "on_fail") == "warn" {
		s.Emit.Warn(d)
		return Outcome{Outputs: outputs}
	}
	return Outcome{Outputs: outputs, Diags: diag.List{d}}
}

// evalExpr reads a bare expression as a value, and says whether it was built from a secret.
func evalExpr(expr string, s *State) (value any, secret bool, err error) {
	tpl, err := s.Exprs.Parse("{{" + expr + "}}")
	if err != nil {
		return nil, false, err
	}
	r, err := tpl.Eval(s.Scope())
	if err != nil {
		return nil, false, err
	}
	s.derived(r)
	return r.Value, r.Tainted, nil
}

func describeDifference(d Difference, hide bool) string {
	switch {
	case hide:
		return d.Path + " " + d.Kind
	case d.Kind == "added":
		return "+ " + d.Path + " " + sawValue(d.B)
	case d.Kind == "removed":
		return "- " + d.Path + " " + sawValue(d.A)
	}
	return d.Path + " " + sawValue(d.A) + " → " + sawValue(d.B)
}

// Compare is every difference between a and b, in path order. Both are first read as JSON, so 1 and 1.0, or a
// number in a response and one in a file, are the same, and a map has no order. ignore names paths that are left out
// ("$.id", "$.items[*].createdAt"); an ignored path hides what is under it too.
func Compare(a, b any, ignore []string) []Difference {
	var out []Difference
	diffValues("$", normalise(a), normalise(b), ignore, &out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func normalise(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if json.Unmarshal(raw, &out) != nil {
		return v
	}
	return out
}

// ignored says whether path is one the person left out. [3] in the path matches [*] in the rule.
func ignored(path string, rules []string) bool {
	generic := anyIndex(path)
	return slices.ContainsFunc(rules, func(r string) bool {
		r = strings.TrimSpace(r)
		return r == path || r == generic
	})
}

// anyIndex writes every [3] of a path as [*].
func anyIndex(path string) string {
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		if path[i] == '[' {
			if end := strings.IndexByte(path[i:], ']'); end > 0 {
				if _, err := strconv.Atoi(path[i+1 : i+end]); err == nil {
					b.WriteString("[*]")
					i += end
					continue
				}
			}
		}
		b.WriteByte(path[i])
	}
	return b.String()
}

func diffValues(path string, a, b any, ignore []string, out *[]Difference) {
	if ignored(path, ignore) {
		return
	}
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			*out = append(*out, Difference{Path: path, Kind: "changed", A: a, B: b})
			return
		}
		for k, x := range av {
			child := path + "." + k
			if y, has := bv[k]; has {
				diffValues(child, x, y, ignore, out)
			} else if !ignored(child, ignore) {
				*out = append(*out, Difference{Path: child, Kind: "removed", A: x})
			}
		}
		for k, y := range bv {
			if _, has := av[k]; !has && !ignored(path+"."+k, ignore) {
				*out = append(*out, Difference{Path: path + "." + k, Kind: "added", B: y})
			}
		}
	case []any:
		bv, ok := b.([]any)
		if !ok {
			*out = append(*out, Difference{Path: path, Kind: "changed", A: a, B: b})
			return
		}
		for i := range max(len(av), len(bv)) {
			child := path + "[" + strconv.Itoa(i) + "]"
			switch {
			case i >= len(bv):
				if !ignored(child, ignore) {
					*out = append(*out, Difference{Path: child, Kind: "removed", A: av[i]})
				}
			case i >= len(av):
				if !ignored(child, ignore) {
					*out = append(*out, Difference{Path: child, Kind: "added", B: bv[i]})
				}
			default:
				diffValues(child, av[i], bv[i], ignore, out)
			}
		}
	default:
		if a != b { // after normalise these are strings, numbers, booleans or nil
			*out = append(*out, Difference{Path: path, Kind: "changed", A: a, B: b})
		}
	}
}
