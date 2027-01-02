// SPDX-License-Identifier: Apache-2.0

package dataset

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// This file is what a database browser asks a store about itself. Every statement only reads, and each starts with
// SELECT so that it passes the same read-only check as a request's query.

// CatalogColumn is one column of a table, with the keys it is part of.
type CatalogColumn struct {
	Name     string
	Type     string
	Nullable bool
	Primary  bool
	Unique   bool
	Index    bool
	// References is "table.column" for a foreign key, "" otherwise.
	References string
}

// CatalogTable is one table or view. Rows is the store's own estimate (a count for SQLite), -1 when it gives none.
type CatalogTable struct {
	Schema  string
	Name    string
	View    bool
	Rows    int64
	Columns []CatalogColumn
}

// CatalogStatements are the three queries that describe a database: its tables, their columns and their keys.
type CatalogStatements struct{ Tables, Columns, Keys string }

// Catalog is the catalog queries of a driver.
func Catalog(driver string) (CatalogStatements, error) {
	switch driver {
	case model.DriverSQLite:
		return sqliteCatalog(), nil
	case model.DriverPostgres:
		return postgresCatalog(), nil
	case model.DriverMySQL, model.DriverMariaDB:
		return mysqlCatalog(), nil
	}
	return CatalogStatements{}, fmt.Errorf("%w: %s", ErrUnknownDriver, driver)
}

func sqliteCatalog() CatalogStatements {
	const own = `m.type IN ('table','view') AND m.name NOT LIKE 'sqlite_%'`
	return CatalogStatements{
		Tables: `SELECT '' AS schema_name, m.name AS table_name, m.type AS kind, -1 AS row_estimate FROM sqlite_master m WHERE ` + own + ` ORDER BY m.name`,
		Columns: `SELECT '' AS schema_name, m.name AS table_name, p.name AS column_name, p.type AS data_type,
 CASE WHEN p."notnull" = 1 OR p.pk > 0 THEN 'NO' ELSE 'YES' END AS is_nullable
 FROM sqlite_master m JOIN pragma_table_info(m.name) p WHERE ` + own + ` ORDER BY m.name, p.cid`,
		Keys: `SELECT '' AS schema_name, m.name AS table_name, p.name AS column_name, 'primary' AS key_kind, '' AS ref_table, '' AS ref_column
 FROM sqlite_master m JOIN pragma_table_info(m.name) p WHERE p.pk > 0 AND ` + own + `
 UNION ALL SELECT '', m.name, f."from", 'foreign', f."table", COALESCE(f."to", '')
 FROM sqlite_master m JOIN pragma_foreign_key_list(m.name) f WHERE ` + own + `
 UNION ALL SELECT '', m.name, c.name, CASE WHEN i."unique" = 1 THEN 'unique' ELSE 'index' END, '', ''
 FROM sqlite_master m JOIN pragma_index_list(m.name) i JOIN pragma_index_info(i.name) c WHERE i.origin <> 'pk' AND ` + own,
	}
}

func postgresCatalog() CatalogStatements {
	const own = `n.nspname NOT IN ('pg_catalog','information_schema') AND n.nspname NOT LIKE 'pg\_%' AND c.relkind IN ('r','p','v','m','f') AND NOT c.relispartition`
	const from = ` FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace`
	return CatalogStatements{
		Tables: `SELECT n.nspname AS schema_name, c.relname AS table_name, CASE WHEN c.relkind IN ('v','m') THEN 'view' ELSE 'table' END AS kind,
 c.reltuples::bigint AS row_estimate` + from + ` WHERE ` + own + ` ORDER BY 1, 2`,
		Columns: `SELECT n.nspname AS schema_name, c.relname AS table_name, a.attname AS column_name,
 pg_catalog.format_type(a.atttypid, a.atttypmod) AS data_type, CASE WHEN a.attnotnull THEN 'NO' ELSE 'YES' END AS is_nullable` + from + `
 JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped WHERE ` + own + ` ORDER BY 1, 2, a.attnum`,
		Keys: `SELECT n.nspname AS schema_name, c.relname AS table_name, a.attname AS column_name,
 CASE k.contype WHEN 'p' THEN 'primary' WHEN 'f' THEN 'foreign' ELSE 'unique' END AS key_kind,
 COALESCE(t.relname, '') AS ref_table, COALESCE(r.attname, '') AS ref_column` + from + `
 JOIN pg_catalog.pg_constraint k ON k.conrelid = c.oid AND k.contype IN ('p','f','u')
 CROSS JOIN LATERAL unnest(k.conkey, k.confkey) AS u(col, ref)
 JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum = u.col
 LEFT JOIN pg_catalog.pg_class t ON t.oid = k.confrelid
 LEFT JOIN pg_catalog.pg_attribute r ON r.attrelid = k.confrelid AND r.attnum = u.ref WHERE ` + own + `
 UNION ALL SELECT n.nspname, c.relname, a.attname, 'index', '', ''` + from + `
 JOIN pg_catalog.pg_index i ON i.indrelid = c.oid AND NOT i.indisprimary
 JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum = ANY(i.indkey) WHERE ` + own,
	}
}

func mysqlCatalog() CatalogStatements {
	return CatalogStatements{
		Tables: `SELECT table_schema AS schema_name, table_name AS table_name, CASE WHEN table_type = 'VIEW' THEN 'view' ELSE 'table' END AS kind,
 COALESCE(table_rows, -1) AS row_estimate FROM information_schema.tables WHERE table_schema = DATABASE() ORDER BY table_name`,
		Columns: `SELECT table_schema AS schema_name, table_name AS table_name, column_name AS column_name, column_type AS data_type,
 is_nullable AS is_nullable FROM information_schema.columns WHERE table_schema = DATABASE() ORDER BY table_name, ordinal_position`,
		Keys: `SELECT table_schema AS schema_name, table_name AS table_name, column_name AS column_name,
 CASE WHEN constraint_name = 'PRIMARY' THEN 'primary' WHEN referenced_table_name IS NOT NULL THEN 'foreign' ELSE 'unique' END AS key_kind,
 COALESCE(referenced_table_name, '') AS ref_table, COALESCE(referenced_column_name, '') AS ref_column
 FROM information_schema.key_column_usage WHERE table_schema = DATABASE()
 UNION ALL SELECT table_schema, table_name, column_name, 'index', '', '' FROM information_schema.statistics
 WHERE table_schema = DATABASE() AND index_name <> 'PRIMARY'`,
	}
}

// QuoteName writes a schema and a table as the driver quotes names; the schema may be "".
func QuoteName(driver, schema, table string) string {
	q := `"`
	if driver == model.DriverMySQL || driver == model.DriverMariaDB {
		q = "`"
	}
	quote := func(s string) string { return q + strings.ReplaceAll(s, q, q+q) + q }
	if schema == "" {
		return quote(table)
	}
	return quote(schema) + "." + quote(table)
}

// CountStatement counts the rows of each table, for a store that keeps no estimate.
func CountStatement(driver string, names []string) string {
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = "SELECT " + strconv.Itoa(i) + " AS table_number, COUNT(*) AS row_count FROM " + QuoteName(driver, "", n)
	}
	return strings.Join(parts, " UNION ALL ")
}

// AssembleCatalog puts the rows of the three catalog queries together.
func AssembleCatalog(tables, columns, keys []map[string]any) []CatalogTable {
	out := make([]CatalogTable, 0, len(tables))
	at := map[string]int{}
	for _, r := range tables {
		t := CatalogTable{Schema: catalogText(r["schema_name"]), Name: catalogText(r["table_name"]), View: catalogText(r["kind"]) == "view", Rows: catalogNumber(r["row_estimate"])}
		at[t.Schema+"\x00"+t.Name] = len(out)
		out = append(out, t)
	}
	for _, r := range columns {
		if i, ok := at[catalogText(r["schema_name"])+"\x00"+catalogText(r["table_name"])]; ok {
			out[i].Columns = append(out[i].Columns, CatalogColumn{Name: catalogText(r["column_name"]), Type: strings.ToLower(catalogText(r["data_type"])), Nullable: catalogText(r["is_nullable"]) == "YES"})
		}
	}
	for _, r := range keys {
		i, ok := at[catalogText(r["schema_name"])+"\x00"+catalogText(r["table_name"])]
		if !ok {
			continue
		}
		name := catalogText(r["column_name"])
		if j := slices.IndexFunc(out[i].Columns, func(c CatalogColumn) bool { return c.Name == name }); j >= 0 {
			markKey(&out[i].Columns[j], catalogText(r["key_kind"]), catalogText(r["ref_table"]), catalogText(r["ref_column"]))
		}
	}
	return out
}

func markKey(c *CatalogColumn, kind, table, column string) {
	switch kind {
	case "primary":
		c.Primary = true
	case "unique":
		c.Unique = true
	case "index":
		c.Index = true
	case "foreign":
		c.References = table
		if column != "" {
			c.References += "." + column
		}
	}
}

func catalogText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	}
	return fmt.Sprint(v)
}

func catalogNumber(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return -1
		}
		return n
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return -1
		}
		return n
	}
	return -1
}
