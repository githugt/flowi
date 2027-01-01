// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"strings"
	"sync"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/internal/sites"
	"github.com/githugt/flowi/lib/internal/yamlpath"
	"github.com/githugt/flowi/lib/model"
)

func missingParam(key string) requiredField {
	return requiredField{key, func(n model.Node) bool { return !sites.HasParam(n, key) }}
}

// paramRequired is what node types need beyond their typed fields: every
// spec parameter marked required, plus rules that depend on other
// parameters.
func paramRequired() map[model.NodeType][]requiredField { return requiredByType() }

// requiredByType is built once and shared, so callers only read it. Before: paramRequired built every spec again for
// each node validated.
var requiredByType = sync.OnceValue(buildParamRequired) //nolint:gochecknoglobals // a read-only table built once

func buildParamRequired() map[model.NodeType][]requiredField {
	out := map[model.NodeType][]requiredField{}
	for _, s := range nodes.Specs() {
		for _, p := range s.Params {
			if p.Required {
				out[s.Type] = append(out[s.Type], missingParam(p.Name))
			}
		}
	}
	out["set"] = append(out["set"],
		requiredField{"values", func(n model.Node) bool { return len(n.Values) == 0 && !sites.HasParam(n, "target") }},
		requiredField{"value", func(n model.Node) bool { return sites.HasParam(n, "target") && !sites.HasParam(n, "value") }})
	out["assert"] = append(out["assert"], requiredField{"check", func(n model.Node) bool { return !sites.HasParam(n, "check") && !sites.HasParam(n, "schema") }})
	out["digest"] = append(out["digest"], missingForSink("file", "file"), missingForSink("webhook", "url"))
	out["paginate"] = append(out["paginate"], requiredField{"next", func(n model.Node) bool {
		style, _ := sites.ParamValue(n, "style").(string)
		return (style == "" || style == "cursor") && !sites.HasParam(n, "next")
	}})
	out["probe"] = append(out["probe"], probeRequired()...)
	out["condition"] = append(out["condition"], requiredField{"check", func(n model.Node) bool { return len(n.Cases) == 0 && !sites.HasParam(n, "check") }})
	return out
}

func missingForSink(sink, key string) requiredField {
	return requiredField{key, func(n model.Node) bool { return sites.ParamValue(n, "sink") == sink && !sites.HasParam(n, key) }}
}

// checkSetTargets warns about set targets the runner will refuse; at run
// time they are errors.
func checkSetTargets(ix *index) diag.List {
	var out diag.List
	for ci := range ix.collections {
		for _, n := range ix.nodes[ci] {
			if n.Value.Type != "set" {
				continue
			}
			target, _ := sites.ParamValue(n.Value, "target").(string)
			if target == "" || validTarget(target) {
				continue
			}
			d := diag.New(diag.CodeRunSetTarget, diag.Location{File: n.File, Path: yamlpath.Key(n.Path, "target")},
				map[string]string{"target": target, "detail": "unknown target (use vars.<name>, request.<field> or cookies.<name>)"})
			d.Severity = diag.SeverityWarning
			out = append(out, d)
		}
	}
	return out
}

func validTarget(t string) bool {
	for _, prefix := range []string{"vars.", "request.", "cookies."} {
		if strings.HasPrefix(t, prefix) && len(t) > len(prefix) {
			return true
		}
	}
	return false
}

// probeRequired are the parameters a probe needs for its kind, which the spec cannot say: a paging probe needs the
// list, an identity to compare the walks by, and (in cursor style) where the next cursor is.
func probeRequired() []requiredField {
	paging := func(n model.Node) bool { return sites.ParamValue(n, "kind") == "pagination" }
	return []requiredField{
		{"items", func(n model.Node) bool { return paging(n) && !sites.HasParam(n, "items") }},
		{"unique", func(n model.Node) bool { return paging(n) && !sites.HasParam(n, "unique") }},
		{"next", func(n model.Node) bool {
			style, _ := sites.ParamValue(n, "style").(string)
			return paging(n) && (style == "" || style == "cursor") && !sites.HasParam(n, "next")
		}},
	}
}
