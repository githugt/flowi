// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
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

// workbenchRecent is how many requests, those that answered last, are under the picker's "Recent".
const workbenchRecent = 10

// WorkbenchChoiceView is a stored response that can be picked.
type WorkbenchChoiceView struct {
	ID         string `json:"id"`
	Collection string `json:"collection"`
	Request    string `json:"request"`   // the request's name
	Path       string `json:"path"`      // and its path
	What       string `json:"what"`      // "last · 200 · 2026-12-28 18:30" or "example ok"
	TableName  string `json:"tableName"` // a name for its table that SQL can use
	Rows       int    `json:"rows"`
	Summary    string `json:"summary"` // the request, its status and how long ago
	// What tells one choice from another at a glance: its collection, the request's verb and folder, which answer was
	// kept, its status and age.
	CollectionID string `json:"collectionId"`
	Verb         string `json:"verb"`
	Folder       string `json:"folder"`
	Kept         string `json:"kept"` // "Last answer", a saved one's name, or "Example …"
	Status       int    `json:"status"`
	Ago          string `json:"ago"`
	Recent       bool   `json:"recent"` // the newest answer of one of the requests that answered last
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

// WorkbenchStepView is a block of the pipeline, with how many rows are left after it, or the figure it makes.
type WorkbenchStepView struct {
	Kind  string `json:"kind"` // from | join | where | group | show | sort
	Label string `json:"label"`
	Text  string `json:"text"`
	Count string `json:"count"` // "" when there is nothing to count
}

// WorkbenchRowsView is the rows a question's totals are made of.
type WorkbenchRowsView struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Total   string     `json:"total"` // how many there are, which may be more than are listed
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
	// Steps is the builder's question as a pipeline; Kept is the rows it groups or sums up, nil when the answer is
	// those rows. Neither is set for a typed statement.
	Steps []WorkbenchStepView `json:"steps"`
	Kept  *WorkbenchRowsView  `json:"kept"`
	// Problem says where a typed statement is wrong; nil when it ran.
	Problem *WorkbenchProblemView `json:"problem"`
}

// WorkbenchProblemView is what is wrong with a typed statement, and where.
type WorkbenchProblemView struct {
	Message string `json:"message"`
	Hint    string `json:"hint"`
	Fix     string `json:"fix"`  // what to put in place of the marked part; "" when there is no good guess
	Line    int    `json:"line"` // from 1, 0 when no one part is at fault
	Column  int    `json:"column"`
	Before  string `json:"before"` // the line at fault, around the part
	At      string `json:"at"`
	After   string `json:"after"`
	Start   int    `json:"start"` // the part, as a text box counts
	End     int    `json:"end"`
}

// WorkbenchReadView is the builder's question a typed statement asks; Readable is false when the choices cannot say it.
type WorkbenchReadView struct {
	Readable bool                  `json:"readable"`
	From     string                `json:"from"`
	Question WorkbenchQuestionView `json:"question"`
}

// WorkbenchService asks questions of stored responses.
type WorkbenchService struct{ app *App }

func newWorkbenchService(a *App) *WorkbenchService { return &WorkbenchService{app: a} }

const choiceSep = "|"

// State lists the stored responses of the open collections, the newest first.
func (s *WorkbenchService) State() WorkbenchView {
	v := WorkbenchView{Choices: []WorkbenchChoiceView{}}
	if s.app.workbench == nil {
		return v
	}
	choices := slices.Clone(s.app.workbench.WorkbenchChoices())
	slices.SortStableFunc(choices, func(a, b flowi.WorkbenchChoice) int { return b.At.Compare(a.At) })
	verbOf := s.verbs()
	seen := map[flowi.RequestTarget]bool{}
	for _, c := range choices {
		// The list is newest first, so a request's first answer here is its latest.
		recent := !seen[c.Ref.Target] && len(seen) < workbenchRecent
		if recent {
			seen[c.Ref.Target] = true
		}
		v.Choices = append(v.Choices, WorkbenchChoiceView{
			Recent:       recent,
			CollectionID: string(c.Ref.Target.Collection),
			Verb:         verbOf(c.Ref),
			Folder:       folderOf(c.RequestPath),
			Kept:         keptOf(c.Ref),
			Status:       c.Status,
			Ago:          agoOf(c.At),
			ID:           choiceID(c.Ref),
			Collection:   c.CollectionName, Request: c.RequestName, Path: c.RequestPath,
			What:      whatOf(c),
			TableName: tableNameFor(c),
			Rows:      c.Rows,
			Summary:   summaryOf(c),
		})
	}
	return v
}

// verbs gives the verb of the request a response came from, "" for a request that is gone.
func (s *WorkbenchService) verbs() func(flowi.WorkbenchRef) string {
	requests := map[flowi.RequestTarget]model.Request{}
	s.app.actor.Do(func() {
		for _, c := range s.app.workspace.Collections() {
			for _, r := range c.Requests {
				requests[flowi.RequestTarget{Collection: c.Manifest.ID, Request: r.ID}] = r
			}
		}
	})
	return func(ref flowi.WorkbenchRef) string {
		r, ok := requests[ref.Target]
		if !ok || len(r.Versions) == 0 {
			return ""
		}
		i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == ref.Version })
		return vm.Verb(r.Versions[max(i, 0)])
	}
}

func folderOf(requestPath string) string {
	if dir := path.Dir(requestPath); dir != "." {
		return dir
	}
	return ""
}

func keptOf(r flowi.WorkbenchRef) string {
	switch {
	case r.Kind == flowi.StoredExample:
		return "Example " + r.Name
	case r.Name == "last":
		return "Last answer"
	}
	return r.Name
}

func agoOf(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return vm.AgoWords(at, time.Now())
}

// summaryOf is a picked response in a line: "List orders · 200 · 2 minutes ago".
func summaryOf(c flowi.WorkbenchChoice) string {
	parts := []string{cmp.Or(c.RequestName, c.RequestPath)}
	if c.Status != 0 {
		parts = append(parts, strconv.Itoa(c.Status))
	}
	if !c.At.IsZero() {
		parts = append(parts, vm.AgoWords(c.At, time.Now()))
	}
	return strings.Join(parts, " · ")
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
	return WorkbenchAnswer{Columns: []string{}, Rows: [][]string{}, Tables: []WorkbenchTableView{}, Steps: []WorkbenchStepView{}, Error: err.Error()}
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
		if p := res.Problem; p != nil {
			at := vm.PlaceInSQL(in.Statement, p.Start, p.End)
			out.Error = p.Message
			out.Problem = &WorkbenchProblemView{Message: p.Message, Hint: p.Hint, Fix: p.Fix,
				Line: at.Line, Column: at.Column, Before: at.Before, At: at.At, After: at.After, Start: at.Start, End: at.End}
		}
	}
	return out
}

// Read turns a typed statement back into the builder's choices, so that an edit shows there too.
func (s *WorkbenchService) Read(in WorkbenchAsk) WorkbenchReadView {
	out := WorkbenchReadView{Question: questionView(flowi.WorkbenchQuestion{})}
	sources, err := s.sources(in.Sources)
	if err != nil || len(sources) == 0 {
		return out
	}
	tables, err := s.app.workbench.Describe(sources)
	if err != nil {
		return out
	}
	if q, ok := flowi.ReadWorkbenchSQL(in.Statement, tables); ok {
		out.Readable, out.From, out.Question = true, q.From, questionView(q)
	}
	return out
}

func questionView(q flowi.WorkbenchQuestion) WorkbenchQuestionView {
	v := WorkbenchQuestionView{Joins: []WorkbenchJoinView{}, Where: []WorkbenchConditionView{}, GroupBy: nonNilStrings(q.GroupBy), Show: []WorkbenchShowView{}, SortBy: q.SortBy, Descending: q.Descending}
	for _, j := range q.Joins {
		v.Joins = append(v.Joins, WorkbenchJoinView{Table: j.Table, Left: j.Left, Right: j.Right})
	}
	for _, c := range q.Where {
		v.Where = append(v.Where, WorkbenchConditionView{Column: c.Column, Op: c.Op, Value: c.Value})
	}
	for _, c := range q.Show {
		v.Show = append(v.Show, WorkbenchShowView{Func: c.Func, Column: c.Column})
	}
	return v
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
	question := questionOf(in.Sources[0].Name, in.Question)
	statement, res, err := s.app.workbench.Build(ctx, sources, question, workbenchRowLimit)
	out := answerOf(res)
	out.Statement = statement
	if err != nil {
		out.Error = vm.ErrorText(err)
	}
	s.steps(ctx, sources, question, &out)
	return out
}

// steps says the question as a pipeline and asks the smaller questions that say what is left after each step. One that
// fails leaves its count empty: the answer itself says what is wrong.
func (s *WorkbenchService) steps(ctx context.Context, sources []flowi.WorkbenchSource, q flowi.WorkbenchQuestion, out *WorkbenchAnswer) {
	from := q.From
	for _, c := range s.app.workbench.WorkbenchChoices() {
		if c.Ref == sources[0].Ref {
			from = cmp.Or(c.RequestName, c.RequestPath)
			break
		}
	}
	ask := func(part flowi.WorkbenchQuestion) (flowi.WorkbenchResult, bool) {
		_, res, err := s.app.workbench.Build(ctx, sources, part, workbenchRowLimit)
		return res, err == nil
	}
	count := func(part flowi.WorkbenchQuestion) string {
		part.Show = []flowi.WorkbenchShow{{Func: "count"}}
		res, ok := ask(part)
		if !ok || len(res.Rows) != 1 || len(res.Rows[0]) != 1 {
			return ""
		}
		return fmt.Sprint(res.Rows[0][0])
	}
	rows := func(n string) string {
		switch n {
		case "":
			return ""
		case "1":
			return "1 row"
		}
		return n + " rows"
	}
	plain := flowi.WorkbenchQuestion{From: q.From}
	joins := 0
	for _, step := range vm.WorkbenchSteps(q, from) {
		view := WorkbenchStepView{Kind: step.Kind, Label: step.Label, Text: step.Text}
		switch step.Kind {
		case vm.StepFrom:
			view.Count = rows(count(plain))
		case vm.StepJoin:
			joins++
			view.Count = rows(count(flowi.WorkbenchQuestion{From: q.From, Joins: q.Joins[:joins]}))
		case vm.StepWhere:
			view.Count = rows(count(flowi.WorkbenchQuestion{From: q.From, Joins: q.Joins, Where: q.Where}))
		case vm.StepGroup:
			if res, ok := ask(flowi.WorkbenchQuestion{From: q.From, Joins: q.Joins, Where: q.Where, GroupBy: q.GroupBy}); ok {
				view.Count = rows(rowsListed(res))
			}
		case vm.StepShow:
			view.Count = rows(rowsListed(flowi.WorkbenchResult{Rows: make([][]any, len(out.Rows)), Truncated: out.Truncated}))
			if vm.OneTotal(q) {
				view.Count = ""
				if res, ok := ask(flowi.WorkbenchQuestion{From: q.From, Joins: q.Joins, Where: q.Where, Show: q.Show}); ok && len(res.Rows) == 1 && len(res.Rows[0]) == 1 {
					view.Count = answerOf(res).Rows[0][0]
				}
			}
		}
		out.Steps = append(out.Steps, view)
	}
	if !vm.RowsAsked(q) || out.Error != "" {
		return
	}
	kept := flowi.WorkbenchQuestion{From: q.From, Joins: q.Joins, Where: q.Where, SortBy: q.SortBy, Descending: q.Descending}
	if res, ok := ask(kept); ok {
		v := answerOf(res)
		out.Kept = &WorkbenchRowsView{Columns: v.Columns, Rows: v.Rows, Total: count(flowi.WorkbenchQuestion{From: q.From, Joins: q.Joins, Where: q.Where})}
	}
}

// rowsListed is how many rows a result has, with a + when there were more than were read.
func rowsListed(res flowi.WorkbenchResult) string {
	n := strconv.Itoa(len(res.Rows))
	if res.Truncated {
		n += "+"
	}
	return n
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
	out := WorkbenchAnswer{Columns: nonNilStrings(res.Columns), Rows: make([][]string, len(res.Rows)), Truncated: res.Truncated, Millis: res.Duration.Milliseconds(), Tables: tableViews(res.Tables), Steps: []WorkbenchStepView{}}
	for i, row := range res.Rows {
		out.Rows[i] = make([]string, len(row))
		for c, v := range row {
			out.Rows[i][c] = cellText(v)
		}
	}
	vm.BoolWords(out.Columns, out.Rows, res.Tables)
	if res.Chart != nil {
		out.Chart = chartView(res.Chart)
		for i := range out.Chart.Labels {
			vm.BoolWords([]string{res.Chart.LabelColumn}, [][]string{out.Chart.Labels[i : i+1]}, res.Tables)
		}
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
