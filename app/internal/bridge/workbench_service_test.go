// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"errors"
	"fmt"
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
	// The question itself is the first asked; the smaller ones after it only count the pipeline's steps.
	if m.question.From == "" {
		m.asked, m.question, m.limit = s, q, limit
	}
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

// countingWorkbench answers each question of a pipeline with a figure that says which it was.
type countingWorkbench struct {
	memoryWorkbench
	seen []flowi.WorkbenchQuestion
}

func (m *countingWorkbench) Build(_ context.Context, _ []flowi.WorkbenchSource, q flowi.WorkbenchQuestion, _ int) (string, flowi.WorkbenchResult, error) {
	m.seen = append(m.seen, q)
	one := func(v any) flowi.WorkbenchResult {
		return flowi.WorkbenchResult{Columns: []string{"n"}, Rows: [][]any{{v}}}
	}
	two := flowi.WorkbenchResult{Columns: []string{"customer", "sum_amount"}, Rows: [][]any{{"Mira", 370}, {"Jon", 80}}}
	switch {
	case len(q.Show) == 1 && q.Show[0].Func == "count" && len(q.Where) == 0:
		return "", one(4), nil
	case len(q.Show) == 1 && q.Show[0].Func == "count":
		return "", one(3), nil
	case len(q.Show) == 1 && len(q.GroupBy) == 0:
		return "", one(450), nil
	case len(q.GroupBy) == 0:
		return "", flowi.WorkbenchResult{Columns: []string{"id"}, Rows: [][]any{{"o-1"}, {"o-2"}, {"o-3"}}}, nil
	}
	return "SELECT customer", two, nil
}

func TestWorkbenchService_Build_Given_a_grouped_question_Then_each_step_says_what_is_left_and_the_kept_rows_come_too(t *testing.T) {
	// Before: only the last answer came back, so where rows went was not seen.
	m := &countingWorkbench{memoryWorkbench: memoryWorkbench{choices: []flowi.WorkbenchChoice{choiceOf("List orders", "last")}}}
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithWorkbench(m))
	app.Start(t.Context())
	state := app.Workbench().State()

	got := app.Workbench().Build(bridge.WorkbenchBuild{
		Sources: []bridge.WorkbenchSourceInput{{Choice: state.Choices[0].ID, Name: "orders"}},
		Question: bridge.WorkbenchQuestionView{
			Where:   []bridge.WorkbenchConditionView{{Column: "orders.status", Op: "is", Value: "paid"}},
			GroupBy: []string{"orders.customer"},
			Show:    []bridge.WorkbenchShowView{{Func: "sum", Column: "orders.amount"}},
		},
	})

	var said []string
	for _, s := range got.Steps {
		said = append(said, s.Label+" "+s.Text+" / "+s.Count)
	}
	want := "From List orders / 4 rows|Where status = paid / 3 rows|Group by customer / 2 rows|Show total of amount / 450"
	if strings.Join(said, "|") != want {
		t.Fatalf("steps %q", strings.Join(said, "|"))
	}
	if got.Kept == nil || len(got.Kept.Rows) != 3 || got.Kept.Total != "3" || !strings.HasPrefix(state.Choices[0].Summary, "List orders · 200 · ") {
		t.Fatalf("kept %+v, summary %q", got.Kept, state.Choices[0].Summary)
	}
}

func TestWorkbenchService_State_Given_answers_of_different_ages_When_listed_Then_the_newest_is_first_and_each_says_where_it_is_from(t *testing.T) {
	// Before: a choice had one line of text, so two answers could not be told apart and the newest could be last.
	older, newer := choiceOf("List orders", "last"), choiceOf("List orders", "ok")
	older.Ref.Target = flowi.RequestTarget{Collection: "C1", Request: "R1"}
	older.At = time.Now().Add(-48 * time.Hour)
	newer.Ref.Kind, newer.At = flowi.StoredExample, time.Now().Add(-5*time.Minute)

	v := workbenchApp(t, &memoryWorkbench{choices: []flowi.WorkbenchChoice{older, newer}}).Workbench().State()

	first, second := v.Choices[0], v.Choices[1]
	if first.Kept != "Example ok" || first.Ago != "5 m ago" || second.Kept != "Last answer" || second.CollectionID != "C1" || second.Folder != "orders" || second.Status != 200 {
		t.Fatalf("first %+v second %+v", first, second)
	}
}

func TestWorkbenchService_Ask_Given_a_statement_with_a_mistake_Then_the_answer_says_the_line_and_the_fix(t *testing.T) {
	// Before: the database driver's words were shown, with no place in the statement.
	m := &memoryWorkbench{err: errors.New("running the query: near \"FORM\": syntax error"),
		result: flowi.WorkbenchResult{Problem: &flowi.WorkbenchProblem{Message: `"FORM" is not a word SQL knows.`, Fix: "FROM", Start: 9, End: 13}}}

	ans := workbenchApp(t, m).Workbench().Ask(bridge.WorkbenchAsk{Mode: "sql", Statement: "SELECT *\nFORM orders"})

	p := ans.Problem
	if p == nil || p.Line != 2 || p.Column != 1 || p.At != "FORM" || p.Fix != "FROM" || ans.Error != p.Message {
		t.Fatalf("answer %+v problem %+v", ans, p)
	}
}

func TestWorkbenchService_Read_Given_an_edited_statement_Then_the_builder_gets_its_question_or_hears_it_cannot(t *testing.T) {
	// Before: what was changed in the statement was lost on the way back to the builder.
	m := &memoryWorkbench{result: flowi.WorkbenchResult{Tables: []flowi.WorkbenchTable{{Name: "orders", Columns: []string{"id", "status"}, Kinds: []string{"number", "text"}}}}}
	svc := workbenchApp(t, m).Workbench()
	ask := func(statement string) bridge.WorkbenchReadView {
		return svc.Read(bridge.WorkbenchAsk{Sources: []bridge.WorkbenchSourceInput{{Choice: "C1|R1|saved|1|last", Name: "orders"}}, Mode: "sql", Statement: statement})
	}

	read, refused := ask("SELECT * FROM orders WHERE status = 'refunded'"), ask("SELECT * FROM orders LIMIT 1")

	if !read.Readable || read.From != "orders" || len(read.Question.Where) != 1 || read.Question.Where[0].Value != "refunded" || read.Question.Joins == nil {
		t.Fatalf("read %+v", read)
	}
	if refused.Readable {
		t.Fatalf("refused %+v", refused)
	}
}

// Before: the picker opened on every stored response of every collection, so what was just sent was one row among all.
func TestWorkbenchService_State_Given_many_requests_When_listed_Then_the_newest_answer_of_the_ten_latest_is_recent(t *testing.T) {
	answered := func(request int, minutesAgo int, name string) flowi.WorkbenchChoice {
		c := choiceOf(fmt.Sprintf("Request %d", request), name)
		c.Ref.Target.Request = model.ID(fmt.Sprintf("R%d", request))
		c.At = c.At.Add(-time.Duration(minutesAgo) * time.Minute)
		return c
	}
	// An older answer of the first request, then twelve requests.
	m := &memoryWorkbench{choices: []flowi.WorkbenchChoice{answered(0, 1, "older")}}
	for i := range 12 {
		m.choices = append(m.choices, answered(i, 0, "last"))
		m.choices[len(m.choices)-1].At = m.choices[len(m.choices)-1].At.Add(-time.Duration(i) * time.Hour)
	}

	v := workbenchApp(t, m).Workbench().State()

	var recent []string
	for _, c := range v.Choices {
		if c.Recent {
			recent = append(recent, c.Request+" "+c.Kept)
		}
	}
	if len(recent) != 10 || recent[0] != "Request 0 Last answer" || recent[9] != "Request 9 Last answer" {
		t.Errorf("recent %v", recent)
	}
}
