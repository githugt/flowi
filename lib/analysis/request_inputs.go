// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/sites"
	"github.com/githugt/flowi/lib/model"
)

// RequestInput is a value a request version reads that has to come from outside it: with.x or vars.x, or a bare name
// (which resolves through with, vars, the flow's inputs, then the environment).
type RequestInput struct {
	Name  string `json:"name"`  // x
	Expr  string `json:"expr"`  // as written: with.x, vars.x or x
	Where string `json:"where"` // where the version reads it: url, query page, header X, body, form field f
}

// RequestInputs lists what version v reads from with, vars or a bare name, once for each place it is read. Reads in
// an assert are left out: a check of a response is not an input to send. The file is the request's, for the sites.
func RequestInputs(file string, v model.RequestVersion) []RequestInput {
	var out []RequestInput
	for _, site := range sites.VersionTemplates(file, v) {
		if site.Field == "assert" || site.Src == "" {
			continue
		}
		for _, ref := range parseRefs([]sites.Site{site}) {
			path := ref.path
			var in RequestInput
			switch {
			case (path[0] == "with" || path[0] == "vars") && len(path) > 1:
				in = RequestInput{Name: path[1], Expr: path[0] + "." + path[1]}
			case !slices.Contains(scopeRoots(), path[0]):
				in = RequestInput{Name: path[0], Expr: path[0]}
			default:
				continue
			}
			in.Where = strings.TrimSpace(site.Field)
			if !slices.Contains(out, in) {
				out = append(out, in)
			}
		}
	}
	return out
}
