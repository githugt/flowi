// SPDX-License-Identifier: Apache-2.0

// Package respquery asks questions of the body of a response: it finds the list of records in a JSON body, makes a table
// of it, and runs SQL or a JSONPath over one table or several (a join of two responses). Nothing here sends a request or
// reads a file: the bodies are given.
package respquery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/theory/jsonpath"

	"github.com/githugt/flowi/lib/dataset"
)

// Source is one response to ask about: the name it has as a table and its body.
type Source struct {
	Name string
	Body string
}

// Mode says how the statement is read.
const (
	ModeSQL  = "sql"  // SQL over a table for each source
	ModePath = "path" // a JSONPath over the first source's body
)

// ErrNotJSON is returned for a body that is not JSON: there is nothing to make rows of.
var ErrNotJSON = errors.New("the body is not JSON")

// maxDepth is how deep a record is flattened into columns; below it a value is kept as JSON text.
const maxDepth = 4

// listNames are the fields that most often hold a response's list, tried first.
func listNames() []string {
	return []string{"data", "items", "results", "rows", "records", "entries", "content", "values"}
}

// Table makes the table of a body: its list of records, one row each. A top-level list is the table; an object's list is
// found under a field (data, items, results... first, then the first list of records); an object with none is one row.
// A record's nested objects become columns named with underscores (address_city); a list inside a record is kept as JSON
// text. Columns are in the order they first appear. The note says where the rows were found, "" for a top-level list.
func Table(name, body string) (dataset.Table, string, error) {
	root, err := decode(body)
	if err != nil {
		return dataset.Table{}, "", err
	}
	records, note := findRecords(root)
	return tableOf(name, records), note, nil
}

func decode(body string) (any, error) {
	dec := json.NewDecoder(bytes.NewReader([]byte(body)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotJSON, err)
	}
	return plainNumbers(v), nil
}

// plainNumbers turns json.Number into int64 or float64, which SQL and JSONPath both read.
func plainNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		f, _ := x.Float64()
		return f
	case []any:
		for i := range x {
			x[i] = plainNumbers(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = plainNumbers(x[k])
		}
	}
	return v
}

// findRecords is the list of records of a decoded body and where it was found.
func findRecords(root any) ([]any, string) {
	switch x := root.(type) {
	case []any:
		return x, ""
	case map[string]any:
		if list, field := listIn(x); list != nil {
			return list, "from " + field
		}
		return []any{x}, "the body is one record"
	}
	return []any{root}, "the body is one value"
}

// listIn finds the list of records in an object: a preferred field name first, then any field, one level of objects deep.
func listIn(m map[string]any) (list []any, field string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	preferred := listNames()
	ordered := slices.Clone(preferred)
	for _, k := range keys {
		if !slices.Contains(preferred, k) {
			ordered = append(ordered, k)
		}
	}
	for _, k := range ordered {
		switch v := m[k].(type) {
		case []any:
			if len(v) > 0 && isRecords(v) {
				return v, k
			}
		case map[string]any:
			if inner, f := listIn(v); inner != nil && k != "" {
				return inner, k + "." + f
			}
		}
	}
	return nil, ""
}

// isRecords says a list holds objects, the first few of them: a list of numbers is not a table of records.
func isRecords(list []any) bool {
	for _, v := range list[:min(len(list), 3)] {
		if _, ok := v.(map[string]any); !ok {
			return false
		}
	}
	return true
}

func tableOf(name string, records []any) dataset.Table {
	t := dataset.Table{Name: name}
	index := map[string]int{}
	flat := make([]map[string]any, len(records))
	for i, rec := range records {
		flat[i] = map[string]any{}
		flatten("", rec, 0, flat[i], &t.Columns, index)
	}
	if len(t.Columns) == 0 {
		t.Columns = []string{"value"}
		index["value"] = 0
	}
	for _, f := range flat {
		row := make([]any, len(t.Columns))
		for c, col := range t.Columns {
			row[c] = f[col]
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// flatten writes the cells of one record: a nested object is a group of columns, anything else is one.
func flatten(prefix string, v any, depth int, into map[string]any, cols *[]string, index map[string]int) {
	if m, ok := v.(map[string]any); ok && depth < maxDepth && len(m) > 0 {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			name := k
			if prefix != "" {
				name = prefix + "_" + k
			}
			flatten(name, m[k], depth+1, into, cols, index)
		}
		return
	}
	name := prefix
	if name == "" {
		name = "value"
	}
	if _, seen := index[name]; !seen {
		index[name] = len(*cols)
		*cols = append(*cols, name)
	}
	switch x := v.(type) {
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		into[name] = string(b)
	default:
		into[name] = x
	}
}

// Result is what a question gave: the columns and rows, the tables that were there to ask about, and a chart when the
// rows suit one.
type Result struct {
	dataset.Result
	Tables []TableInfo
	Chart  *Chart
	// Problem is what is wrong with the statement, when it could not be run.
	Problem *Problem
}

// TableInfo describes a table the sources made.
type TableInfo struct {
	Name    string
	Columns []string // as SQL knows them
	Kinds   []string // KindNumber, KindBool or KindText, one for each column
	Rows    int
	Note    string // where the rows were found
}

// Tables makes the table of each source and says what is in them.
func Tables(sources []Source) ([]dataset.Table, []TableInfo, error) {
	var tables []dataset.Table
	var infos []TableInfo
	for _, s := range sources {
		t, note, err := Table(s.Name, s.Body)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", s.Name, err)
		}
		tables = append(tables, t)
		name, cols, types := dataset.LoadedColumns(t)
		info := TableInfo{Name: name, Columns: cols, Kinds: make([]string, len(cols)), Rows: len(t.Rows), Note: note}
		for c := range cols {
			info.Kinds[c] = kindOf(t.Rows, c, types[c])
		}
		infos = append(infos, info)
	}
	return tables, infos, nil
}

func kindOf(rows [][]any, c int, sqlType string) string {
	bools := 0
	for _, row := range rows {
		switch row[c].(type) {
		case nil:
		case bool:
			bools++
		default:
			bools = -len(rows) - 1
		}
	}
	switch {
	case bools > 0:
		return KindBool
	case sqlType == "INTEGER" || sqlType == "REAL":
		return KindNumber
	}
	return KindText
}

// Run asks the question. In SQL mode every source is a table named by its Name; in path mode the statement is a JSONPath
// over the first source and the matches are the rows.
func Run(ctx context.Context, mode string, sources []Source, statement string, limit int) (Result, error) {
	if len(sources) == 0 {
		return Result{}, errors.New("choose a response to ask about")
	}
	tables, infos, err := Tables(sources)
	if err != nil {
		return Result{}, err
	}
	var res dataset.Result
	switch mode {
	case ModePath:
		res, err = runPath(sources[0].Body, statement, limit)
	default:
		res, err = dataset.QueryTables(ctx, tables, dataset.Query{Statement: statement, Limit: limit})
	}
	out := Result{Result: res, Tables: infos}
	if err == nil {
		out.Chart = SuggestChart(res)
	} else {
		p := explain(statement, infos, err, func(part string) error {
			if mode == ModePath {
				return nil
			}
			_, perr := dataset.QueryTables(ctx, tables, dataset.Query{Statement: part, Limit: 1})
			return perr
		})
		out.Problem = &p
	}
	return out, err
}

// runPath selects with a JSONPath and makes a table of the matches.
func runPath(body, path string, limit int) (dataset.Result, error) {
	root, err := decode(body)
	if err != nil {
		return dataset.Result{}, err
	}
	p, err := jsonpath.Parse(strings.TrimSpace(path))
	if err != nil {
		return dataset.Result{}, fmt.Errorf("not a JSONPath: %w", err)
	}
	found := []any(p.Select(root))
	// One match that is itself a list of records is the table, as it is for a body.
	if len(found) == 1 {
		if list, ok := found[0].([]any); ok {
			found = list
		}
	}
	t := tableOf("matches", found)
	res := dataset.Result{Columns: t.Columns, Rows: t.Rows}
	if limit > 0 && len(res.Rows) > limit {
		res.Rows, res.Truncated = res.Rows[:limit], true
	}
	return res, nil
}
