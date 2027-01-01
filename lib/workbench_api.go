// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/respquery"
	"github.com/githugt/flowi/lib/transport"

	"golang.org/x/sync/errgroup"
)

// Workbench modes: how the statement is read.
const (
	WorkbenchSQL  = respquery.ModeSQL  // SQL over a table for each response
	WorkbenchPath = respquery.ModePath // a JSONPath over the first response
)

// WorkbenchRef names one stored response: a response a send kept, or a pinned example, of a request.
type WorkbenchRef struct {
	Target  RequestTarget
	Kind    string // StoredSaved or StoredExample
	Version string // "" for an example
	Name    string // "last", a status, or the name of an example
}

// WorkbenchChoice is a stored response that can be asked about, with what the person needs to pick it.
type WorkbenchChoice struct {
	Ref            WorkbenchRef
	CollectionName string
	RequestPath    string
	RequestName    string
	Status         int
	At             time.Time
	Rows           int // the rows its table would have
}

// WorkbenchSource is a response and the name its table has in a SQL statement.
type WorkbenchSource struct {
	Ref  WorkbenchRef
	Name string
}

// WorkbenchTable describes the table a response became.
type WorkbenchTable struct {
	Name    string
	Columns []string
	Kinds   []string // "number", "bool" or "text", one for each column
	Rows    int
	Note    string // where the rows were found in the body
}

// WorkbenchQuestion is a question put together from choices rather than written. A column in it is named "table.column".
type WorkbenchQuestion = respquery.Question

// WorkbenchJoin adds a table to a question, on the columns that match.
type WorkbenchJoin = respquery.Join

// WorkbenchCondition keeps the rows of a question whose column passes a test.
type WorkbenchCondition = respquery.Condition

// WorkbenchShow is one column of a question's answer: as it is, counted, totalled, averaged, smallest or largest.
type WorkbenchShow = respquery.Show

// WorkbenchChart is a bar chart the rows suit.
type WorkbenchChart struct {
	LabelColumn string
	ValueColumn string
	Labels      []string
	Values      []float64
}

// WorkbenchProblem is what is wrong with a statement: a message, where in it (byte offsets, -1 for the whole), and what
// to write there instead when there is a good guess.
type WorkbenchProblem = respquery.Problem

// WorkbenchResult is the answer to a question about responses.
type WorkbenchResult struct {
	Columns   []string
	Rows      [][]any
	Truncated bool
	Duration  time.Duration
	Tables    []WorkbenchTable
	Chart     *WorkbenchChart
	// Problem is set with the error of a statement that could not be run.
	Problem *WorkbenchProblem
}

// WorkbenchChoices lists the stored responses of the open collections that can be asked about (those whose body is a
// JSON object or list), request by request, the newest first within a request.
func (fa Responses) WorkbenchChoices() []WorkbenchChoice {
	var all []WorkbenchChoice
	for _, c := range fa.w.Collections().List() {
		for _, r := range c.Requests {
			t := RequestTarget{Collection: c.Manifest.ID, Request: r.ID}
			stored, err := fa.Stored(t)
			if err != nil {
				continue
			}
			slices.SortStableFunc(stored, func(a, b StoredResponse) int { return b.At.Compare(a.At) })
			for _, s := range stored {
				all = append(all, WorkbenchChoice{
					Ref:            WorkbenchRef{Target: t, Kind: s.Kind, Version: s.Version, Name: s.Name},
					CollectionName: c.Manifest.Name, RequestPath: r.Path, RequestName: r.Name, Status: s.Status, At: s.At,
				})
			}
		}
	}
	// Each body is read and parsed to count its rows, several at once: a workspace with many responses took seconds.
	queryable := make([]bool, len(all))
	var g errgroup.Group
	g.SetLimit(runtime.GOMAXPROCS(0))
	for i := range all {
		g.Go(func() error {
			all[i].Rows, queryable[i] = fa.rowsOf(all[i].Ref)
			return nil
		})
	}
	_ = g.Wait() // a response that cannot be asked about is left out, not an error
	var out []WorkbenchChoice
	for i, choice := range all {
		if queryable[i] {
			out = append(out, choice)
		}
	}
	return out
}

// rowsOf counts the rows of the table a stored response makes, and says whether it makes one.
func (fa Responses) rowsOf(ref WorkbenchRef) (int, bool) {
	body, err := fa.bodyOf(ref)
	if first := strings.TrimSpace(body); err != nil || first == "" || first[0] != '{' && first[0] != '[' {
		return 0, false
	}
	table, _, err := respquery.Table("t", body)
	if err != nil {
		return 0, false
	}
	return len(table.Rows), true
}

// Ask runs a SQL statement over the stored responses (a table for each, named by its source) or a JSONPath over the first
// of them, and says how to chart the rows when they suit it. A statement that would change anything is refused.
func (fa Responses) Ask(ctx context.Context, sources []WorkbenchSource, mode, statement string, limit int) (WorkbenchResult, error) {
	bodies, err := fa.bodies(sources)
	if err != nil {
		return WorkbenchResult{}, err
	}
	return AskBodies(ctx, bodies, mode, statement, limit)
}

// Describe says what table each source makes, without asking anything.
func (fa Responses) Describe(sources []WorkbenchSource) ([]WorkbenchTable, error) {
	bodies, err := fa.bodies(sources)
	if err != nil {
		return nil, err
	}
	return DescribeBodies(bodies)
}

// Build writes the question as SQL and runs it over the stored responses. The statement comes back with the answer, so
// that it can be read and changed.
func (fa Responses) Build(ctx context.Context, sources []WorkbenchSource, q WorkbenchQuestion, limit int) (string, WorkbenchResult, error) {
	bodies, err := fa.bodies(sources)
	if err != nil {
		return "", WorkbenchResult{}, err
	}
	return BuildBodies(ctx, bodies, q, limit)
}

func (fa Responses) bodies(sources []WorkbenchSource) ([]WorkbenchBody, error) {
	bodies := make([]WorkbenchBody, len(sources))
	for i, s := range sources {
		text, err := fa.bodyOf(s.Ref)
		if err != nil {
			return nil, err
		}
		bodies[i] = WorkbenchBody{Name: s.Name, Body: text}
	}
	return bodies, nil
}

// DescribeBodies is Describe for bodies that are already in hand.
func DescribeBodies(bodies []WorkbenchBody) ([]WorkbenchTable, error) {
	_, infos, err := respquery.Tables(sourcesOf(bodies))
	if err != nil {
		return nil, err
	}
	return tablesOf(infos), nil
}

// BuildBodies is Build for bodies that are already in hand.
func BuildBodies(ctx context.Context, bodies []WorkbenchBody, q WorkbenchQuestion, limit int) (string, WorkbenchResult, error) {
	_, infos, err := respquery.Tables(sourcesOf(bodies))
	if err != nil {
		return "", WorkbenchResult{}, err
	}
	statement, err := respquery.SQL(q, infos)
	if err != nil {
		return "", WorkbenchResult{Tables: tablesOf(infos)}, err
	}
	res, err := AskBodies(ctx, bodies, WorkbenchSQL, statement, limit)
	return statement, res, err
}

// ReadWorkbenchSQL is the question a statement asks, over tables as Describe gave them: false when the statement says
// something a question cannot, so that choices are never shown for a statement they would change.
func ReadWorkbenchSQL(statement string, tables []WorkbenchTable) (WorkbenchQuestion, bool) {
	infos := make([]respquery.TableInfo, len(tables))
	for i, t := range tables {
		infos[i] = respquery.TableInfo{Name: t.Name, Columns: t.Columns, Kinds: t.Kinds, Rows: t.Rows}
	}
	return respquery.Read(statement, infos)
}

// WorkbenchSuggestJoin finds the columns two tables are most likely joined on: left is "table.column" of from, right a
// column of other.
func WorkbenchSuggestJoin(from, other WorkbenchTable) (left, right string, ok bool) {
	info := func(t WorkbenchTable) respquery.TableInfo {
		return respquery.TableInfo{Name: t.Name, Columns: t.Columns}
	}
	return respquery.SuggestJoin(info(from), info(other))
}

func sourcesOf(bodies []WorkbenchBody) []respquery.Source {
	sources := make([]respquery.Source, len(bodies))
	for i, b := range bodies {
		sources[i] = respquery.Source{Name: b.Name, Body: b.Body}
	}
	return sources
}

func tablesOf(infos []respquery.TableInfo) []WorkbenchTable {
	var out []WorkbenchTable
	for _, t := range infos {
		out = append(out, WorkbenchTable{Name: t.Name, Columns: t.Columns, Kinds: t.Kinds, Rows: t.Rows, Note: t.Note})
	}
	return out
}

// WorkbenchBody is a response body and the name its table has.
type WorkbenchBody struct {
	Name string
	Body string
}

// AskBodies is Ask for bodies that are already in hand: a response just received, or one from anywhere.
func AskBodies(ctx context.Context, bodies []WorkbenchBody, mode, statement string, limit int) (WorkbenchResult, error) {
	if strings.TrimSpace(statement) == "" {
		if mode == WorkbenchPath {
			return WorkbenchResult{}, errors.New("write a JSONPath to ask with")
		}
		return WorkbenchResult{}, errors.New("write a SQL statement to ask with")
	}
	res, err := respquery.Run(ctx, mode, sourcesOf(bodies), statement, limit)
	out := WorkbenchResult{Columns: res.Columns, Rows: res.Rows, Truncated: res.Truncated, Duration: res.Duration, Tables: tablesOf(res.Tables), Problem: res.Problem}
	if res.Chart != nil {
		out.Chart = &WorkbenchChart{LabelColumn: res.Chart.LabelColumn, ValueColumn: res.Chart.ValueColumn, Labels: res.Chart.Labels, Values: res.Chart.Values}
	}
	return out, err
}

// bodyOf is the text of the body of a stored response. A record of several received messages is the list of them.
func (fa Responses) bodyOf(ref WorkbenchRef) (string, error) {
	file, err := fa.w.storedFile(ref.Target, ref.Kind, ref.Version, ref.Name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(file) //nolint:gosec // storedFile checked every part of the name
	if err != nil {
		return "", fmt.Errorf("reading the stored response: %w", err)
	}
	var rec engine.Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return "", fmt.Errorf("the stored response %s is damaged: %w", ref.Name, err)
	}
	if list, ok := messagesOf(rec); ok {
		return list, nil
	}
	return rec.Body.Text, nil
}

// messagesOf is the messages a record received as one JSON list, when there is more than one: a JSON message as it is,
// any other as text. Before: only the first message of a receive could be asked about.
func messagesOf(rec engine.Record) (string, bool) {
	var list []any
	for _, m := range rec.Messages {
		if m.Direction != transport.DirectionReceived {
			continue
		}
		if json.Valid([]byte(m.Body.Text)) {
			list = append(list, json.RawMessage(m.Body.Text))
		} else {
			list = append(list, m.Body.Text)
		}
	}
	if len(list) < 2 {
		return "", false
	}
	data, err := json.Marshal(list)
	return string(data), err == nil
}
