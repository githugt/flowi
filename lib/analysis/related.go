// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// Some requests need something to exist first without reading any value from it: listing orders is only worth sending
// once an order has been created. No link says so. What does is the names: "Create order", "List orders", "Get order"
// and "Cancel order" are about one thing.
//
// Before: the builder was offered only from a missing variable, and without a variable it had nothing to go on.

// maxRelated bounds the suggestions: a long list is not a suggestion.
const maxRelated = 8

// Related is a request whose name says it belongs with a goal request, to be sent before it.
type Related struct {
	Request string // the path
	Role    string // create, read or update: what its name says it does to the resource
	Score   int    // how well the names match; the list is ordered by it
	Reason  string // "same resource: order"
	Chosen  bool   // the person added it
	Writes  bool   // sending it changes data
}

// RelatedRequests ranks the requests of the collection whose names say they are about what the goal is about, best match
// first and, among equals, in the order they make sense to send (create, read, update). A request that removes things is
// not offered as a step before the goal (it is a cleanup, which the builder offers separately). inChain is the paths
// the links already put in the chain; chosen is the ones the person added.
func RelatedRequests(c model.Collection, goal model.Request, inChain map[string]bool, chosen []string, writes WriteRule) []Related {
	goalName, goalFolder := ResourcesOf(goal)
	if len(goalName) == 0 && len(goalFolder) == 0 {
		return []Related{}
	}
	out := []Related{}
	tokenURLs := OAuthTokenURLs(c)
	for _, r := range c.Requests {
		if r.Path == goal.Path {
			continue
		}
		role := RoleOf(r)
		if v := DefaultVersionOf(r); role == RoleDelete || (v.Async != nil && v.Async.Send == nil) { // a wait is not sent "first"
			continue
		}
		candName, candFolder := ResourcesOf(r)
		score, reason := matchScore(goalName, goalFolder, candName, candFolder)
		if score == 0 {
			continue
		}
		isChosen := slices.Contains(chosen, r.Path)
		if inChain[r.Path] && !isChosen {
			continue // the links put it in the chain already: nothing to suggest
		}
		out = append(out, Related{Request: r.Path, Role: role, Score: score, Reason: reason, Chosen: isChosen,
			Writes: RequestWrites(r, tokenURLs, writes) != ""})
	}
	slices.SortStableFunc(out, func(a, b Related) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		if ra, rb := RoleRank(a.Role), RoleRank(b.Role); ra != rb {
			return ra - rb
		}
		return strings.Compare(a.Request, b.Request)
	})
	if len(out) > maxRelated {
		out = out[:maxRelated]
	}
	return out
}

// OrderedExtras puts the requests the person added in the order they are sent: what creates things first, then what
// reads, then what changes them; the order they were added in within each.
func OrderedExtras(c model.Collection, goal string, extras []string) []string {
	byPath := map[string]model.Request{}
	for _, r := range c.Requests {
		byPath[r.Path] = r
	}
	var out []string
	for _, p := range extras {
		if _, ok := byPath[p]; ok && p != goal && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int {
		return RoleRank(RoleOf(byPath[a])) - RoleRank(RoleOf(byPath[b]))
	})
	return out
}
