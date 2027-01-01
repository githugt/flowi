// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// KeptName is a name that some extract row or set step keeps for later sends to read (see analysis.Kept).
type KeptName = analysis.Kept

// SavedValue is a value that an extract row or set step kept (see engine.SavedValue).
type SavedValue = engine.SavedValue

// Names lists the names the request can read from values other sends and runs keep: its own request-scoped
// ones, the collection's, and the global ones, whether or not they have been kept yet. It follows what the files
// say, so it is there before anything ran, and adds what the store holds right now.
func (fa Saved) Names(t RequestTarget) []KeptName {
	w := fa.w

	w.mu.RLock()
	cs := append([]model.Collection(nil), w.collections...)
	w.mu.RUnlock()
	return w.withHeld(analysis.KeptNames(cs, t.Collection, t.Request), t)
}

// heldSource is the Source of a name that is only known because the store holds a value for it.
const heldSource = "an earlier send"

// withHeld adds the names the store holds right now that the files do not say. Before: a name came only from saved
// files, so a request that kept a value from an unsaved edit sent fine (the engine read the store) while the editor
// called the name not set and offered no completion for it.
func (w *Workspace) withHeld(kept []KeptName, t RequestTarget) []KeptName {
	for _, v := range w.savedFor(t.Collection).List(t.Collection, t.Request) {
		if !slices.ContainsFunc(kept, func(k KeptName) bool { return k.Name == v.Name && k.Scope == v.Scope }) {
			kept = append(kept, KeptName{Name: v.Name, Scope: v.Scope, Source: heldSource})
		}
	}
	return kept
}

// Values lists the values kept so far that the request can read, nearest scope first. Pass an empty request to
// list the collection's and the global ones only.
func (fa Saved) Values(t RequestTarget) []SavedValue {
	w := fa.w

	return w.savedFor(t.Collection).List(t.Collection, t.Request)
}

// Forget drops one kept value: scope is model.KeepRequest, KeepCollection or KeepGlobal. It reports whether
// there was such a value.
func (fa Saved) Forget(scope string, t RequestTarget, name string) bool {
	w := fa.w

	return w.savedFor(t.Collection).Forget(scope, t.Collection, t.Request, name)
}

// Clear drops every kept value of the collection (its own and its requests'), or of every collection and the
// global ones when collection is empty. It returns how many there were.
func (fa Saved) Clear(collection model.ID) int {
	w := fa.w
	return w.savedFor(collection).Clear(collection)
}
