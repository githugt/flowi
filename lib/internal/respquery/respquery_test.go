// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const ordersBody = `{"data":[{"id":1,"user":{"id":10,"city":"Oslo"},"total":5.5,"tags":["a","b"]},{"id":2,"user":{"id":11,"city":"Rome"},"total":20,"note":"x"}],"next":"c2"}`

func TestTable_Given_an_object_with_a_data_list_Then_the_records_are_rows_with_nested_objects_as_columns(t *testing.T) {
	// Before: a response could be read only as text or through a path one value at a time.
	tbl, note, err := Table("orders", ordersBody)

	if err != nil {
		t.Fatal(err)
	}
	want := []string{"id", "tags", "total", "user_city", "user_id", "note"}
	if !slices.Equal(sortedCopy(tbl.Columns[:5]), sortedCopy(want[:5])) || len(tbl.Columns) != 6 || len(tbl.Rows) != 2 || note != "from data" {
		t.Fatalf("columns %v rows %v note %q", tbl.Columns, tbl.Rows, note)
	}
	row := map[string]any{}
	for c, col := range tbl.Columns {
		row[col] = tbl.Rows[0][c]
	}
	if row["user_city"] != "Oslo" || row["id"] != int64(1) || row["total"] != 5.5 || row["tags"] != `["a","b"]` || row["note"] != nil {
		t.Errorf("row %v", row)
	}
}

func TestTable_Given_other_shapes_Then_each_finds_its_records(t *testing.T) {
	cases := map[string]struct {
		body string
		rows int
		cols []string
		note string
	}{
		"top-level list":         {`[{"a":1},{"a":2}]`, 2, []string{"a"}, ""},
		"list under any name":    {`{"meta":{"n":2},"people":[{"n":"x"},{"n":"y"}]}`, 2, []string{"n"}, "from people"},
		"nested list":            {`{"result":{"items":[{"k":1}]}}`, 1, []string{"k"}, "from result.items"},
		"one record":             {`{"id":1,"name":"x"}`, 1, []string{"id", "name"}, "the body is one record"},
		"list of numbers":        {`[1,2,3]`, 3, []string{"value"}, ""},
		"data before other list": {`{"errors":[{"e":1}],"data":[{"d":1}]}`, 1, []string{"d"}, "from data"},
	}
	for name, c := range cases {
		tbl, note, err := Table("t", c.body)
		if err != nil || len(tbl.Rows) != c.rows || !slices.Equal(tbl.Columns, c.cols) || note != c.note {
			t.Errorf("%s: columns %v rows %d note %q err %v", name, tbl.Columns, len(tbl.Rows), note, err)
		}
	}
}

func TestTable_Given_a_body_that_is_not_JSON_Then_it_says_so(t *testing.T) {
	_, _, err := Table("t", "<html>")

	if !errors.Is(err, ErrNotJSON) {
		t.Fatalf("error %v", err)
	}
}

func TestRun_Given_two_responses_When_joined_with_SQL_Then_the_rows_match_on_the_key(t *testing.T) {
	// Before: matching a list of orders to a list of users was done by eye or by a script.
	users := `[{"id":10,"name":"Ada"},{"id":11,"name":"Grace"}]`
	res, err := Run(t.Context(), ModeSQL, []Source{{"orders", ordersBody}, {"users", users}},
		"SELECT u.name AS name, SUM(o.total) AS total FROM orders o JOIN users u ON u.id = o.user_id GROUP BY u.name ORDER BY u.name", 0)

	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || res.Rows[0][0] != "Ada" || res.Rows[0][1] != 5.5 || len(res.Tables) != 2 || res.Tables[0].Name != "orders" || res.Tables[0].Rows != 2 {
		t.Fatalf("result %+v", res)
	}
	if res.Chart == nil || res.Chart.LabelColumn != "name" || res.Chart.ValueColumn != "total" || !slices.Equal(res.Chart.Values, []float64{5.5, 20}) {
		t.Fatalf("chart %+v", res.Chart)
	}
}

func TestRun_Given_a_JSONPath_Then_the_matches_are_the_rows(t *testing.T) {
	list, err := Run(t.Context(), ModePath, []Source{{"r", ordersBody}}, "$.data[?@.total > 10]", 0)
	one, err2 := Run(t.Context(), ModePath, []Source{{"r", ordersBody}}, "$.data[*].user.city", 0)
	bad, err3 := Run(t.Context(), ModePath, []Source{{"r", ordersBody}}, "$..[", 0)

	if err != nil || len(list.Rows) != 1 || list.Rows[0][slices.Index(list.Columns, "id")] != int64(2) {
		t.Errorf("filter: %+v %v", list, err)
	}
	if err2 != nil || len(one.Rows) != 2 || one.Columns[0] != "value" || one.Rows[1][0] != "Rome" {
		t.Errorf("values: %+v %v", one, err2)
	}
	if err3 == nil || !strings.Contains(err3.Error(), "not a JSONPath") || bad.Rows != nil {
		t.Errorf("bad path: %v", err3)
	}
}

func TestRun_Given_no_source_or_a_non_JSON_source_or_a_write_Then_it_errors_clearly(t *testing.T) {
	_, none := Run(t.Context(), ModeSQL, nil, "SELECT 1", 0)
	_, text := Run(t.Context(), ModeSQL, []Source{{"page", "hello"}}, "SELECT 1", 0)
	_, write := Run(t.Context(), ModeSQL, []Source{{"r", `[{"a":1}]`}}, "DELETE FROM r", 0)

	if none == nil || text == nil || !strings.Contains(text.Error(), "page") || write == nil {
		t.Errorf("errors: %v | %v | %v", none, text, write)
	}
}

func TestSuggestChart_Given_rows_Then_it_picks_a_label_and_a_number_that_is_not_an_id(t *testing.T) {
	res, _ := Run(t.Context(), ModeSQL, []Source{{"r", `[{"id":1,"name":"a","views":3},{"id":2,"name":"b","views":9}]`}}, "SELECT * FROM r", 0)
	single, _ := Run(t.Context(), ModeSQL, []Source{{"r", `[{"name":"a","views":3}]`}}, "SELECT * FROM r", 0)
	words, _ := Run(t.Context(), ModeSQL, []Source{{"r", `[{"a":"x","b":"y"},{"a":"z","b":"w"}]`}}, "SELECT * FROM r", 0)

	if res.Chart == nil || res.Chart.ValueColumn != "views" || res.Chart.LabelColumn != "name" {
		t.Errorf("chart %+v", res.Chart)
	}
	if single.Chart != nil || words.Chart != nil {
		t.Errorf("one row or no numbers must not chart: %+v %+v", single.Chart, words.Chart)
	}
}

func sortedCopy(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}
