// SPDX-License-Identifier: Apache-2.0

package analysis

import "slices"

// undocumentedStatuses are the statuses a run got that the description of the operation does not document, sorted.
// With the description's own response list (kept at import) a range such as 4XX or a default covers what it names;
// without it, the statuses that have a response schema are all that is known.
func undocumentedStatuses(c Contract, seen map[int]bool) []int {
	var out []int
	for status := range seen {
		if !documented(c, status) {
			out = append(out, status)
		}
	}
	slices.Sort(out)
	return out
}

func documented(c Contract, status int) bool {
	if c.Responses != nil {
		_, ok := c.Responses.Lookup(status)
		return ok
	}
	return slices.ContainsFunc(c.Samples, func(s Sample) bool { return s.Status == status })
}
