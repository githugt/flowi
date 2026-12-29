// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/sites"
	"github.com/githugt/flowi/lib/internal/yamlpath"
	"github.com/githugt/flowi/lib/model"
)

// checkRequestRefs reports a cleanup, paginate or probe step that names a request the collection does not have
// (FLW-RUN-036): the step would fail when the run reaches it, and for a cleanup what the run had made would be left behind.
func checkRequestRefs(ix *index) diag.List {
	var out diag.List
	for ci, c := range ix.collections {
		for _, n := range ix.nodes[ci] {
			if !namesRequest(n.Value.Type) {
				continue
			}
			req, _ := sites.ParamValue(n.Value, "request").(string)
			// A template is known only when the run renders it.
			if req == "" || strings.Contains(req, "{{") || hasRequest(c, req) {
				continue
			}
			out = append(out, diag.New(diag.CodeRunStepRequestUnknown, diag.Location{File: n.File, Path: yamlpath.Key(n.Path, "request")}, map[string]string{"node": n.Value.ID, "request": req}))
		}
	}
	return out
}

// namesRequest says a step of this type names a request of the collection in its request parameter.
func namesRequest(t model.NodeType) bool { return t == "cleanup" || t == "paginate" || t == "probe" }
