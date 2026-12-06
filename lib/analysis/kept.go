// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"

	"github.com/githugt/flowi/lib/internal/sites"
	"github.com/githugt/flowi/lib/model"
)

// Kept is a name some extract: row or set step keeps beyond its own send or run (its keep: setting), and so a later
// send of the request can read as {{name}}. Whether it is there when the send happens depends on what ran before, so
// the analysis counts a name as filled when something that can keep it exists.
type Kept struct {
	Name  string
	Scope string // model.KeepRequest, KeepCollection or KeepGlobal
	// Source says where it comes from, to show next to the name: the path of the request or flow that keeps it.
	Source string
}

// KeptNames lists the names the request of the collection can read from kept values: those its own extract rows keep
// for the request, those any request or set step of the collection keeps for the collection, and those anything in
// any collection keeps globally. Nearer scopes come first; a name kept in several places is listed once per scope.
func KeptNames(cs []model.Collection, collection, request model.ID) []Kept {
	var own, coll, global []Kept
	seen := map[string]bool{}
	add := func(list *[]Kept, k Kept) {
		key := k.Scope + "\x00" + k.Name
		if !seen[key] && k.Name != "" {
			seen[key] = true
			*list = append(*list, k)
		}
	}
	for _, c := range cs {
		here := c.Manifest.ID == collection
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				for _, x := range v.Extract {
					switch {
					case x.Keep == model.KeepGlobal:
						add(&global, Kept{x.Name, model.KeepGlobal, r.Path})
					case x.Keep == model.KeepCollection && here:
						add(&coll, Kept{x.Name, model.KeepCollection, r.Path})
					case x.Keep == model.KeepRequest && here && r.ID == request:
						add(&own, Kept{x.Name, model.KeepRequest, r.Path})
					}
				}
			}
		}
		for _, n := range sites.AllNodes(c) {
			for _, v := range n.Value.Values {
				switch {
				case v.Keep == model.KeepGlobal:
					add(&global, Kept{v.Name, model.KeepGlobal, n.File})
				case v.Keep == model.KeepCollection && here:
					add(&coll, Kept{v.Name, model.KeepCollection, n.File})
				}
			}
		}
	}
	for _, l := range [][]Kept{own, coll, global} {
		slices.SortFunc(l, func(a, b Kept) int { return compareStrings(a.Name, b.Name) })
	}
	return slices.Concat(own, coll, global)
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
