// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/schemainfer"
)

// SchemaStoreBackend is the schemas learned for a request version. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type SchemaStoreBackend interface {
	// ListSchemas, SchemaFor and DeleteSchema are the schemas learned from
	// (or imported for) a request version.
	ListSchemas(t flowi.RequestTarget, version string) []flowi.SchemaPart
	SchemaFor(t flowi.RequestTarget, version string, part flowi.SchemaPart) (schemainfer.Schema, flowi.SchemaSource, bool)
	DeleteSchema(t flowi.RequestTarget, version string, part flowi.SchemaPart) error
}
