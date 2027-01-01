// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"slices"
	"strings"
)

// Read is SQL the other way round: the question a statement asks, when it is one that SQL writes. It answers false for
// anything else (a LIMIT, an OR, another join), because the choices could not say it without changing its meaning.
//
// The proof is the round trip: the question read is written out again and compared, token by token, with the statement.
func Read(statement string, tables []TableInfo) (Question, bool) {
	toks := lex(statement)
	if n := len(toks); n > 0 && toks[n-1].punct(";") {
		toks = toks[:n-1]
	}
	r := &reader{toks: toks, tables: tables}
	q, ok := r.question()
	if !ok {
		return Question{}, false
	}
	// What SQL adds by itself (a group's count, its order) is left unsaid where the statement comes out the same.
	shows := [][]Show{q.Show}
	if len(q.GroupBy) > 0 && len(q.Show) > 0 && q.Show[0].Func == "count" {
		shows = [][]Show{q.Show[1:], q.Show}
	}
	sorts := []string{q.SortBy}
	if q.SortBy != "" && len(q.GroupBy) > 0 && q.Descending {
		sorts = []string{"", q.SortBy}
	}
	for _, show := range shows {
		for _, sortBy := range sorts {
			candidate := q
			candidate.Show, candidate.SortBy, candidate.Descending = show, sortBy, sortBy != "" && q.Descending
			if len(show) == 0 {
				candidate.Show = nil
			}
			written, err := SQL(candidate, tables)
			if err == nil && sameStatement(lex(written), toks, q.SortBy == "") {
				return candidate, true
			}
		}
	}
	return Question{}, false
}

// sameStatement compares two statements token by token, a name whatever its case or quotes. With unordered, the order
// SQL gives a group by itself may be missing from the statement.
func sameStatement(written, given []token, unordered bool) bool {
	if n := len(written); unordered && n > len(given) && n >= 4 && written[n-4].word("ORDER") && written[n-1].word("DESC") {
		written = written[:n-4]
	}
	return slices.EqualFunc(written, given, func(a, b token) bool {
		if a.kind != b.kind {
			return false
		}
		if a.kind == tokWord {
			return strings.EqualFold(a.text, b.text)
		}
		return a.text == b.text
	})
}

// reader walks the tokens of a statement of the shape SQL writes.
type reader struct {
	toks   []token
	at     int
	tables []TableInfo
	used   []TableInfo // the tables of the statement, known once FROM and the joins are read
}

type ref struct{ table, name string }

func (r *reader) peek() token {
	if r.at < len(r.toks) {
		return r.toks[r.at]
	}
	return token{}
}

func (r *reader) take(words ...string) bool {
	for i, w := range words {
		if r.at+i >= len(r.toks) || (!r.toks[r.at+i].word(w) && !r.toks[r.at+i].punct(w)) {
			return false
		}
	}
	r.at += len(words)
	return true
}

func (r *reader) name() (string, bool) {
	t := r.peek()
	if t.kind != tokWord {
		return "", false
	}
	r.at++
	return t.text, true
}

// ref reads "column" or "table.column".
func (r *reader) ref() (ref, bool) {
	first, ok := r.name()
	if !ok {
		return ref{}, false
	}
	if !r.take(".") {
		return ref{name: first}, true
	}
	second, ok := r.name()
	return ref{table: first, name: second}, ok
}

func (r *reader) table(name string) (TableInfo, bool) {
	i := slices.IndexFunc(r.tables, func(t TableInfo) bool { return strings.EqualFold(t.Name, name) })
	if i < 0 {
		return TableInfo{}, false
	}
	return r.tables[i], true
}

// full names a column as a question does, "table.column".
func (r *reader) full(c ref) (string, bool) {
	for _, t := range r.used {
		if c.table != "" && !strings.EqualFold(c.table, t.Name) {
			continue
		}
		if i := slices.IndexFunc(t.Columns, func(col string) bool { return strings.EqualFold(col, c.name) }); i >= 0 {
			return t.Name + "." + t.Columns[i], true
		}
	}
	return "", false
}

type item struct {
	function string // "" for a column as it is
	column   ref
}

func (r *reader) items() (items []item, star, ok bool) {
	for {
		switch t := r.peek(); {
		case r.take("*"):
			star = true
		case t.kind == tokWord && r.at+2 < len(r.toks) && r.toks[r.at+1].punct(".") && r.toks[r.at+2].punct("*"):
			r.at += 3
			star = true
		case t.kind == tokWord && r.at+1 < len(r.toks) && r.toks[r.at+1].punct("("):
			r.at += 2
			it := item{function: strings.ToLower(t.text)}
			if it.function == "count" {
				if !r.take("*", ")") {
					return nil, false, false
				}
			} else {
				c, found := r.ref()
				if !found || !r.take(")") {
					return nil, false, false
				}
				it.column = c
			}
			if !slices.Contains([]string{"count", "sum", "avg", "min", "max"}, it.function) || !r.take("AS") {
				return nil, false, false
			}
			if _, named := r.name(); !named {
				return nil, false, false
			}
			items = append(items, it)
		default:
			c, found := r.ref()
			if !found {
				return nil, false, false
			}
			if r.take("AS") {
				if _, named := r.name(); !named {
					return nil, false, false
				}
			}
			items = append(items, item{column: c})
		}
		if !r.take(",") {
			return items, star, true
		}
	}
}

func (r *reader) question() (Question, bool) {
	var q Question
	if !r.take("SELECT") {
		return q, false
	}
	items, star, ok := r.items()
	if !ok || !r.take("FROM") {
		return q, false
	}
	from, ok := r.name()
	if !ok {
		return q, false
	}
	first, ok := r.table(from)
	if !ok {
		return q, false
	}
	q.From, r.used = first.Name, []TableInfo{first}
	for r.take("LEFT", "JOIN") {
		j, ok := r.join()
		if !ok {
			return q, false
		}
		q.Joins = append(q.Joins, j)
	}
	if r.take("WHERE") {
		for {
			c, ok := r.condition()
			if !ok {
				return q, false
			}
			q.Where = append(q.Where, c)
			if !r.take("AND") {
				break
			}
		}
	}
	if r.take("GROUP", "BY") {
		for {
			c, ok := r.ref()
			if !ok {
				return q, false
			}
			full, ok := r.full(c)
			if !ok {
				return q, false
			}
			q.GroupBy = append(q.GroupBy, full)
			if !r.take(",") {
				break
			}
		}
	}
	if r.take("ORDER", "BY") {
		if q.SortBy, ok = r.name(); !ok {
			return q, false
		}
		if q.Descending = r.take("DESC"); !q.Descending {
			r.take("ASC")
		}
	}
	if r.at != len(r.toks) {
		return q, false
	}
	summed := len(q.GroupBy) > 0 || slices.ContainsFunc(items, func(i item) bool { return i.function != "" })
	for _, it := range items {
		if it.function == "count" {
			q.Show = append(q.Show, Show{Func: "count"})
			continue
		}
		if star || (summed && it.function == "") { // the group's own columns come from GROUP BY
			continue
		}
		full, ok := r.full(it.column)
		if !ok {
			return q, false
		}
		q.Show = append(q.Show, Show{Func: it.function, Column: full})
	}
	return q, true
}

// join reads "other ON other.column = table.column".
func (r *reader) join() (Join, bool) {
	name, ok := r.name()
	if !ok {
		return Join{}, false
	}
	other, ok := r.table(name)
	if !ok || !r.take("ON") {
		return Join{}, false
	}
	right, ok := r.ref()
	if !ok || !r.take("=") {
		return Join{}, false
	}
	left, ok := r.ref()
	if !ok {
		return Join{}, false
	}
	full, ok := r.full(left)
	if !ok {
		return Join{}, false
	}
	i := slices.IndexFunc(other.Columns, func(c string) bool { return strings.EqualFold(c, right.name) })
	if i < 0 {
		return Join{}, false
	}
	r.used = append(r.used, other)
	return Join{Table: other.Name, Left: full, Right: other.Columns[i]}, true
}

func (r *reader) condition() (Condition, bool) {
	grouped := r.take("(")
	c, ok := r.ref()
	if !ok {
		return Condition{}, false
	}
	full, ok := r.full(c)
	if !ok {
		return Condition{}, false
	}
	cond := Condition{Column: full}
	if grouped { // empty and present are each written as two tests
		switch {
		case r.take("IS", "NULL", "OR"):
			cond.Op = OpEmpty
		case r.take("IS", "NOT", "NULL", "AND"):
			cond.Op = OpPresent
		default:
			return Condition{}, false
		}
		if _, ok := r.ref(); !ok || (!r.take("=") && !r.take("<>")) {
			return Condition{}, false
		}
		r.at++ // the empty string
		return cond, r.take(")")
	}
	switch {
	case r.take("IS", "NOT"):
		cond.Op = OpIsNot
	case r.take("="):
		cond.Op = OpIs
	case r.take(">"):
		cond.Op = OpGreater
	case r.take(">="):
		cond.Op = OpAtLeast
	case r.take("<"):
		cond.Op = OpLess
	case r.take("<="):
		cond.Op = OpAtMost
	case r.take("LIKE"):
		cond.Op = OpContains
	default:
		return Condition{}, false
	}
	negative := r.take("-")
	t := r.peek()
	r.at++
	switch {
	case cond.Op == OpContains:
		if t.kind != tokString || len(t.text) < 2 {
			return Condition{}, false
		}
		cond.Value = t.text[1 : len(t.text)-1]
		if r.take("ESCAPE") {
			r.at++
			cond.Value = strings.NewReplacer(`\\`, `\`, `\%`, `%`, `\_`, `_`).Replace(cond.Value)
		}
	case t.kind == tokNumber && negative:
		cond.Value = "-" + t.text
	case t.kind == tokString, t.kind == tokNumber:
		cond.Value = t.text
	case t.word("TRUE"), t.word("FALSE"):
		cond.Value = strings.ToLower(t.text)
	default:
		return Condition{}, false
	}
	return cond, true
}
