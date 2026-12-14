// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"maps"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/respdocs"
)

// responseDocsOf is what the description says about the responses of each version of one request: for every
// response key (a status, a range such as 2XX, or default) the media types it can have. A response with no content
// is documented with an empty list, so a 204 is known to be there. A description that documents no response at all
// leaves its version out.
func responseDocsOf(g []operation, res *resolver) map[string]respdocs.Docs {
	out := map[string]respdocs.Docs{}
	for _, op := range g {
		responses, _ := op.op["responses"].(map[string]any)
		docs := respdocs.Docs{}
		for _, code := range slices.Sorted(maps.Keys(responses)) {
			key := strings.ToUpper(code) // 2xx is written 2XX
			if key == strings.ToUpper(respdocs.Default) {
				key = respdocs.Default
			}
			if !respdocs.ValidKey(key) {
				continue
			}
			rm, _ := res.resolve(responses[code]).(map[string]any)
			docs[key] = mediaTypesOf(rm)
		}
		if len(docs) > 0 {
			out[op.label] = docs
		}
	}
	return out
}

// mediaTypesOf lists the media types a response has content for, without their parameters, lower case and sorted.
func mediaTypesOf(response map[string]any) []string {
	content, _ := response["content"].(map[string]any)
	out := make([]string, 0, len(content))
	for mediaType := range content {
		base, _, _ := strings.Cut(mediaType, ";")
		out = append(out, strings.ToLower(strings.TrimSpace(base)))
	}
	slices.Sort(out)
	return slices.Compact(out)
}
