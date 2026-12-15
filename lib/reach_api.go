// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// reaching is c with the collections in reach among its dependencies, for the length of one run of a draft: a flow a
// program built may name requests of any collection the person has loaded, which a saved flow may not (it names only
// what its collection declares in depends_on). The collection in the workspace is not changed, so nothing is written
// into a flowi.yaml. A collection that is not loaded, the collection itself and one it already depends on add nothing.
func (w *Workspace) reaching(c model.Collection, reach []model.ID) model.Collection {
	if len(reach) == 0 {
		return c
	}
	deps := slices.Clone(c.Manifest.DependsOn)
	for _, id := range reach {
		if id == c.Manifest.ID || slices.ContainsFunc(deps, func(d model.Dependency) bool { return d.ID == id }) {
			continue
		}
		if other, ok := w.loadedCollection(id); ok {
			deps = append(deps, model.Dependency{ID: id, Name: other.Manifest.Name})
		}
	}
	c.Manifest.DependsOn = deps
	return c
}

// reachLookup is the engine's view of the workspace in which a step may name a collection in reach by its id, as a
// declared dependency is named. The reference is resolved from that collection itself, so everything the engine
// does for a request (its settings, its environment, its hooks) is the collection's own.
type reachLookup struct {
	engine.Lookup
	reach []model.ID
}

// target is the collection ref names when it is in reach, and false for any other reference.
func (l reachLookup) target(ref model.Ref) (model.ID, bool) {
	if ref.Collection == "" {
		return "", false
	}
	i := slices.IndexFunc(l.reach, func(id model.ID) bool { return string(id) == ref.Collection })
	if i < 0 {
		return "", false
	}
	return l.reach[i], true
}

func (l reachLookup) Request(ref model.Ref, from model.ID) (model.Collection, model.Request, bool) {
	if id, ok := l.target(ref); ok {
		ref.Collection = ""
		return l.Lookup.Request(ref, id)
	}
	return l.Lookup.Request(ref, from)
}

func (l reachLookup) Flow(ref model.Ref, from model.ID) (model.Collection, model.Flow, bool) {
	if id, ok := l.target(ref); ok {
		ref.Collection = ""
		return l.Lookup.Flow(ref, id)
	}
	return l.Lookup.Flow(ref, from)
}
