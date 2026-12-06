// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// CloseAll is the value of a close step's connections that stands for every connection still open.
const CloseAll = "all"

func closeSpec() Spec {
	return Spec{
		Type: "close", Group: "Control", Summary: "Close connections kept open between steps (a request with open) at this point of the flow, instead of when the run ends. Useful after a failed step, in a branch of a condition.",
		Params: []Param{
			{Name: "connections", Kind: ParamAny, Required: true, Doc: "What to close: the names of connections (a list, or names separated by commas), or `all` for every connection still open. `all` never fails. A name that is not open is a warning, not a failure: it may never have opened, or have closed already. Messages a connection held that no step collected are reported as it closes."},
			{Name: "message", Kind: ParamText, Doc: "Why; written to the run log."},
		},
		Run: runClose,
	}
}

// runClose ends connections through the runtime: a node cannot open or close anything itself. A name that is not open
// is reported as a warning (FLW-ASYNC-009) and the step passes.
func runClose(_ context.Context, n model.Node, s *State) Outcome {
	message, err := stopMessage(n, s)
	if err != nil {
		return Outcome{Diags: templateDiags(n, "message", err)}
	}
	raw, ok := param(n, "connections")
	if !ok {
		return failed(n, diag.CodeNodeMissingField, map[string]string{"type": "close", "field": "connections"})
	}
	names, err := connectionNames(raw, s)
	if err != nil {
		return Outcome{Diags: templateDiags(n, "connections", err)}
	}
	if len(names) == 0 {
		return failed(n, diag.CodeNodeMissingField, map[string]string{"type": "close", "field": "connections"})
	}
	var closed, notOpen []any
	what := "closed " + strings.Join(names, ", ")
	if containsName(names, CloseAll) {
		count := s.Runtime.CloseAllConnections()
		what = "closed all connections (" + strconv.Itoa(count) + " open)"
		closed = []any{count}
	} else {
		missing := s.Runtime.CloseConnections(names)
		for _, name := range names {
			if containsName(missing, name) {
				notOpen = append(notOpen, name)
				s.Emit.Warn(warning(newDiag(n, diag.CodeAsyncNotOpen, map[string]string{"name": name})))
				continue
			}
			closed = append(closed, name)
		}
	}
	s.Emit.Log(n.ID, what+optionalReason(message))
	return Outcome{Outputs: map[string]any{"closed": closed, "not_open": notOpen, "message": message}}
}

func warning(d diag.Diagnostic) diag.Diagnostic {
	d.Severity = diag.SeverityWarning
	return d
}

func containsName(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// connectionNames renders the connections parameter: a string holds names separated by commas, a list one each. A
// template may stand for either.
func connectionNames(raw any, s *State) ([]string, error) {
	rendered, err := eval(raw, s)
	if err != nil {
		return nil, err
	}
	var out []string
	switch v := rendered.(type) {
	case []any:
		for _, item := range v {
			out = append(out, splitNames(template.String(item))...)
		}
	default:
		out = splitNames(template.String(v))
	}
	return out, nil
}

func splitNames(text string) []string {
	var out []string
	for _, part := range strings.Split(text, ",") {
		if name := strings.TrimSpace(part); name != "" {
			out = append(out, name)
		}
	}
	return out
}
