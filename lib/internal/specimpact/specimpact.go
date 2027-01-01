// SPDX-License-Identifier: Apache-2.0

// Package specimpact says which requests and flows of a collection a change of the API description reaches: for each
// classified change (specdiff), the requests that call the changed operation and the way they are caught by it. A change
// of what the API takes is looked for in what a request sends; a change of what it gives, in what the flows and requests
// that call it read from the response. Nothing here writes anything.
package specimpact

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/internal/specdiff"
	"github.com/githugt/flowi/lib/model"
)

// Hit is one place a change reaches.
type Hit struct {
	Change     int // the index of the change in the list given to Find
	Collection model.ID
	Request    string // the path of the request the change is about
	RequestID  model.ID
	Version    string
	// Flow, Node and Hook say the step that runs the request or reads its response, when it is not the request itself. A
	// hit on the request itself has none of them.
	Flow string
	Node string
	Hook string
	// Via says how the change reaches it, in a sentence: "sends query status", "reads $.data.token".
	Via string
	// Certain is false when what is written cannot say (a value is a {{template}}, or a read may not be used).
	Certain bool
}

// Find lists the hits of the changes on the requests of collection among cs, which are all the collections loaded: a flow
// of another collection can run a request of this one. The hits are in the order of the changes, then of the requests.
func Find(cs []model.Collection, collection model.ID, changes []specdiff.Change) []Hit {
	var home model.Collection
	found := false
	for _, c := range cs {
		if c.Manifest.ID == collection {
			home, found = c, true
		}
	}
	if !found {
		return nil
	}
	callers := callersOf(cs, home)
	var out []Hit
	for i, ch := range changes {
		for _, r := range home.Requests {
			for _, v := range r.Versions {
				if !callsOperation(r, v, ch) {
					continue
				}
				here := Hit{Change: i, Collection: home.Manifest.ID, Request: r.Path, RequestID: r.ID, Version: v.Label}
				out = append(out, own(ch, v, here)...)
				out = append(out, reads(cs, home, ch, r, v, here)...)
			}
		}
	}
	// A request that is hit is run by its callers: flows that call it are hit as well, by the same change.
	var withCallers []Hit
	for _, h := range out {
		withCallers = append(withCallers, h)
		if h.Flow != "" || h.Node != "" || h.Hook != "" || !isRequestSide(changes[h.Change]) {
			continue
		}
		for _, cl := range callers[h.RequestID] {
			c := h
			c.Flow, c.Node, c.Hook = cl.Flow, cl.Node, cl.Hook
			c.Via = "runs " + h.Request + ", which " + h.Via
			withCallers = append(withCallers, c)
		}
	}
	slices.SortStableFunc(withCallers, func(a, b Hit) int {
		return cmp.Or(cmp.Compare(a.Change, b.Change), cmp.Compare(a.Request, b.Request), cmp.Compare(a.Version, b.Version),
			cmp.Compare(a.Flow, b.Flow), cmp.Compare(a.Node, b.Node), cmp.Compare(a.Hook, b.Hook), cmp.Compare(a.Via, b.Via))
	})
	return slices.Compact(withCallers)
}

func callersOf(cs []model.Collection, home model.Collection) map[model.ID][]analysis.Caller {
	var targets []analysis.Target
	for _, r := range home.Requests {
		targets = append(targets, analysis.Target{Collection: home.Manifest.ID, Request: r.ID})
	}
	out := map[model.ID][]analysis.Caller{}
	for t, list := range analysis.Callers(cs, targets) {
		out[t.Request] = list
	}
	return out
}

// Requests and Flows list the distinct requests and flows (by path) the hits reach, sorted.
func Requests(hits []Hit) []string {
	return distinct(hits, func(h Hit) string { return h.Request })
}

// Flows lists the flows the hits reach, sorted: those hit through one of their steps.
func Flows(hits []Hit) []string {
	return distinct(hits, func(h Hit) string { return h.Flow })
}

func distinct(hits []Hit, key func(Hit) string) []string {
	seen := map[string]bool{}
	var out []string
	for _, h := range hits {
		if k := key(h); k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// Calls says a request has a version that calls the operation a change is about (for a move, where it was). A caller
// that plans what an update writes uses it to find the requests of one operation.
func Calls(r model.Request, c specdiff.Change) bool {
	return slices.ContainsFunc(r.Versions, func(v model.RequestVersion) bool { return callsOperation(r, v, c) })
}

// callsOperation says the request version is a call of the operation the change is about (for a move, of where it was).
func callsOperation(r model.Request, v model.RequestVersion, c specdiff.Change) bool {
	key := c.Operation
	if c.Kind == specdiff.OperationMoved {
		key = c.From
	}
	if c.Kind == specdiff.OperationAdded {
		return false
	}
	method, path, _ := strings.Cut(key, " ")
	if r.Operation != "" && c.ID != "" {
		return r.Operation == c.ID
	}
	return strings.EqualFold(v.Method, method) && pathMatches(v.URL, path)
}

var braces = regexp.MustCompile(`\\\{[^/]*?\\\}`)

// pathMatches says the URL ends in the path of an operation: after nothing, a host or a {{template}} and any plain
// segments of a base path. The {parameters} of the path stand for any one segment, a {{template}} among them.
func pathMatches(url, path string) bool {
	if i := strings.IndexAny(url, "?#"); i >= 0 {
		url = url[:i]
	}
	op := braces.ReplaceAllString(regexp.QuoteMeta(path), `[^/]+`)
	ok, err := regexp.MatchString(`^(?:[a-zA-Z][a-zA-Z0-9+.-]*://[^/]*|\{\{[^}]*\}\})?(?:/[^/{}]+)*`+op+`/?$`, url)
	return err == nil && ok
}
