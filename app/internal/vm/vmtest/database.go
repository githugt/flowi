// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"errors"

	flowi "github.com/githugt/flowi/lib"
)

// DatabaseSources answers with no databases.
func (f *Backend) DatabaseSources() []flowi.DatabaseSource {
	f.record("DatabaseSources")
	return nil
}

// Database answers that there is no database.
func (f *Backend) Database(context.Context, string, string) (flowi.Database, error) {
	f.record("Database")
	return flowi.Database{}, errors.New("no database")
}

// DatabaseSample answers with no rows.
func (f *Backend) DatabaseSample(context.Context, string, string, string, string, []string, int) ([][]string, error) {
	f.record("DatabaseSample")
	return nil, nil
}

// NewDatabaseQuery answers that there is no database.
func (f *Backend) NewDatabaseQuery(string, string, string) (flowi.RequestTarget, error) {
	f.record("NewDatabaseQuery")
	return flowi.RequestTarget{}, errors.New("no database")
}
