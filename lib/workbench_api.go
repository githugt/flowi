// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/respquery"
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
	Rows    int
	Note    string // where the rows were found in the body
}

// WorkbenchChart is a bar chart the rows suit.
type WorkbenchChart struct {
	LabelColumn string
	ValueColumn string
	Labels      []string
	Values      []float64
}

// WorkbenchResult is the answer to a question about responses.
type WorkbenchResult struct {
	Columns   []string
	Rows      [][]any
	Truncated bool
	Duration  time.Duration
	Tables    []WorkbenchTable
	Chart     *WorkbenchChart
}

// WorkbenchChoices lists the stored responses of the open collections that can be asked about, request by request, the
// newest first within a request.
func (fa Responses) WorkbenchChoices() []WorkbenchChoice {
	var out []WorkbenchChoice
	for _, c := range fa.w.Collections().List() {
		for _, r := range c.Requests {
			t := RequestTarget{Collection: c.Manifest.ID, Request: r.ID}
			stored, err := fa.Stored(t)
			if err != nil {
				continue
			}
			slices.SortStableFunc(stored, func(a, b StoredResponse) int { return b.At.Compare(a.At) })
			for _, s := range stored {
				out = append(out, WorkbenchChoice{
					Ref:            WorkbenchRef{Target: t, Kind: s.Kind, Version: s.Version, Name: s.Name},
					CollectionName: c.Manifest.Name, RequestPath: r.Path, RequestName: r.Name, Status: s.Status, At: s.At,
				})
			}
		}
	}
	return out
}

// Ask runs a SQL statement over the stored responses (a table for each, named by its source) or a JSONPath over the first
// of them, and says how to chart the rows when they suit it. A statement that would change anything is refused.
func (fa Responses) Ask(ctx context.Context, sources []WorkbenchSource, mode, statement string, limit int) (WorkbenchResult, error) {
	bodies := make([]WorkbenchBody, len(sources))
	for i, s := range sources {
		text, err := fa.bodyOf(s.Ref)
		if err != nil {
			return WorkbenchResult{}, err
		}
		bodies[i] = WorkbenchBody{Name: s.Name, Body: text}
	}
	return AskBodies(ctx, bodies, mode, statement, limit)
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
	sources := make([]respquery.Source, len(bodies))
	for i, b := range bodies {
		sources[i] = respquery.Source{Name: b.Name, Body: b.Body}
	}
	res, err := respquery.Run(ctx, mode, sources, statement, limit)
	out := WorkbenchResult{Columns: res.Columns, Rows: res.Rows, Truncated: res.Truncated, Duration: res.Duration}
	for _, t := range res.Tables {
		out.Tables = append(out.Tables, WorkbenchTable{Name: t.Name, Columns: t.Columns, Rows: t.Rows, Note: t.Note})
	}
	if res.Chart != nil {
		out.Chart = &WorkbenchChart{LabelColumn: res.Chart.LabelColumn, ValueColumn: res.Chart.ValueColumn, Labels: res.Chart.Labels, Values: res.Chart.Values}
	}
	return out, err
}

// bodyOf is the text of the body of a stored response.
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
	return rec.Body.Text, nil
}
