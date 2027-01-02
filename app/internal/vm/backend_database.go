// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
)

// DatabaseBackend is what the database browser uses.
type DatabaseBackend interface {
	// DatabaseSources lists the databases the open collections name.
	DatabaseSources() []flowi.DatabaseSource
	// Database reads the tables of a source (blocking: it connects).
	Database(ctx context.Context, source, env string) (flowi.Database, error)
	// DatabaseSample reads the first rows of a table (blocking).
	DatabaseSample(ctx context.Context, source, env, schema, table string, columns []string, limit int) ([][]string, error)
	// NewDatabaseQuery makes a database request in the source's collection.
	NewDatabaseQuery(source, table, statement string) (flowi.RequestTarget, error)
}
