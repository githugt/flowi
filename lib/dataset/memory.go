// SPDX-License-Identifier: Apache-2.0

package dataset

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/githugt/flowi/lib/dataset/readonly"
	"github.com/githugt/flowi/lib/model"
)

// Table is a table made in memory for one query: the rows of a response, say. Names are made safe the way the names of
// data files are; a column is a number when every value in it is, and text otherwise.
type Table struct {
	Name    string
	Columns []string
	Rows    [][]any
}

// QueryTables runs a read-only statement over the tables, loaded into a private in-memory SQLite database that lives for
// the one query. Nothing is written anywhere: the statement is checked to only read, and the database is set to refuse
// a write as well. q.Driver and q.Server are not used; Limit and Timeout are, as in Registry.Run.
func QueryTables(ctx context.Context, tables []Table, q Query) (Result, error) {
	if err := readonly.Check(q.Statement); err != nil {
		return Result{}, err
	}
	if q.Timeout <= 0 {
		q.Timeout = DefaultTimeout
	}
	if q.Limit <= 0 {
		q.Limit = model.DefaultDatasetLimit
	}
	seen := map[string]bool{}
	loaded := make([]table, len(tables))
	for i, t := range tables {
		name := tableName(t.Name)
		if seen[name] {
			return Result{}, fmt.Errorf("two tables are called %q: give each source its own name", name)
		}
		seen[name] = true
		if len(t.Columns) == 0 {
			return Result{}, fmt.Errorf("the table %q has no columns", name)
		}
		loaded[i] = table{name: name, cols: t.Columns, rows: scalars(t.Rows, len(t.Columns))}
	}
	source := sqlSource{open: func(Query) (*sql.DB, error) { return openTables(loaded) }}
	parent := ctx
	ctx, cancel := context.WithTimeoutCause(parent, q.Timeout, ErrTimeout)
	defer cancel()
	start := time.Now()
	res, err := source.Query(ctx, q)
	res.Duration = time.Since(start)
	if err != nil && parent.Err() == nil && errors.Is(context.Cause(ctx), ErrTimeout) {
		return res, fmt.Errorf("%w after %s", ErrTimeout, q.Timeout)
	}
	return res, err
}

// scalars makes every row exactly width cells of plain values.
func scalars(rows [][]any, width int) [][]any {
	out := make([][]any, len(rows))
	for i, row := range rows {
		cells := make([]any, width)
		for c := range cells {
			if c < len(row) {
				cells[c] = scalar(row[c])
			}
		}
		out[i] = cells
	}
	return out
}

func openTables(tables []table) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:memtables?mode=memory&cache=private")
	if err != nil {
		return nil, fmt.Errorf("preparing the tables: %w", err)
	}
	db.SetMaxOpenConns(1) // the private in-memory database lives in this one connection
	for _, t := range tables {
		if _, err := loadTable(db, t, t.name); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	// Loaded: from here the statement may read and nothing else.
	if _, err := db.ExecContext(context.Background(), "PRAGMA query_only = 1"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("making the tables read-only: %w", err)
	}
	return db, nil
}

// LoadedColumns are the column names a table has inside QueryTables (trimmed, blank ones numbered, repeats suffixed) and
// the SQLite type each one gets, so that a statement can be written against them before it is run.
func LoadedColumns(t Table) (name string, cols, types []string) {
	cols, types = columnsOf(table{name: tableName(t.Name), cols: t.Columns, rows: scalars(t.Rows, len(t.Columns))})
	return tableName(t.Name), cols, types
}
