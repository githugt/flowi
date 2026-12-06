// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/yamlpath"
	"github.com/githugt/flowi/lib/model"
)

// checkKeeps reports an extract: row that says to keep its value somewhere that does not exist. (A set step's keep is
// judged with its other fields, in checkValues.)
func checkKeeps(ix *index) diag.List {
	var out diag.List
	for _, c := range ix.collections {
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				for _, x := range v.Extract {
					if x.Keep == "" || slices.Contains(model.KeepScopes(), x.Keep) {
						continue
					}
					path := yamlpath.Key(yamlpath.Key(yamlpath.Key("$", "versions"), v.Label), "extract") + "." + x.Name + ".keep"
					out = append(out, diag.New(diag.CodeRequestKeep, diag.Location{File: r.File, Path: path}, map[string]string{
						"what": "extract", "name": x.Name, "keep": x.Keep, "allowed": strings.Join(model.KeepScopes(), ", "),
					}))
				}
			}
		}
	}
	return out
}
