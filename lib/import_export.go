// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/arazzo"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/mermaid"
	"github.com/githugt/flowi/lib/model"
)

// Mermaid writes flow t as a Mermaid flowchart.
func (fa Exports) Mermaid(t FlowTarget) (string, error) {
	w := fa.w

	_, f, err := w.flowFor(t)
	if err != nil {
		return "", err
	}
	return mermaid.Export(f), nil
}

// Arazzo writes flow t, and the flows of its collection it calls as
// subflows, as one standalone Arazzo document for other tools: standard steps
// only (what Arazzo cannot express is left out and reported in diags), naming
// the requests by the operationIds of the collection's generated description.
// Copy descriptions/requests.openapi.yaml (and requests.asyncapi.yaml when the
// flow has async steps) next to the document, as
// ./requests.openapi.yaml and ./requests.asyncapi.yaml, for the operations to resolve.
func (fa Exports) Arazzo(t FlowTarget) ([]byte, diag.List, error) {
	w := fa.w

	c, f, err := w.flowFor(t)
	if err != nil {
		return nil, nil, err
	}
	out, diags := arazzo.Export(calledFlows(c, f), arazzo.ExportOptions{
		Resolve: arazzo.NewResolver(c), Source: "flowi", SourceURL: "./requests.openapi.yaml", Title: f.Name,
	})
	return out, diags, nil
}

// calledFlows returns f followed by every flow of c it calls, directly or
// through other subflows, each once.
func calledFlows(c model.Collection, f model.Flow) []model.Flow {
	out := []model.Flow{f}
	seen := map[model.ID]bool{f.ID: true}
	for i := 0; i < len(out); i++ {
		for _, id := range subflowIDs(out[i].Nodes) {
			j := slices.IndexFunc(c.Flows, func(x model.Flow) bool { return x.ID == id })
			if j >= 0 && !seen[id] {
				seen[id] = true
				out = append(out, c.Flows[j])
			}
		}
	}
	return out
}

func subflowIDs(nodes []model.Node) []model.ID {
	var out []model.ID
	for n := range model.Walk(nodes) {
		if n.Subflow != nil && n.Subflow.Flow.Collection == "" {
			out = append(out, n.Subflow.Flow.ID)
		}
	}
	return out
}

// collectionResolver finds requests by the operation they were imported
// from, and describes a request call's parameters for export. A request's
// operation is its first version (OpenAPI import keeps the lowest API
// version's operationId), so calls are pinned to that version and calls
// that may run another version have no known operation.
type collectionResolver struct{ c model.Collection }

func (r collectionResolver) RequestFor(operation string) (model.Ref, string, bool) {
	i := slices.IndexFunc(r.c.Requests, func(x model.Request) bool { return x.Operation == operation && len(x.Versions) > 0 })
	if i < 0 {
		return model.Ref{}, "", false
	}
	req := r.c.Requests[i]
	return model.Ref{ID: req.ID, Path: req.Path}, req.Versions[0].Label, true
}

func (r collectionResolver) OperationOf(call model.RequestCall) (arazzo.Operation, bool) {
	if call.Request.Collection != "" {
		return arazzo.Operation{}, false
	}
	i := slices.IndexFunc(r.c.Requests, func(x model.Request) bool { return x.ID == call.Request.ID })
	if i < 0 || r.c.Requests[i].Operation == "" || len(r.c.Requests[i].Versions) == 0 {
		return arazzo.Operation{}, false
	}
	req := r.c.Requests[i]
	// An unpinned call's version also depends on the flow's and the run's
	// preferences, so it is only certain with a single version.
	if pinned := call.Version; pinned != req.Versions[0].Label && (pinned != "" || len(req.Versions) > 1) {
		return arazzo.Operation{}, false
	}
	return arazzo.Operation{ID: req.Operation, Params: paramsOf(req.Versions[0])}, true
}

var placeholder = regexp.MustCompile(`^\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}$`)

// paramsOf finds the parameters a version is filled through: {{name}}
// path segments, and query entries and headers whose value is {{name}}.
func paramsOf(v model.RequestVersion) map[string]arazzo.Param {
	out := map[string]arazzo.Param{}
	for _, seg := range strings.Split(v.URL, "/") {
		if m := placeholder.FindStringSubmatch(seg); m != nil {
			out[m[1]] = arazzo.Param{Name: m[1], In: "path"}
		}
	}
	for in, list := range map[string][]model.KeyValue{"query": v.Query, "header": v.Headers} {
		for _, kv := range list {
			if m := placeholder.FindStringSubmatch(kv.Value); m != nil {
				out[m[1]] = arazzo.Param{Name: kv.Key, In: in}
			}
		}
	}
	return out
}

// Find resolves a collection by name or id; "" means the only
// mounted collection (FLW-WS-004 when there are several, FLW-WS-005 for
// an unknown name).
func (fa Collections) Find(ref string) (model.ID, error) {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	c, err := w.oneCollection(ref)
	if err != nil {
		return "", err
	}
	return c.Manifest.ID, nil
}
