// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The kinds of a column, which say what can be done with it.
const (
	KindNumber = "number"
	KindBool   = "bool"
	KindText   = "text"
)

// The tests a condition can make.
const (
	OpIs       = "is"
	OpIsNot    = "is_not"
	OpContains = "contains"
	OpGreater  = "gt"
	OpAtLeast  = "ge"
	OpLess     = "lt"
	OpAtMost   = "le"
	OpEmpty    = "empty"
	OpPresent  = "present"
)

// Question is a query put together from choices rather than written: what is asked of which table. A column is named
// "table.column".
type Question struct {
	From       string
	Joins      []Join
	Where      []Condition // all of them hold
	GroupBy    []string
	Show       []Show // nothing: every column
	SortBy     string // a column of the answer; "" for the default
	Descending bool
}

// Join adds another table: the rows where its column Right equals the column Left ("table.column") of one already there.
type Join struct {
	Table string
	Left  string
	Right string // a column of Table, without the table's name
}

// Condition keeps the rows whose Column passes Op against Value.
type Condition struct {
	Column string
	Op     string
	Value  string
}

// Show is one column of the answer: a column as it is (Func ""), or one of count, sum, avg, min and max over it.
type Show struct {
	Func   string
	Column string
}

// SQL writes the question as a statement over the tables. A part that is not filled in yet (a condition with no value, a
// join with no columns) or that names something that is no longer there is left out.
func SQL(q Question, tables []TableInfo) (string, error) {
	b := &builder{tables: map[string]TableInfo{}, used: []string{q.From}}
	for _, t := range tables {
		b.tables[t.Name] = t
	}
	if _, ok := b.tables[q.From]; !ok {
		return "", errors.New("choose a response to start from")
	}
	var joins []string
	for _, j := range q.Joins {
		other, ok := b.tables[j.Table]
		left, _, found := b.column(j.Left)
		if !ok || !found || slices.Contains(b.used, j.Table) || !slices.Contains(other.Columns, j.Right) {
			continue
		}
		b.used = append(b.used, j.Table)
		joins = append(joins, "LEFT JOIN "+ident(j.Table)+" ON "+ident(j.Table)+"."+ident(j.Right)+" = "+ident(left.table)+"."+ident(left.name))
	}
	b.qualify = len(b.used) > 1

	var where []string
	for _, c := range q.Where {
		if text := b.condition(c); text != "" {
			where = append(where, text)
		}
	}

	var fields, outputs, groups []string
	var aggregates []string
	group := func(ref string) bool {
		c, _, ok := b.column(ref)
		if !ok || slices.Contains(groups, b.written(c)) {
			return false
		}
		groups = append(groups, b.written(c))
		fields, outputs = append(fields, b.selected(c)), append(outputs, b.output(c))
		return true
	}
	for _, ref := range q.GroupBy {
		group(ref)
	}
	// A column shown beside a total is one the total is made for. These come first, as what the totals are of.
	if len(groups) > 0 || slices.ContainsFunc(q.Show, func(s Show) bool { return s.Func != "" }) {
		for _, s := range q.Show {
			if s.Func == "" {
				group(s.Column)
			}
		}
	}
	var plain []string
	for _, s := range q.Show {
		switch s.Func {
		case "":
			plain = append(plain, s.Column)
		case "count":
			aggregates = append(aggregates, "count")
			fields, outputs = append(fields, "COUNT(*) AS count"), append(outputs, "count")
		case "sum", "avg", "min", "max":
			c, _, ok := b.column(s.Column)
			if !ok {
				continue
			}
			name := s.Func + "_" + b.output(c)
			aggregates = append(aggregates, name)
			fields, outputs = append(fields, strings.ToUpper(s.Func)+"("+b.written(c)+") AS "+ident(name)), append(outputs, name)
		default:
			return "", fmt.Errorf("%q is not a way to sum up a column", s.Func)
		}
	}
	grouped := len(groups) > 0 || len(aggregates) > 0
	if !grouped {
		for _, ref := range plain {
			if c, _, ok := b.column(ref); ok {
				fields, outputs = append(fields, b.selected(c)), append(outputs, b.output(c))
			}
		}
	}
	if grouped && len(aggregates) == 0 {
		aggregates = append(aggregates, "count")
		fields, outputs = append(fields, "COUNT(*) AS count"), append(outputs, "count")
	}
	if len(fields) == 0 {
		fields, outputs = b.everything()
	}

	lines := []string{"SELECT " + strings.Join(fields, ", "), "FROM " + ident(q.From)}
	lines = append(lines, joins...)
	if len(where) > 0 {
		lines = append(lines, "WHERE "+strings.Join(where, " AND "))
	}
	if len(groups) > 0 {
		lines = append(lines, "GROUP BY "+strings.Join(groups, ", "))
	}
	switch {
	case q.SortBy != "" && slices.Contains(outputs, q.SortBy):
		direction := ""
		if q.Descending {
			direction = " DESC"
		}
		lines = append(lines, "ORDER BY "+ident(q.SortBy)+direction)
	case len(groups) > 0: // the biggest first is what a total is usually asked for
		lines = append(lines, "ORDER BY "+ident(aggregates[0])+" DESC")
	}
	return strings.Join(lines, "\n"), nil
}

type builder struct {
	tables  map[string]TableInfo
	used    []string // the tables in the statement, the first it is from
	qualify bool     // columns are written with their table: there is more than one
}

type column struct{ table, name string }

// column finds "table.column" among the tables of the statement, and says its kind.
func (b *builder) column(ref string) (column, string, bool) {
	for _, name := range b.used {
		rest, ok := strings.CutPrefix(ref, name+".")
		if !ok {
			continue
		}
		t := b.tables[name]
		if i := slices.Index(t.Columns, rest); i >= 0 {
			kind := KindText
			if i < len(t.Kinds) {
				kind = t.Kinds[i]
			}
			return column{name, rest}, kind, true
		}
	}
	return column{}, "", false
}

func (b *builder) written(c column) string {
	if b.qualify {
		return ident(c.table) + "." + ident(c.name)
	}
	return ident(c.name)
}

// output is what the column is called in the answer: a joined table's columns carry its name.
func (b *builder) output(c column) string {
	if c.table != b.used[0] {
		return c.table + "_" + c.name
	}
	return c.name
}

func (b *builder) selected(c column) string {
	if name := b.output(c); name != c.name {
		return b.written(c) + " AS " + ident(name)
	}
	return b.written(c)
}

// everything is every column of every table: SELECT * for one, and the joined ones under their table's name.
func (b *builder) everything() (fields, outputs []string) {
	if !b.qualify {
		return []string{"*"}, b.tables[b.used[0]].Columns
	}
	fields = []string{ident(b.used[0]) + ".*"}
	outputs = slices.Clone(b.tables[b.used[0]].Columns)
	for _, name := range b.used[1:] {
		for _, col := range b.tables[name].Columns {
			c := column{name, col}
			fields, outputs = append(fields, b.selected(c)), append(outputs, b.output(c))
		}
	}
	return fields, outputs
}

var numberText = regexp.MustCompile(`^-?\d+(\.\d+)?([eE][+-]?\d+)?$`)

func (b *builder) condition(cond Condition) string {
	c, kind, ok := b.column(cond.Column)
	if !ok {
		return ""
	}
	col := b.written(c)
	switch cond.Op {
	case OpEmpty:
		return "(" + col + " IS NULL OR " + col + " = '')"
	case OpPresent:
		return "(" + col + " IS NOT NULL AND " + col + " <> '')"
	}
	value := strings.ReplaceAll(cond.Value, "\x00", "")
	if value == "" {
		return ""
	}
	literal := text(value)
	switch {
	case kind == KindNumber && numberText.MatchString(strings.TrimSpace(value)):
		literal = strings.TrimSpace(value)
	case kind == KindBool && (strings.EqualFold(value, "true") || strings.EqualFold(value, "false")):
		literal = strings.ToUpper(value)
	}
	switch cond.Op {
	case OpIs:
		return col + " = " + literal
	case OpIsNot:
		return col + " IS NOT " + literal
	case OpGreater:
		return col + " > " + literal
	case OpAtLeast:
		return col + " >= " + literal
	case OpLess:
		return col + " < " + literal
	case OpAtMost:
		return col + " <= " + literal
	case OpContains:
		if strings.ContainsAny(value, `%_\`) {
			escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
			return col + " LIKE " + text("%"+escaped+"%") + ` ESCAPE '\'`
		}
		return col + " LIKE " + text("%"+value+"%")
	}
	return ""
}

// text is a value as SQL text.
func text(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

var plainName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// reserved are SQLite's words that cannot stand bare as a name.
var reserved = strings.Fields("add all alter and as asc autoincrement between by case cast check collate column commit constraint create cross current_date current_time current_timestamp default deferrable delete desc distinct drop else end escape except exists filter for foreign from full group having in index indexed inner insert intersect into is isnull join left like limit natural no not notnull null of offset on or order outer primary references returning right rollback row select set table then to transaction union unique update using values when where window with") //nolint:gochecknoglobals // a fixed list, never changed

// ident is a name as SQL reads it: bare when it can be, which keeps the statement easy to read, else quoted.
func ident(name string) string {
	if plainName.MatchString(name) && !slices.Contains(reserved, strings.ToLower(name)) {
		return name
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// SuggestJoin finds the columns two tables are most likely joined on: a key of one that names the other (user_id and
// id), else a column both have. left is "table.column" of from, right a column of other.
func SuggestJoin(from, other TableInfo) (left, right string, ok bool) {
	singular := func(name string) []string {
		words := strings.Split(strings.ToLower(name), "_")
		out := make([]string, 0, len(words))
		for _, w := range words {
			out = append(out, strings.TrimSuffix(w, "s"))
		}
		return out
	}
	names := func(col, table string) bool {
		base, isKey := strings.CutSuffix(strings.ToLower(col), "_id")
		return isKey && slices.Contains(singular(table), base)
	}
	for _, c := range from.Columns {
		if names(c, other.Name) && slices.Contains(other.Columns, "id") {
			return from.Name + "." + c, "id", true
		}
	}
	for _, c := range other.Columns {
		if names(c, from.Name) && slices.Contains(from.Columns, "id") {
			return from.Name + ".id", c, true
		}
	}
	for _, c := range from.Columns {
		if c != "id" && slices.Contains(other.Columns, c) {
			return from.Name + "." + c, c, true
		}
	}
	if slices.Contains(from.Columns, "id") && slices.Contains(other.Columns, "id") {
		return from.Name + ".id", "id", true
	}
	return "", "", false
}
