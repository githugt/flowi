// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"strings"
	"testing"
)

func TestWorkbench_Given_a_sent_request_When_asked_with_SQL_and_a_path_Then_the_saved_response_is_the_table(t *testing.T) {
	// Before: a response could be read as text only; a question about it meant copying it somewhere else.
	w := demoWorkspace(t)
	target := sendAndPin(t, w)
	var choice WorkbenchChoice
	for _, c := range w.Responses().WorkbenchChoices() {
		if c.Ref.Target == target && c.Ref.Name == "last" {
			choice = c
		}
	}
	if choice.RequestPath != "auth/login" || choice.Status != 200 {
		t.Fatalf("choice %+v", choice)
	}
	src := []WorkbenchSource{{Ref: choice.Ref, Name: "login"}}

	sql, err := w.Responses().Ask(t.Context(), src, WorkbenchSQL, "SELECT * FROM login", 0)
	path, err2 := w.Responses().Ask(t.Context(), src, WorkbenchPath, "$.data", 0)

	if err != nil || len(sql.Rows) != 1 || len(sql.Tables) != 1 || sql.Tables[0].Name != "login" || !slices.ContainsFunc(sql.Columns, func(c string) bool { return strings.HasSuffix(c, "sub") }) {
		t.Errorf("sql: %+v %v", sql, err)
	}
	if err2 != nil || len(path.Rows) != 1 || !slices.Contains(path.Columns, "sub") {
		t.Errorf("path: %+v %v", path, err2)
	}
}

func TestWorkbench_Given_a_name_that_reaches_outside_or_an_empty_statement_Then_it_refuses(t *testing.T) {
	w := demoWorkspace(t)
	target := sendAndPin(t, w)

	_, outside := w.Responses().Ask(t.Context(), []WorkbenchSource{{Ref: WorkbenchRef{Target: target, Kind: StoredSaved, Version: "1", Name: "../../x"}, Name: "x"}}, WorkbenchSQL, "SELECT 1", 0)
	_, empty := w.Responses().Ask(t.Context(), nil, WorkbenchSQL, "  ", 0)
	_, emptyPath := w.Responses().Ask(t.Context(), nil, WorkbenchPath, "", 0)

	if outside == nil || empty == nil || emptyPath == nil || !strings.Contains(emptyPath.Error(), "JSONPath") {
		t.Errorf("outside %v, empty %v, empty path %v", outside, empty, emptyPath)
	}
}

func TestWorkbench_Given_a_statement_that_writes_Then_it_is_refused_and_no_stored_file_changes(t *testing.T) {
	w := demoWorkspace(t)
	target := sendAndPin(t, w)
	var ref WorkbenchRef
	for _, c := range w.Responses().WorkbenchChoices() {
		if c.Ref.Target == target && c.Ref.Name == "last" {
			ref = c.Ref
		}
	}

	_, err := w.Responses().Ask(t.Context(), []WorkbenchSource{{Ref: ref, Name: "r"}}, WorkbenchSQL, "DROP TABLE r", 0)
	after, err2 := w.Responses().Ask(t.Context(), []WorkbenchSource{{Ref: ref, Name: "r"}}, WorkbenchSQL, "SELECT count(*) AS n FROM r", 0)

	if err == nil || err2 != nil || len(after.Rows) != 1 {
		t.Errorf("write: %v; read after: %+v %v", err, after, err2)
	}
}

func TestWorkbench_Given_a_saved_response_When_built_from_choices_Then_it_is_described_and_answered_from_the_file(t *testing.T) {
	// Before: the list offered responses with no rows to ask about, and columns showed only after a statement had run.
	w := demoWorkspace(t)
	target := sendAndPin(t, w)
	var choice WorkbenchChoice
	for _, c := range w.Responses().WorkbenchChoices() {
		if c.Ref.Target == target && c.Ref.Name == "last" {
			choice = c
		}
	}
	src := []WorkbenchSource{{Ref: choice.Ref, Name: "login"}}

	tables, err := w.Responses().Describe(src)
	if err != nil || choice.Rows != 1 || len(tables) != 1 || len(tables[0].Columns) == 0 || len(tables[0].Kinds) != len(tables[0].Columns) {
		t.Fatalf("choice rows %d, tables %+v, err %v", choice.Rows, tables, err)
	}
	column := tables[0].Columns[0]

	statement, got, err := w.Responses().Build(t.Context(), src, WorkbenchQuestion{From: "login", Show: []WorkbenchShow{{Func: "count"}},
		Where: []WorkbenchCondition{{Column: "login." + column, Op: "present"}}}, 0)

	if err != nil || !strings.HasPrefix(statement, "SELECT COUNT(*)") || len(got.Rows) != 1 {
		t.Errorf("statement %q, rows %v, err %v", statement, got.Rows, err)
	}
}
