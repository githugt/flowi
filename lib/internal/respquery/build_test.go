// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

const (
	orderBody = `[{"id":"o1","user_id":1,"total":30,"paid":true,"order":"a'b"},{"id":"o2","user_id":2,"total":12,"paid":false,"order":"100%"},{"id":"o3","user_id":1,"total":5,"paid":true,"order":""}]`
	userBody  = `{"data":[{"id":1,"name":"Ada"},{"id":2,"name":"Bob"}]}`
)

// ask builds the question and runs it, giving the statement and the rows as text.
func ask(t *testing.T, q Question) (string, string) {
	t.Helper()
	sources := []Source{{Name: "orders", Body: orderBody}, {Name: "users", Body: userBody}}
	_, infos, err := Tables(sources)
	if err != nil {
		t.Fatal(err)
	}
	statement, err := SQL(q, infos)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), ModeSQL, sources, statement, 100)
	if err != nil {
		t.Fatalf("%v\n%s", err, statement)
	}
	return statement, fmt.Sprint(res.Columns, res.Rows)
}

func TestSQL_Given_choices_When_built_Then_the_statement_runs_and_gives_those_rows(t *testing.T) {
	// Before: a question could only be written, which needs SQL and the column names by heart.
	cases := map[string]struct {
		q    Question
		want string
	}{
		"everything":      {Question{From: "users"}, "[id name] [[1 Ada] [2 Bob]]"},
		"a condition":     {Question{From: "orders", Where: []Condition{{"orders.total", OpGreater, "10"}}, Show: []Show{{"", "orders.id"}}}, "[id] [[o1] [o2]]"},
		"a true or false": {Question{From: "orders", Where: []Condition{{"orders.paid", OpIs, "false"}}, Show: []Show{{"", "orders.id"}}}, "[id] [[o2]]"},
		"an empty one":    {Question{From: "orders", Where: []Condition{{"orders.order", OpEmpty, ""}}, Show: []Show{{"", "orders.id"}}}, "[id] [[o3]]"},
		"a total by group": {Question{From: "orders", GroupBy: []string{"orders.user_id"}, Show: []Show{{"sum", "orders.total"}}},
			"[user_id sum_total] [[1 35] [2 12]]"},
		"a plain column beside a count groups it": {Question{From: "orders", Show: []Show{{"", "orders.user_id"}, {"count", ""}}, SortBy: "user_id"}, "[user_id count] [[1 2] [2 1]]"},
		"a join": {Question{From: "orders", Joins: []Join{{"users", "orders.user_id", "id"}}, GroupBy: []string{"users.name"}, Show: []Show{{"sum", "orders.total"}}, SortBy: "sum_total"},
			"[users_name sum_total] [[Bob 12] [Ada 35]]"},
	}
	for name, c := range cases {
		statement, got := ask(t, c.q)
		if got != c.want {
			t.Errorf("%s: got %s, want %s\n%s", name, got, c.want, statement)
		}
	}
}

func TestSQL_Given_values_that_look_like_SQL_Then_they_stay_values(t *testing.T) {
	for _, value := range []string{`a'b`, `' OR '1'='1`, `x'; DROP TABLE orders; --`} {
		statement, got := ask(t, Question{From: "orders", Where: []Condition{{"orders.order", OpIs, value}}, Show: []Show{{"", "orders.id"}}})
		if want := map[bool]string{true: "[id] [[o1]]", false: "[id] []"}[value == `a'b`]; got != want {
			t.Errorf("%q: %s\n%s", value, got, statement)
		}
	}
	statement, got := ask(t, Question{From: "orders", Where: []Condition{{"orders.order", OpContains, "0%"}}, Show: []Show{{"", "orders.id"}}})
	if got != "[id] [[o2]]" {
		t.Errorf("a %% is a %%: %s\n%s", got, statement)
	}
}

func TestSQL_Given_parts_that_are_not_filled_in_or_no_longer_there_Then_they_are_left_out(t *testing.T) {
	statement, _ := ask(t, Question{From: "users", Joins: []Join{{Table: "orders"}}, Where: []Condition{{"users.gone", OpIs, "x"}, {"users.name", OpIs, ""}, {"orders.total", OpGreater, "1"}},
		GroupBy: []string{""}, Show: []Show{{"sum", ""}}, SortBy: "gone"})

	if statement != "SELECT *\nFROM users" {
		t.Errorf("statement:\n%s", statement)
	}
	if _, err := SQL(Question{}, nil); err == nil || !strings.Contains(err.Error(), "start from") {
		t.Errorf("err = %v", err)
	}
}

func TestSuggestJoin_Given_two_tables_Then_the_key_that_names_the_other_is_chosen(t *testing.T) {
	orders, users := TableInfo{Name: "list_orders", Columns: []string{"id", "user_id"}}, TableInfo{Name: "list_users", Columns: []string{"id", "name"}}

	left, right, ok := SuggestJoin(orders, users)
	back, col, ok2 := SuggestJoin(users, orders)

	if !ok || left != "list_orders.user_id" || right != "id" || !ok2 || back != "list_users.id" || col != "user_id" {
		t.Errorf("%s=%s %v; %s=%s %v", left, right, ok, back, col, ok2)
	}
	if _, _, ok := SuggestJoin(TableInfo{Name: "a", Columns: []string{"x"}}, TableInfo{Name: "b", Columns: []string{"y"}}); ok {
		t.Error("nothing in common was joined")
	}
}

func TestSQL_Given_columns_named_like_words_of_SQL_Then_they_are_read_as_columns(t *testing.T) {
	// Before: current_date was written bare, and SQLite answered with today's date in place of the data.
	body := `[{"current_date":"a","current_time":"b","current_timestamp":"c","indexed":"d","returning":"e","deferrable":"f","autoincrement":"g","filter":"h"}]`
	sources := []Source{{Name: "r", Body: body}}
	_, infos, err := Tables(sources)
	if err != nil {
		t.Fatal(err)
	}
	var show []Show
	for _, c := range infos[0].Columns {
		show = append(show, Show{Column: "r." + c})
	}

	statement, err := SQL(Question{From: "r", Show: show}, infos)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Run(t.Context(), ModeSQL, sources, statement, 10)

	if err != nil || len(got.Rows) != 1 {
		t.Fatalf("%v %+v\n%s", err, got, statement)
	}
	for i, c := range infos[0].Columns {
		if v := fmt.Sprint(got.Rows[0][i]); v != string(body[strings.Index(body, `"`+c+`":"`)+len(c)+4]) {
			t.Errorf("%s came back as %q\n%s", c, v, statement)
		}
	}
}
