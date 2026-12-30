// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

type memoryWorkbench struct {
	choices  []flowi.WorkbenchChoice
	asked    []flowi.WorkbenchSource
	mode     string
	stmt     string
	limit    int
	result   flowi.WorkbenchResult
	err      error
	question flowi.WorkbenchQuestion
}

func (m *memoryWorkbench) WorkbenchChoices() []flowi.WorkbenchChoice { return m.choices }
func (m *memoryWorkbench) Ask(_ context.Context, s []flowi.WorkbenchSource, mode, stmt string, limit int) (flowi.WorkbenchResult, error) {
	m.asked, m.mode, m.stmt, m.limit = s, mode, stmt, limit
	return m.result, m.err
}

func (m *memoryWorkbench) Describe(s []flowi.WorkbenchSource) ([]flowi.WorkbenchTable, error) {
	m.asked = s
	return m.result.Tables, m.err
}

func (m *memoryWorkbench) Build(_ context.Context, s []flowi.WorkbenchSource, q flowi.WorkbenchQuestion, limit int) (string, flowi.WorkbenchResult, error) {
	m.asked, m.question, m.limit = s, q, limit
	return "SELECT *\nFROM orders", m.result, m.err
}

func workbenchApp(t *testing.T, m *memoryWorkbench) *bridge.App {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithWorkbench(m))
	app.Start(t.Context())
	return app
}

func choiceOf(req, name string) flowi.WorkbenchChoice {
	return flowi.WorkbenchChoice{CollectionName: "Shop", RequestPath: "orders/list", RequestName: req, Status: 200, At: time.Date(2026, 12, 28, 18, 30, 0, 0, time.UTC),
		Ref: flowi.WorkbenchRef{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Kind: flowi.StoredSaved, Version: "1", Name: name}}
}

// Before: n/a. A response could be read as text; asking it anything meant copying it elsewhere.
func TestWorkbenchService_State_Given_stored_responses_Then_each_has_an_id_a_label_and_a_table_name_SQL_can_use(t *testing.T) {
	m := &memoryWorkbench{choices: []flowi.WorkbenchChoice{choiceOf("List orders (EU)", "last"), choiceOf("2nd list", "404")}}

	v := workbenchApp(t, m).Workbench().State()

	if len(v.Choices) != 2 || v.Choices[0].TableName != "list_orders_eu" || v.Choices[1].TableName != "r_2nd_list" {
		t.Fatalf("choices %+v", v.Choices)
	}
	if !strings.HasPrefix(v.Choices[0].What, "last · 200 · ") || v.Choices[0].ID != "C1|R1|saved|1|last" || v.Choices[0].Collection != "Shop" {
		t.Errorf("choice %+v", v.Choices[0])
	}
}

func TestWorkbenchService_Ask_Given_two_responses_Then_the_library_gets_both_with_their_names_and_the_rows_come_back_as_text(t *testing.T) {
	m := &memoryWorkbench{result: flowi.WorkbenchResult{
		Columns: []string{"name", "total"}, Rows: [][]any{{"Ada", 5.5}, {"Grace", 20.0}, {nil, int64(3)}},
		Tables: []flowi.WorkbenchTable{{Name: "orders", Columns: []string{"id"}, Rows: 2, Note: "from data"}},
		Chart:  &flowi.WorkbenchChart{LabelColumn: "name", ValueColumn: "total", Labels: []string{"Ada", "Grace", ""}, Values: []float64{5, 20, -10}},
	}}
	ans := workbenchApp(t, m).Workbench().Ask(bridge.WorkbenchAsk{
		Sources:   []bridge.WorkbenchSourceInput{{Choice: "C1|R1|saved|1|last", Name: "orders"}, {Choice: "C1|R2|example||ok", Name: "users"}},
		Mode:      "sql",
		Statement: "SELECT 1",
	})

	if ans.Error != "" || len(m.asked) != 2 || m.asked[1].Name != "users" || m.asked[1].Ref.Kind != "example" || m.asked[1].Ref.Name != "ok" || m.mode != "sql" || m.limit != 500 {
		t.Fatalf("answer %+v asked %+v mode %q limit %d", ans, m.asked, m.mode, m.limit)
	}
	if ans.Rows[1][1] != "20" || ans.Rows[0][1] != "5.5" || ans.Rows[2][0] != "null" || ans.Tables[0].Note != "from data" {
		t.Errorf("rows %v tables %+v", ans.Rows, ans.Tables)
	}
	if ans.Chart == nil || ans.Chart.Share[1] != 1 || ans.Chart.Share[0] != 0.25 || ans.Chart.Share[2] != 0.5 || ans.Chart.Values[2] != "-10" {
		t.Errorf("chart %+v", ans.Chart)
	}
}

func TestWorkbenchService_Ask_Given_a_failure_a_bad_choice_or_no_workbench_Then_the_answer_carries_the_error_and_no_rows(t *testing.T) {
	failing := &memoryWorkbench{err: errors.New("no such column: nme")}
	bad := workbenchApp(t, &memoryWorkbench{}).Workbench().Ask(bridge.WorkbenchAsk{Sources: []bridge.WorkbenchSourceInput{{Choice: "nonsense", Name: "x"}}, Statement: "SELECT 1"})
	failed := workbenchApp(t, failing).Workbench().Ask(bridge.WorkbenchAsk{Sources: []bridge.WorkbenchSourceInput{{Choice: "C1|R1|saved|1|last", Name: "x"}}, Statement: "SELECT nme FROM x"})
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	none := app.Workbench().Ask(bridge.WorkbenchAsk{Statement: "SELECT 1"})

	if !strings.Contains(bad.Error, "not a response to ask about") || failed.Error != "no such column: nme" || failed.Rows == nil || none.Error == "" {
		t.Errorf("bad %+v, failed %+v, none %+v", bad, failed, none)
	}
}

func TestWorkbenchService_Build_Given_choices_Then_the_library_builds_from_the_first_pick_and_the_statement_comes_back(t *testing.T) {
	// Before: a question had to be written as SQL or a JSONPath.
	m := &memoryWorkbench{result: flowi.WorkbenchResult{Columns: []string{"id"}, Rows: [][]any{{"o1"}}}}

	ans := workbenchApp(t, m).Workbench().Build(bridge.WorkbenchBuild{
		Sources: []bridge.WorkbenchSourceInput{{Choice: "C1|R1|saved|1|last", Name: "orders"}},
		Question: bridge.WorkbenchQuestionView{Where: []bridge.WorkbenchConditionView{{Column: "orders.total", Op: "gt", Value: "10"}},
			GroupBy: []string{"orders.id"}, Show: []bridge.WorkbenchShowView{{Func: "count"}}, SortBy: "count", Descending: true},
	})

	q := m.question
	if ans.Error != "" || ans.Statement != "SELECT *\nFROM orders" || ans.Rows[0][0] != "o1" || q.From != "orders" || q.Where[0].Op != "gt" || q.Show[0].Func != "count" || !q.Descending {
		t.Errorf("answer %+v question %+v", ans, q)
	}
	if none := workbenchApp(t, m).Workbench().Build(bridge.WorkbenchBuild{}); none.Error == "" {
		t.Error("nothing picked was built from")
	}
}

func TestWorkbenchService_Describe_Given_two_responses_Then_their_columns_and_a_likely_join_come_back(t *testing.T) {
	// Before: column names showed only after a statement had run.
	m := &memoryWorkbench{result: flowi.WorkbenchResult{Tables: []flowi.WorkbenchTable{
		{Name: "orders", Columns: []string{"id", "user_id"}, Kinds: []string{"text", "number"}, Rows: 3},
		{Name: "users", Columns: []string{"id", "name"}, Kinds: []string{"number", "text"}, Rows: 2},
	}}}
	sources := []bridge.WorkbenchSourceInput{{Choice: "C1|R1|saved|1|last", Name: "orders"}, {Choice: "C1|R2|saved|1|last", Name: "users"}}

	v := workbenchApp(t, m).Workbench().Describe(sources)

	if v.Error != "" || len(v.Tables) != 2 || v.Tables[0].Kinds[1] != "number" || len(v.Joins) != 1 || v.Joins[0] != (bridge.WorkbenchJoinView{Table: "users", Left: "orders.user_id", Right: "id"}) {
		t.Errorf("view %+v", v)
	}
}
