// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

const (
	sampleRows = 3
	startLimit = 50 // rows of the query "Start a query" writes
)

// DatabaseService is the database browser. It reads only, and connects when a person picks a database.
type DatabaseService struct{ app *App }

// DatabaseItem is a database that can be picked.
type DatabaseItem struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"` // "shop-db (Postgres)"
	Collection string   `json:"collection"`
	Envs       []string `json:"envs"`
}

// DatabaseKey is a key a column is part of.
type DatabaseKey struct {
	Text string `json:"text"`
	Tone string `json:"tone"` // amber, sky or grey
	Icon string `json:"icon"`
}

// DatabaseColumn is one column of a table.
type DatabaseColumn struct {
	Name string        `json:"name"`
	Type string        `json:"type"`
	Null string        `json:"null"`
	Keys []DatabaseKey `json:"keys"`
}

// DatabaseTable is one table or view.
type DatabaseTable struct {
	Schema  string           `json:"schema"`
	Name    string           `json:"name"`
	Title   string           `json:"title"` // "public.orders"
	About   string           `json:"about"` // "about 1.2 M rows"
	Short   string           `json:"short"` // "1.2 M rows"
	Columns []DatabaseColumn `json:"columns"`
}

// DatabaseView is what a database holds.
type DatabaseView struct {
	Tables []DatabaseTable `json:"tables"`
	Note   string          `json:"note"`
}

// DatabaseRows are the first rows of a table, in the order of its columns.
type DatabaseRows struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// Sources are the databases the open collections name.
func (s *DatabaseService) Sources() []DatabaseItem {
	collections := s.app.backend.Collections()
	out := []DatabaseItem{}
	for _, src := range s.app.backend.DatabaseSources() {
		item := DatabaseItem{ID: src.ID, Title: fmt.Sprintf("%s (%s)", src.Name, driverName(src.Driver)), Envs: []string{}}
		if i := slices.IndexFunc(collections, func(c model.Collection) bool { return c.Manifest.ID == src.Collection }); i >= 0 {
			item.Collection = collections[i].Manifest.Name
			for _, e := range collections[i].Environments {
				item.Envs = append(item.Envs, e.Name)
			}
		}
		out = append(out, item)
	}
	return out
}

func driverName(driver string) string {
	switch driver {
	case model.DriverPostgres:
		return "Postgres"
	case model.DriverMySQL:
		return "MySQL"
	case model.DriverMariaDB:
		return "MariaDB"
	case model.DriverSQLite:
		return "SQLite"
	}
	return driver
}

// Read connects to a database and reads its tables.
func (s *DatabaseService) Read(ctx context.Context, source, env string) (DatabaseView, error) {
	db, err := s.app.backend.Database(ctx, source, env)
	if err != nil {
		return DatabaseView{}, errors.New(vm.ErrorText(err))
	}
	return databaseView(db), nil
}

func databaseView(db flowi.Database) DatabaseView {
	out := DatabaseView{Tables: make([]DatabaseTable, len(db.Tables))}
	if db.Truncated {
		out.Note = "This database has more columns than are shown here."
	}
	for i, t := range db.Tables {
		out.Tables[i] = databaseTable(t)
	}
	return out
}

func databaseTable(t dataset.CatalogTable) DatabaseTable {
	out := DatabaseTable{Schema: t.Schema, Name: t.Name, Title: t.Name, Columns: make([]DatabaseColumn, len(t.Columns))}
	if t.Schema != "" {
		out.Title = t.Schema + "." + t.Name
	}
	switch {
	case t.View:
		out.Short, out.About = "view", "view"
	case t.Rows == 1:
		out.Short, out.About = "1 row", "1 row"
	case t.Rows >= 0:
		out.Short = rowCount(t.Rows) + " rows"
		out.About = out.Short
		if t.Rows >= 1000 {
			out.About = "about " + out.Short
		}
	}
	for i, c := range t.Columns {
		col := DatabaseColumn{Name: c.Name, Type: c.Type, Null: "no", Keys: []DatabaseKey{}}
		if c.Nullable {
			col.Null = "yes"
		}
		if c.Primary {
			col.Keys = append(col.Keys, DatabaseKey{Text: "primary", Tone: "amber", Icon: "key"})
		}
		if c.References != "" {
			col.Keys = append(col.Keys, DatabaseKey{Text: "→ " + c.References, Tone: "sky", Icon: "link"})
		}
		if c.Unique {
			col.Keys = append(col.Keys, DatabaseKey{Text: "unique", Tone: "grey"})
		} else if c.Index {
			col.Keys = append(col.Keys, DatabaseKey{Text: "index", Tone: "grey"})
		}
		out.Columns[i] = col
	}
	return out
}

// rowCount is a number of rows short enough for a list: 950, 12 k, 1.2 M.
func rowCount(n int64) string {
	short := func(v float64, unit string) string {
		text := strconv.FormatFloat(v, 'f', 1, 64)
		if v >= 100 || text[len(text)-2:] == ".0" {
			text = strconv.FormatFloat(v, 'f', 0, 64)
		}
		return text + " " + unit
	}
	switch {
	case n >= 1_000_000_000:
		return short(float64(n)/1e9, "B")
	case n >= 1_000_000:
		return short(float64(n)/1e6, "M")
	case n >= 10_000:
		return short(float64(n)/1e3, "k")
	}
	return strconv.FormatInt(n, 10)
}

// Rows reads the first rows of a table.
func (s *DatabaseService) Rows(ctx context.Context, source, env, schema, table string, columns []string) (DatabaseRows, error) {
	rows, err := s.app.backend.DatabaseSample(ctx, source, env, schema, table, columns, sampleRows)
	if err != nil {
		return DatabaseRows{}, errors.New(vm.ErrorText(err))
	}
	if rows == nil {
		rows = [][]string{}
	}
	return DatabaseRows{Columns: columns, Rows: rows}, nil
}

// Start makes a request that reads a table, and asks the window to open it.
func (s *DatabaseService) Start(source, schema, table string) {
	driver := ""
	for _, src := range s.app.backend.DatabaseSources() {
		if src.ID == source {
			driver = src.Driver
		}
	}
	statement := fmt.Sprintf("SELECT *\nFROM %s\nLIMIT %d", dataset.QuoteName(driver, schema, table), startLimit)
	s.app.actor.Do(func() {
		s.app.workspace.CreateDatabaseQuery(source, table, statement,
			func(node string) { s.app.emit("open", node) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
}
