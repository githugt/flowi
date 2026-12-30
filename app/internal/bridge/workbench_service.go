// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Workbench is the library's way to ask questions of stored responses.
type Workbench interface {
	WorkbenchChoices() []flowi.WorkbenchChoice
	Ask(ctx context.Context, sources []flowi.WorkbenchSource, mode, statement string, limit int) (flowi.WorkbenchResult, error)
	Describe(sources []flowi.WorkbenchSource) ([]flowi.WorkbenchTable, error)
	Build(ctx context.Context, sources []flowi.WorkbenchSource, q flowi.WorkbenchQuestion, limit int) (string, flowi.WorkbenchResult, error)
}

// WithWorkbench lets the window ask questions of stored responses.
func WithWorkbench(w Workbench) Option {
	return func(o *appOptions) { o.workbench = w }
}

var errNoWorkbench = errors.New("the response workbench is not available here")

// askTimeout bounds one question: it runs in memory, so a long one is a mistake, not a slow server.
const askTimeout = 30 * time.Second

// workbenchRowLimit is the most rows the screen holds; the view says when there were more.
const workbenchRowLimit = 500

// WorkbenchChoiceView is a stored response that can be picked.
type WorkbenchChoiceView struct {
	ID         string `json:"id"`
	Collection string `json:"collection"`
	Request    string `json:"request"`   // the request's name
	Path       string `json:"path"`      // and its path
	What       string `json:"what"`      // "last · 200 · 2026-12-28 18:30" or "example ok"
	TableName  string `json:"tableName"` // a name for its table that SQL can use
	Rows       int    `json:"rows"`
}

// WorkbenchView is the Workbench screen's choices.
type WorkbenchView struct {
	Choices []WorkbenchChoiceView `json:"choices"`
}

// WorkbenchSourceInput is a response picked, and the name its table has.
type WorkbenchSourceInput struct {
	Choice string `json:"choice"`
	Name   string `json:"name"`
}

// WorkbenchAsk is a question: the responses, how to read the statement, and the statement.
type WorkbenchAsk struct {
	Sources   []WorkbenchSourceInput `json:"sources"`
	Mode      string                 `json:"mode"` // "sql" or "path"
	Statement string                 `json:"statement"`
}

// WorkbenchTableView is the table a response became.
type WorkbenchTableView struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Kinds   []string `json:"kinds"` // "number", "bool" or "text", one for each column
	Rows    int      `json:"rows"`
	Note    string   `json:"note"`
}

// WorkbenchJoinView adds a table: the rows where its column Right equals the column Left ("table.column") of one
// already there.
type WorkbenchJoinView struct {
	Table string `json:"table"`
	Left  string `json:"left"`
	Right string `json:"right"`
}

// WorkbenchConditionView keeps the rows whose Column ("table.column") passes Op against Value.
type WorkbenchConditionView struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

// WorkbenchShowView is one column of the answer: as it is (Func ""), or count, sum, avg, min or max.
type WorkbenchShowView struct {
	Func   string `json:"func"`
	Column string `json:"column"`
}

// WorkbenchQuestionView is what the builder's choices ask of the first picked response.
type WorkbenchQuestionView struct {
	Joins      []WorkbenchJoinView      `json:"joins"`
	Where      []WorkbenchConditionView `json:"where"`
	GroupBy    []string                 `json:"groupBy"`
	Show       []WorkbenchShowView      `json:"show"`
	SortBy     string                   `json:"sortBy"`
	Descending bool                     `json:"descending"`
}

// WorkbenchBuild is the picked responses and the choices about them.
type WorkbenchBuild struct {
	Sources  []WorkbenchSourceInput `json:"sources"`
	Question WorkbenchQuestionView  `json:"question"`
}

// WorkbenchTablesView is what the picked responses hold, and how each table after the first is most likely joined.
type WorkbenchTablesView struct {
	Tables []WorkbenchTableView `json:"tables"`
	Joins  []WorkbenchJoinView  `json:"joins"`
	Error  string               `json:"error"`
}

// WorkbenchChartView is a bar chart the rows suit. Share is each bar's length as a fraction of the longest, 0 to 1.
type WorkbenchChartView struct {
	LabelColumn string    `json:"labelColumn"`
	ValueColumn string    `json:"valueColumn"`
	Labels      []string  `json:"labels"`
	Values      []string  `json:"values"`
	Share       []float64 `json:"share"`
}

// WorkbenchAnswer is the result of a question, or why there is none.
type WorkbenchAnswer struct {
	Columns   []string             `json:"columns"`
	Rows      [][]string           `json:"rows"`
	Truncated bool                 `json:"truncated"`
	Millis    int64                `json:"millis"`
	Tables    []WorkbenchTableView `json:"tables"`
	Chart     *WorkbenchChartView  `json:"chart"`
	Statement string               `json:"statement"` // the SQL the builder wrote; "" for one that was typed
	Error     string               `json:"error"`
}

// WorkbenchService asks questions of stored responses.
type WorkbenchService struct{ app *App }

func newWorkbenchService(a *App) *WorkbenchService { return &WorkbenchService{app: a} }

const choiceSep = "|"

// State lists the stored responses of the open collections.
func (s *WorkbenchService) State() WorkbenchView {
	v := WorkbenchView{Choices: []WorkbenchChoiceView{}}
	if s.app.workbench == nil {
		return v
	}
	for _, c := range s.app.workbench.WorkbenchChoices() {
		v.Choices = append(v.Choices, WorkbenchChoiceView{
			ID:         choiceID(c.Ref),
			Collection: c.CollectionName, Request: c.RequestName, Path: c.RequestPath,
			What:      whatOf(c),
			TableName: tableNameFor(c),
			Rows:      c.Rows,
		})
	}
	return v
}

func choiceID(r flowi.WorkbenchRef) string {
	return strings.Join([]string{string(r.Target.Collection), string(r.Target.Request), r.Kind, r.Version, r.Name}, choiceSep)
}

func parseChoice(id string) (flowi.WorkbenchRef, error) {
	parts := strings.Split(id, choiceSep)
	if len(parts) != 5 {
		return flowi.WorkbenchRef{}, fmt.Errorf("%q is not a response to ask about", id)
	}
	return flowi.WorkbenchRef{Target: flowi.RequestTarget{Collection: model.ID(parts[0]), Request: model.ID(parts[1])}, Kind: parts[2], Version: parts[3], Name: parts[4]}, nil
}

func whatOf(c flowi.WorkbenchChoice) string {
	what := c.Ref.Name
	if c.Ref.Kind == flowi.StoredExample {
		what = "example " + what
	}
	if c.Status != 0 {
		what += " · " + strconv.Itoa(c.Status)
	}
	if !c.At.IsZero() {
		what += " · " + c.At.Local().Format("2006-01-02 15:04")
	}
	return what
}

// tableNameFor suggests a table name from the request's name: letters, digits and underscores, lower case.
func tableNameFor(c flowi.WorkbenchChoice) string {
	base := c.RequestName
	if base == "" {
		base = c.RequestPath
	}
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	name := strings.TrimSuffix(b.String(), "_")
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		name = "r_" + name
	}
	return name
}

// sourcesOf reads the picked responses of a call.
func sourcesOf(in []WorkbenchSourceInput) ([]flowi.WorkbenchSource, error) {
	sources := make([]flowi.WorkbenchSource, 0, len(in))
	for _, src := range in {
		ref, err := parseChoice(src.Choice)
		if err != nil {
			return nil, err
		}
		sources = append(sources, flowi.WorkbenchSource{Ref: ref, Name: src.Name})
	}
	return sources, nil
}

func (s *WorkbenchService) sources(in []WorkbenchSourceInput) ([]flowi.WorkbenchSource, error) {
	if s.app.workbench == nil {
		return nil, errNoWorkbench
	}
	return sourcesOf(in)
}

func failedAnswer(err error) WorkbenchAnswer {
	return WorkbenchAnswer{Columns: []string{}, Rows: [][]string{}, Tables: []WorkbenchTableView{}, Error: err.Error()}
}

// Ask runs the question. A failure is the answer's Error, so the screen shows it next to the statement.
func (s *WorkbenchService) Ask(in WorkbenchAsk) WorkbenchAnswer {
	sources, err := s.sources(in.Sources)
	if err != nil {
		return failedAnswer(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	defer cancel()
	res, err := s.app.workbench.Ask(ctx, sources, in.Mode, in.Statement, workbenchRowLimit)
	out := answerOf(res)
	if err != nil {
		out.Error = vm.ErrorText(err)
	}
	return out
}

// Build writes the builder's choices as SQL and runs it; the statement comes back with the rows.
func (s *WorkbenchService) Build(in WorkbenchBuild) WorkbenchAnswer {
	sources, err := s.sources(in.Sources)
	if err != nil {
		return failedAnswer(err)
	}
	if len(sources) == 0 {
		return failedAnswer(errors.New("choose a response to start from"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	defer cancel()
	statement, res, err := s.app.workbench.Build(ctx, sources, questionOf(in.Sources[0].Name, in.Question), workbenchRowLimit)
	out := answerOf(res)
	out.Statement = statement
	if err != nil {
		out.Error = vm.ErrorText(err)
	}
	return out
}

func questionOf(from string, v WorkbenchQuestionView) flowi.WorkbenchQuestion {
	q := flowi.WorkbenchQuestion{From: from, GroupBy: v.GroupBy, SortBy: v.SortBy, Descending: v.Descending}
	for _, j := range v.Joins {
		q.Joins = append(q.Joins, flowi.WorkbenchJoin{Table: j.Table, Left: j.Left, Right: j.Right})
	}
	for _, c := range v.Where {
		q.Where = append(q.Where, flowi.WorkbenchCondition{Column: c.Column, Op: c.Op, Value: c.Value})
	}
	for _, c := range v.Show {
		q.Show = append(q.Show, flowi.WorkbenchShow{Func: c.Func, Column: c.Column})
	}
	return q
}

// Describe says what the picked responses hold, without asking anything, so the columns can be offered up front.
func (s *WorkbenchService) Describe(in []WorkbenchSourceInput) WorkbenchTablesView {
	out := WorkbenchTablesView{Tables: []WorkbenchTableView{}, Joins: []WorkbenchJoinView{}}
	sources, err := s.sources(in)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	tables, err := s.app.workbench.Describe(sources)
	if err != nil {
		out.Error = vm.ErrorText(err)
		return out
	}
	out.Tables = tableViews(tables)
	for i := 1; i < len(tables); i++ {
		join := WorkbenchJoinView{Table: tables[i].Name}
		for _, earlier := range tables[:i] {
			if left, right, ok := flowi.WorkbenchSuggestJoin(earlier, tables[i]); ok {
				join.Left, join.Right = left, right
				break
			}
		}
		out.Joins = append(out.Joins, join)
	}
	return out
}

func tableViews(tables []flowi.WorkbenchTable) []WorkbenchTableView {
	out := []WorkbenchTableView{}
	for _, t := range tables {
		out = append(out, WorkbenchTableView{Name: t.Name, Columns: nonNilStrings(t.Columns), Kinds: nonNilStrings(t.Kinds), Rows: t.Rows, Note: t.Note})
	}
	return out
}

func answerOf(res flowi.WorkbenchResult) WorkbenchAnswer {
	out := WorkbenchAnswer{Columns: nonNilStrings(res.Columns), Rows: make([][]string, len(res.Rows)), Truncated: res.Truncated, Millis: res.Duration.Milliseconds(), Tables: tableViews(res.Tables)}
	for i, row := range res.Rows {
		out.Rows[i] = make([]string, len(row))
		for c, v := range row {
			out.Rows[i][c] = cellText(v)
		}
	}
	if res.Chart != nil {
		out.Chart = chartView(res.Chart)
	}
	return out
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// cellText is a value as the table shows it: null as the word, numbers without a trailing ".0" or an exponent.
func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func chartView(c *flowi.WorkbenchChart) *WorkbenchChartView {
	out := &WorkbenchChartView{LabelColumn: c.LabelColumn, ValueColumn: c.ValueColumn, Labels: c.Labels, Values: make([]string, len(c.Values)), Share: make([]float64, len(c.Values))}
	most := 0.0
	for _, v := range c.Values {
		most = max(most, abs(v))
	}
	for i, v := range c.Values {
		out.Values[i] = strconv.FormatFloat(v, 'f', -1, 64)
		if most > 0 {
			out.Share[i] = abs(v) / most
		}
	}
	return out
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
