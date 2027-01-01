// SPDX-License-Identifier: Apache-2.0

package readonly_test

import (
	"errors"
	"testing"

	"github.com/githugt/flowi/lib/dataset/readonly"
)

func TestCheck_should_accept_statements_that_only_read(t *testing.T) {
	for _, statement := range []string{
		"SELECT 1",
		"select * from users where id = $1",
		"  \n\tSELECT 1;",
		"-- who is in\nSELECT name FROM users",
		"/* all of them */ SELECT * FROM users",
		"WITH t AS (SELECT 1) SELECT * FROM t",
		"VALUES (1), (2)",
		"SHOW TABLES",
		"EXPLAIN SELECT 1",
		"EXPLAIN ANALYZE SELECT * FROM updates WHERE note = 'delete me'",
		"DESCRIBE users",
		"SELECT ';' AS semicolon",
		"SELECT 'it''s' AS quote",
		`SELECT "a;b" FROM t`,
		"SELECT 1 -- trailing; comment",
		// Before: only a space ended the first word, so a newline, tab or CRLF after it was refused.
		"SELECT\n id\nFROM t",
		"SELECT\tid FROM t",
		"SELECT\r\n id FROM t",
		"WITH\n x AS (SELECT 1)\nSELECT * FROM x",
		"WITH t AS (SELECT 'delete me' AS note, updated_at FROM x) SELECT * FROM t",
	} {
		t.Run(statement, func(t *testing.T) {
			err := readonly.Check(statement)

			if err != nil {
				t.Fatalf("refused: %v", err)
			}
		})
	}
}

func TestCheck_should_refuse_anything_that_could_change_data(t *testing.T) {
	cases := []struct {
		statement string
		want      error
	}{
		{"INSERT INTO users VALUES (1)", readonly.ErrNotReadOnly},
		{"update users set name = 'x'", readonly.ErrNotReadOnly},
		{"DELETE FROM users", readonly.ErrNotReadOnly},
		{"DROP TABLE users", readonly.ErrNotReadOnly},
		{"CREATE TABLE t (a int)", readonly.ErrNotReadOnly},
		{"PRAGMA writable_schema = 1", readonly.ErrNotReadOnly},
		{"CALL cleanup()", readonly.ErrNotReadOnly},
		{"/* SELECT */ DELETE FROM users", readonly.ErrNotReadOnly},
		{"SELECT 1; DROP TABLE users", readonly.ErrManyStatements},
		{"SELECT 1;\nSELECT 2", readonly.ErrManyStatements},
		{"", readonly.ErrEmptyStatement},
		{"   -- nothing\n ", readonly.ErrEmptyStatement},
		{"SELECT 1 /* never closed", readonly.ErrNotReadOnly},
		// Before: a WITH passed whatever it held; only the store's read-only transaction refused these.
		{"WITH d AS (DELETE FROM users RETURNING *) SELECT * FROM d", readonly.ErrNotReadOnly},
		// Before: EXPLAIN ANALYZE ran the statement it explains, and only the store's read-only transaction stopped it.
		{"EXPLAIN ANALYZE DELETE FROM users", readonly.ErrNotReadOnly},
		{"EXPLAIN (ANALYZE) UPDATE t SET a = 1", readonly.ErrNotReadOnly},
		{"explain analyze WITH d AS (DELETE FROM t RETURNING *) SELECT * FROM d", readonly.ErrNotReadOnly},
		{"with i as (insert into t values (1) returning id) select id from i", readonly.ErrNotReadOnly},
		{"WITH u AS (UPDATE t SET a = 1 RETURNING a) SELECT a FROM u", readonly.ErrNotReadOnly},
	}
	for _, c := range cases {
		t.Run(c.statement, func(t *testing.T) {
			err := readonly.Check(c.statement)

			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}
