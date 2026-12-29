// SPDX-License-Identifier: Apache-2.0

package dataset

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func orders() []Table {
	return []Table{
		{Name: "orders", Columns: []string{"id", "user_id", "total"}, Rows: [][]any{{1, 10, 5.5}, {2, 11, 20.0}, {3, 10, 4.5}}},
		{Name: "users", Columns: []string{"id", "name"}, Rows: [][]any{{10, "Ada"}, {11, "Grace"}}},
	}
}

func TestQueryTables_Given_two_tables_When_joined_and_summed_Then_the_rows_come_back_typed(t *testing.T) {
	// Before: SQL over rows existed only for files on disk, not for the rows of a response just received.
	res, err := QueryTables(t.Context(), orders(), Query{Statement: "SELECT u.name AS name, SUM(o.total) AS total FROM orders o JOIN users u ON u.id = o.user_id GROUP BY u.name ORDER BY u.name"})

	if err != nil {
		t.Fatal(err)
	}
	if len(res.Columns) != 2 || res.Columns[1] != "total" || len(res.Rows) != 2 || res.Rows[0][0] != "Ada" || res.Rows[0][1] != 10.0 || res.Rows[1][1] != 20.0 {
		t.Fatalf("result %+v", res)
	}
}

func TestQueryTables_Given_a_statement_that_writes_Then_it_is_refused_and_the_tables_are_untouched(t *testing.T) {
	for _, stmt := range []string{"DELETE FROM orders", "DROP TABLE users", "INSERT INTO users VALUES (1, 'x')", "UPDATE orders SET total = 0"} {
		if _, err := QueryTables(t.Context(), orders(), Query{Statement: stmt}); err == nil {
			t.Errorf("%q was run", stmt)
		}
	}
}

func TestQueryTables_Given_a_write_hidden_where_the_check_cannot_see_it_Then_the_database_still_refuses(t *testing.T) {
	// A pragma is not a statement the read-only check names, but query_only is set on the database too.
	_, err := QueryTables(t.Context(), orders(), Query{Statement: "WITH x AS (SELECT 1) SELECT * FROM x; PRAGMA query_only = 0"})

	if err == nil {
		t.Fatal("a second statement was run")
	}
}

func TestQueryTables_Given_unsafe_names_Then_they_become_table_names_and_a_clash_is_an_error(t *testing.T) {
	res, err := QueryTables(t.Context(), []Table{{Name: "GET /orders", Columns: []string{"a b"}, Rows: [][]any{{"x"}}}}, Query{Statement: `SELECT "a b" FROM GET__orders`})
	_, clash := QueryTables(t.Context(), []Table{{Name: "a-b", Columns: []string{"x"}}, {Name: "a_b", Columns: []string{"x"}}}, Query{Statement: "SELECT 1"})
	_, none := QueryTables(t.Context(), []Table{{Name: "t"}}, Query{Statement: "SELECT 1"})

	if err != nil || len(res.Rows) != 1 || res.Rows[0][0] != "x" {
		t.Errorf("unsafe name: %+v %v", res, err)
	}
	if clash == nil || !strings.Contains(clash.Error(), "two tables are called") {
		t.Errorf("clash: %v", clash)
	}
	if none == nil || !strings.Contains(none.Error(), "no columns") {
		t.Errorf("no columns: %v", none)
	}
}

func TestQueryTables_Given_more_rows_than_the_limit_Then_it_stops_and_says_so(t *testing.T) {
	res, err := QueryTables(t.Context(), orders(), Query{Statement: "SELECT * FROM orders", Limit: 2})

	if err != nil || len(res.Rows) != 2 || !res.Truncated {
		t.Fatalf("result %+v %v", res, err)
	}
}

func TestQueryTables_Given_a_cancelled_context_Then_it_returns_the_error_not_rows(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := QueryTables(ctx, orders(), Query{Statement: "SELECT * FROM orders"})

	if err == nil || errors.Is(err, ErrUnknownDriver) {
		t.Fatalf("error %v", err)
	}
}
