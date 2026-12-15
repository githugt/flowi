// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/yamlpath"
)

// checkTrace reports a trace: entry that contradicts itself or cannot be checked, and a trace: on a version that sends
// no HTTP request (a message, a gRPC call or a query has no traceparent header to carry the trace id).
func checkTrace(ix *index) diag.List {
	var out diag.List
	for _, c := range ix.collections {
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				base := yamlpath.Key(yamlpath.Key(yamlpath.Key("$", "versions"), v.Label), "trace")
				for i, tc := range v.Trace {
					path := yamlpath.Index(base, i)
					problem := func(detail string) {
						out = append(out, diag.New(diag.CodeTraceInvalid, diag.Location{File: r.File, Path: path}, map[string]string{"detail": detail}))
					}
					if v.Async != nil || v.GRPC != nil || v.SQL() != nil {
						problem("only an HTTP request can carry a trace id to check")
						break
					}
					if err := tc.Validate(); err != nil {
						problem(err.Error())
					}
				}
			}
		}
	}
	return out
}
