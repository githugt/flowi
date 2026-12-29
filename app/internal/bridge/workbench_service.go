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
	Rows    int      `json:"rows"`
	Note    string   `json:"note"`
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
		if strings.HasPrefix(string(c.Ref.Target.Collection), "scratch") {
			continue
		}
		v.Choices = append(v.Choices, WorkbenchChoiceView{
			ID:         choiceID(c.Ref),
			Collection: c.CollectionName, Request: c.RequestName, Path: c.RequestPath,
			What:      whatOf(c),
			TableName: tableNameFor(c),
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

// Ask runs the question. A failure is the answer's Error, so the screen shows it next to the statement.
func (s *WorkbenchService) Ask(in WorkbenchAsk) WorkbenchAnswer {
	empty := WorkbenchAnswer{Columns: []string{}, Rows: [][]string{}, Tables: []WorkbenchTableView{}}
	if s.app.workbench == nil {
		empty.Error = errNoWorkbench.Error()
		return empty
	}
	sources := make([]flowi.WorkbenchSource, 0, len(in.Sources))
	for _, src := range in.Sources {
		ref, err := parseChoice(src.Choice)
		if err != nil {
			empty.Error = err.Error()
			return empty
		}
		sources = append(sources, flowi.WorkbenchSource{Ref: ref, Name: src.Name})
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

func answerOf(res flowi.WorkbenchResult) WorkbenchAnswer {
	out := WorkbenchAnswer{Columns: nonNilStrings(res.Columns), Rows: make([][]string, len(res.Rows)), Truncated: res.Truncated, Millis: res.Duration.Milliseconds(), Tables: []WorkbenchTableView{}}
	for i, row := range res.Rows {
		out.Rows[i] = make([]string, len(row))
		for c, v := range row {
			out.Rows[i][c] = cellText(v)
		}
	}
	for _, t := range res.Tables {
		out.Tables = append(out.Tables, WorkbenchTableView{Name: t.Name, Columns: nonNilStrings(t.Columns), Rows: t.Rows, Note: t.Note})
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
