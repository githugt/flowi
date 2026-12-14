// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/model"
)

// nameDetail is what a refused name is told: what it may use, as far as names.spaces allows.
func nameDetail(spaces bool) string {
	if spaces {
		return "the name must use letters, digits, '.', '_', '-' or a single space between other characters, and not start with '.'"
	}
	return "the name must use letters, digits, '.', '_' or '-' and not start with '.'"
}

// namesSpaces is names.spaces for a collection (or the workspace, with no collection): whether a name a person
// chooses may hold a space. It takes the lock itself, so a caller must not hold it.
func (w *Workspace) namesSpaces(collection model.ID) bool {
	v, _ := w.Settings().Resolved(Scope{Collection: collection}).Get("names.spaces")
	spaces, ok := v.Value.(bool)
	return !ok || spaces
}

// validName reports whether name will do as a name a person chose in the collection, under names.spaces.
func (w *Workspace) validName(collection model.ID, name string) bool {
	return names.ValidWith(name, w.namesSpaces(collection))
}

// nameRefusal is FLW-WRITE-002 for a name or path the collection's rule refuses, shown against what it may use.
func (w *Workspace) nameRefusal(collection model.ID, path string) error {
	return diagErr(diag.CodeWriteRequestPath, map[string]string{"path": path, "detail": nameDetail(w.namesSpaces(collection))})
}
