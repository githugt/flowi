// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"maps"
	"slices"
	"sync"

	"github.com/githugt/flowi/lib/model"
)

// Saved holds the values that extract and set steps keep beyond one send or run (their keep: setting), for as long as
// the program runs. Nothing is written to a file: a value that was meant to stay is a variable, and those live in the
// environment or the request. It is safe for concurrent use.
//
// A value is kept in one of three places, and a read sees all three, the nearer winning: the request's own, the
// collection's, the workspace's (global).
type Saved struct {
	mu     sync.Mutex
	global map[string]any
	coll   map[model.ID]map[string]any
	req    map[requestKey]map[string]any
}

type requestKey struct{ collection, request model.ID }

// SavedValue is one kept value, as the saved-values list shows it.
type SavedValue struct {
	Name  string
	Scope string // model.KeepRequest, KeepCollection or KeepGlobal
	// Collection and Request say whose it is: Request only for a request's own value, Collection for both that and a
	// collection's; both empty for a global one.
	Collection model.ID
	Request    model.ID
	Value      any
}

// NewSaved is an empty store.
func NewSaved() *Saved {
	return &Saved{global: map[string]any{}, coll: map[model.ID]map[string]any{}, req: map[requestKey]map[string]any{}}
}

// Keep remembers value as name in the place scope names, for the request of the collection (request is only used for
// the request scope). An unknown scope keeps nothing and reports false.
func (s *Saved) Keep(scope string, collection, request model.ID, name string, value any) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch scope {
	case model.KeepGlobal:
		s.global[name] = value
	case model.KeepCollection:
		if s.coll[collection] == nil {
			s.coll[collection] = map[string]any{}
		}
		s.coll[collection][name] = value
	case model.KeepRequest:
		k := requestKey{collection, request}
		if s.req[k] == nil {
			s.req[k] = map[string]any{}
		}
		s.req[k][name] = value
	default:
		return false
	}
	return true
}

// View is every value a request of the collection can read, as one map: global, then the collection's, then the
// request's own on top. Pass an empty request when there is none (a flow). It is a copy.
func (s *Saved) View(collection, request model.ID) map[string]any {
	out := map[string]any{}
	if s == nil {
		return out
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.Copy(out, s.global)
	maps.Copy(out, s.coll[collection])
	if request != "" {
		maps.Copy(out, s.req[requestKey{collection, request}])
	}
	return out
}

// List is every kept value visible from the collection (and the request, when one is named), nearest scope first
// and by name within a scope, with the scope each comes from, so a list can say where a name is kept.
func (s *Saved) List(collection, request model.ID) []SavedValue {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []SavedValue
	add := func(scope string, coll, req model.ID, values map[string]any) {
		for _, name := range slices.Sorted(maps.Keys(values)) {
			out = append(out, SavedValue{Name: name, Scope: scope, Collection: coll, Request: req, Value: values[name]})
		}
	}
	if request != "" {
		add(model.KeepRequest, collection, request, s.req[requestKey{collection, request}])
	}
	add(model.KeepCollection, collection, "", s.coll[collection])
	add(model.KeepGlobal, "", "", s.global)
	return out
}

// Forget drops the value name from the place scope names; it reports whether there was one.
func (s *Saved) Forget(scope string, collection, request model.ID, name string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var m map[string]any
	switch scope {
	case model.KeepGlobal:
		m = s.global
	case model.KeepCollection:
		m = s.coll[collection]
	case model.KeepRequest:
		m = s.req[requestKey{collection, request}]
	}
	_, had := m[name]
	delete(m, name)
	return had
}

// Clear drops every kept value of the collection (its own and its requests') when collection is not empty, and every
// value of every place when it is empty. It returns how many there were.
func (s *Saved) Clear(collection model.ID) int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	if collection == "" {
		n = len(s.global)
		s.global = map[string]any{}
		for _, m := range s.coll {
			n += len(m)
		}
		s.coll = map[model.ID]map[string]any{}
		for _, m := range s.req {
			n += len(m)
		}
		s.req = map[requestKey]map[string]any{}
		return n
	}
	n = len(s.coll[collection])
	delete(s.coll, collection)
	for k, m := range s.req {
		if k.collection == collection {
			n += len(m)
			delete(s.req, k)
		}
	}
	return n
}
