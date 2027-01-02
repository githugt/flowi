// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
)

func (b *Workspace) DatabaseSources() []flowi.DatabaseSource {
	b.guard.Check("DatabaseSources")
	return b.w().Sending().DatabaseSources()
}

func (b *Workspace) Database(ctx context.Context, source, env string) (flowi.Database, error) {
	b.guard.Check("Database")
	return b.w().Sending().Database(ctx, source, env)
}

func (b *Workspace) DatabaseSample(ctx context.Context, source, env, schema, table string, columns []string, limit int) ([][]string, error) {
	b.guard.Check("DatabaseSample")
	return b.w().Sending().DatabaseSample(ctx, source, env, schema, table, columns, limit)
}

func (b *Workspace) NewDatabaseQuery(source, table, statement string) (flowi.RequestTarget, error) {
	b.guard.Check("NewDatabaseQuery")
	return b.w().Sending().NewDatabaseQuery(source, table, statement)
}
