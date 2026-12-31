// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func readTables() []TableInfo {
	return []TableInfo{
		{Name: "orders", Columns: []string{"id", "user_id", "total", "status", "paid"}, Kinds: []string{KindNumber, KindNumber, KindNumber, KindText, KindBool}},
		{Name: "users", Columns: []string{"id", "name"}, Kinds: []string{KindNumber, KindText}},
	}
}

// Before: a statement could not be turned back into choices, so what was changed in it was lost on the way back.
func TestRead_Given_a_statement_SQL_wrote_When_read_Then_writing_it_again_gives_the_same(t *testing.T) {
	join := []Join{{Table: "users", Left: "orders.user_id", Right: "id"}}
	for _, q := range []Question{
		{From: "orders"},
		{From: "orders", Where: []Condition{{"orders.status", OpIs, "paid"}, {"orders.total", OpGreater, "-5"}, {"orders.paid", OpIsNot, "true"}}},
		{From: "orders", Where: []Condition{{"orders.status", OpContains, "a_b"}, {"orders.id", OpEmpty, ""}, {"orders.total", OpPresent, ""}, {"orders.status", OpAtMost, "it's"}}},
		{From: "orders", GroupBy: []string{"orders.status"}},
		{From: "orders", GroupBy: []string{"orders.status"}, Show: []Show{{Func: "sum", Column: "orders.total"}}},
		{From: "orders", GroupBy: []string{"orders.status"}, SortBy: "status"},
		{From: "orders", Show: []Show{{Func: "count"}, {Func: "max", Column: "orders.total"}}},
		{From: "orders", Show: []Show{{Column: "orders.id"}, {Column: "orders.total"}}, SortBy: "total", Descending: true},
		{From: "orders", Joins: join},
		{From: "orders", Joins: join, GroupBy: []string{"users.name"}, Show: []Show{{Func: "sum", Column: "orders.total"}}},
	} {
		statement, err := SQL(q, readTables())
		if err != nil {
			t.Fatal(err)
		}

		got, ok := Read(statement, readTables())

		if !ok || !reflect.DeepEqual(got, q) {
			t.Errorf("%q\n read %+v %v\n want %+v", statement, got, ok, q)
		}
	}
}

func TestRead_Given_an_edited_statement_When_read_Then_the_edit_is_in_the_question(t *testing.T) {
	got, ok := Read("select * from orders\nwhere status = 'refunded' and total >= 10;", readTables())
	want := []Condition{{"orders.status", OpIs, "refunded"}, {"orders.total", OpAtLeast, "10"}}

	if !ok || !reflect.DeepEqual(got.Where, want) {
		t.Fatalf("%+v %v", got, ok)
	}
	unordered, ok := Read("SELECT status, COUNT(*) AS count FROM orders GROUP BY status", readTables())
	if !ok || unordered.SortBy != "" || len(unordered.Show) != 0 {
		t.Fatalf("a group with no order: %+v %v", unordered, ok)
	}
}

func TestRead_Given_a_statement_the_choices_cannot_say_When_read_Then_it_is_refused(t *testing.T) {
	for _, s := range []string{
		"SELECT * FROM orders LIMIT 2",
		"SELECT * FROM orders WHERE status = 'a' OR total > 1",
		"SELECT * FROM orders WHERE status != 'a'",
		"SELECT * FROM orders WHERE total > '5'",
		"SELECT DISTINCT status FROM orders",
		"SELECT * FROM orders JOIN users ON users.id = orders.user_id",
		"SELECT COUNT(*) AS n FROM orders",
		"SELECT * FROM missing",
		"",
	} {
		if q, ok := Read(s, readTables()); ok {
			t.Errorf("%q was read as %+v", s, q)
		}
	}
}

// Before: a mistake was the database driver's own words, with no place in the statement and nothing to do about it.
func TestRun_Given_a_statement_with_a_mistake_When_asked_Then_the_problem_says_where_and_how_to_fix_it(t *testing.T) {
	sources := []Source{{Name: "orders", Body: `[{"id":1,"total":5,"status":"paid"}]`}}
	for _, c := range []struct{ statement, at, message, fix string }{
		{"SELECT * FORM orders", "FORM", "not a word", "FROM"},
		{"SELECT totl FROM orders", "totl", `no column called "totl"`, "total"},
		{"SELECT * FROM order", "order", "cannot read", ""},
		{"SELECT * FROM ordres", "ordres", `no table called "ordres"`, "orders"},
		{"SELECT *\nFROM orders\nWHERE status = 'paid", "'paid", "quote", ""},
		{"SELECT COUNT(id FROM orders", "FROM", "cannot read", ""},
		{"SELECT *\nFROM orders\nWHERE total >", ">", "ends before", ""},
		{"SELEC * FROM orders", "SELEC", "Only reading", "SELECT"},
		{"SELECT * FROM orders GROUP status", "status", "cannot read", "BY status"},
		{"SELECT id, , total FROM orders", ",", "cannot read", ""},
		{"SELECT nope(id) FROM orders", "nope", "no function", ""},
	} {
		res, err := Run(context.Background(), "sql", sources, c.statement, 10)

		p := res.Problem
		if err == nil || p == nil || p.Start < 0 {
			t.Errorf("%q: problem %+v error %v", c.statement, p, err)
			continue
		}
		if got := c.statement[p.Start:p.End]; got != c.at || !strings.Contains(p.Message, c.message) || p.Fix != c.fix {
			t.Errorf("%q: at %q message %q fix %q", c.statement, got, p.Message, p.Fix)
		}
	}
}

func TestRun_Given_a_broken_JSONPath_When_asked_Then_the_problem_marks_the_place(t *testing.T) {
	res, err := Run(context.Background(), ModePath, []Source{{Name: "a", Body: `[1]`}}, "$[", 10)

	if err == nil || res.Problem == nil || res.Problem.Start != 2 {
		t.Fatalf("%+v %v", res.Problem, err)
	}
}
