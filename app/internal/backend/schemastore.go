// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/schemainfer"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.SchemaStoreBackend = (*Workspace)(nil)

func (b *Workspace) ListSchemas(t flowi.RequestTarget, version string) []flowi.SchemaPart {
	b.guard.Check("ListSchemas")
	return b.w().Schemas().List(t, version)
}

func (b *Workspace) SchemaFor(t flowi.RequestTarget, version string, part flowi.SchemaPart) (schemainfer.Schema, flowi.SchemaSource, bool) {
	b.guard.Check("SchemaFor")
	return b.w().Schemas().For(t, version, part)
}

func (b *Workspace) DeleteSchema(t flowi.RequestTarget, version string, part flowi.SchemaPart) error {
	b.guard.Check("DeleteSchema")
	return b.w().Schemas().Delete(t, version, part)
}
