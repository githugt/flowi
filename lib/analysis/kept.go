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
	wide := wideKept(cs, collection)
	return slices.Concat(ownKept(cs, collection, request), wide.coll, wide.global)
}

// keptList collects Kept values once per scope and name.
type keptList struct {
	list []Kept
	seen map[string]bool
}

func (l *keptList) add(k Kept) {
	key := k.Scope + "\x00" + k.Name
	if k.Name == "" || l.seen[key] {
		return
	}
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	l.seen[key] = true
	l.list = append(l.list, k)
}

func (l *keptList) sorted() []Kept {
	slices.SortFunc(l.list, func(a, b Kept) int { return compareStrings(a.Name, b.Name) })
	return l.list
}

// ownKept is what the extract rows of one request keep for that request alone.
func ownKept(cs []model.Collection, collection, request model.ID) []Kept {
	var own keptList
	for _, c := range cs {
		if c.Manifest.ID != collection {
			continue
		}
		for _, r := range c.Requests {
			if r.ID != request {
				continue
			}
			for _, v := range r.Versions {
				for _, x := range v.Extract {
					if x.Keep == model.KeepRequest {
						own.add(Kept{x.Name, model.KeepRequest, r.Path})
					}
				}
			}
		}
	}
	return own.sorted()
}

// keptWide is what is kept for a whole collection and for everything.
type keptWide struct{ coll, global []Kept }

// wideKept scans every request and node of the workspace for what they keep beyond one request: this is the part of
// KeptNames that does not depend on the request, so a caller that asks for many requests should keep the result.
func wideKept(cs []model.Collection, collection model.ID) keptWide {
	var coll, global keptList
	for _, c := range cs {
		here := c.Manifest.ID == collection
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				for _, x := range v.Extract {
					switch {
					case x.Keep == model.KeepGlobal:
						global.add(Kept{x.Name, model.KeepGlobal, r.Path})
					case x.Keep == model.KeepCollection && here:
						coll.add(Kept{x.Name, model.KeepCollection, r.Path})
					}
				}
			}
		}
		for _, n := range sites.AllNodes(c) {
			for _, v := range n.Value.Values {
				switch {
				case v.Keep == model.KeepGlobal:
					global.add(Kept{v.Name, model.KeepGlobal, n.File})
				case v.Keep == model.KeepCollection && here:
					coll.add(Kept{v.Name, model.KeepCollection, n.File})
				}
			}
		}
	}
	return keptWide{coll: coll.sorted(), global: global.sorted()}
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
