// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"slices"
	"strconv"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/schemainfer"
)

// The calls of vm.SchemaStoreBackend, over the state in Backend.

// ListSchemas lists the parts of SchemaStore in a fixed order (request first).
func (f *Backend) ListSchemas(flowi.RequestTarget, string) []flowi.SchemaPart {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var parts []flowi.SchemaPart
	for p := range f.SchemaStore {
		parts = append(parts, p)
	}
	slices.SortFunc(parts, func(a, b flowi.SchemaPart) int {
		if (a.Kind == "request") != (b.Kind == "request") {
			if a.Kind == "request" {
				return -1
			}
			return 1
		}
		return a.Status - b.Status
	})
	return parts
}

// SchemaFor returns a part of SchemaStore as an inferred schema.
func (f *Backend) SchemaFor(_ flowi.RequestTarget, _ string, part flowi.SchemaPart) (schemainfer.Schema, flowi.SchemaSource, bool) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	s, ok := f.SchemaStore[part]
	if f.Examples.User[part] {
		return s, flowi.SchemaUser, ok
	}
	return s, flowi.SchemaInferred, ok
}

// DeleteSchema records the call and removes the part.
func (f *Backend) DeleteSchema(_ flowi.RequestTarget, _ string, part flowi.SchemaPart) error {
	f.record("DeleteSchema " + part.Kind + " " + strconv.Itoa(part.Status))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	delete(f.SchemaStore, part)
	return f.NewErr
}
