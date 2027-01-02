// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"

	flowi "github.com/githugt/flowi/lib"
)

// MaxLoadRows is how many rows of data a load test takes: more is a file that belongs on the command line.
const MaxLoadRows = 10000

// ParseLoadData reads rows of values for a flow's inputs from CSV text: the first line names the inputs, each line
// after it is one row. Blank lines are skipped; an empty text is no rows.
func ParseLoadData(text string) ([]map[string]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	r := csv.NewReader(strings.NewReader(text))
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("the data is not CSV: %w", err)
	}
	if len(records) < 2 {
		return nil, errors.New("the data needs a first line naming the inputs and at least one row below it")
	}
	head := records[0]
	for i, h := range head {
		head[i] = strings.TrimSpace(h)
		if head[i] == "" {
			return nil, fmt.Errorf("column %d has no name in the first line", i+1)
		}
	}
	if len(records)-1 > MaxLoadRows {
		return nil, fmt.Errorf("the data has %d rows; a load test takes up to %d", len(records)-1, MaxLoadRows)
	}
	rows := make([]map[string]string, 0, len(records)-1)
	for _, rec := range records[1:] {
		row := make(map[string]string, len(head))
		for i, h := range head {
			if i < len(rec) {
				row[h] = rec[i]
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// DataColumns is the first line of CSV data: the names of the inputs its rows fill, in order.
func DataColumns(text string) []string {
	r := csv.NewReader(strings.NewReader(text))
	r.TrimLeadingSpace = true
	head, err := r.Read()
	if err != nil {
		return nil
	}
	for i := range head {
		head[i] = strings.TrimSpace(head[i])
	}
	return head
}

// LoadStepView is a step of the flow over a load test, set beside the same step in the test before (the baseline).
type LoadStepView struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Count       int     `json:"count"`
	Errors      int     `json:"errors"`
	P50         float64 `json:"p50"`
	P95         float64 `json:"p95"`
	P99         float64 `json:"p99"`
	Max         float64 `json:"max"`
	HasBaseline bool    `json:"hasBaseline"`
	BaselineP95 float64 `json:"baselineP95"`
	// ChangePct is how much slower (+) or faster (−) the p95 is than the baseline's, in percent; 0 without a baseline.
	ChangePct float64 `json:"changePct"`
}

// LoadSteps lists the steps of a result with the change of their p95 against prev (nil: no baseline).
func LoadSteps(res flowi.LoadResult, prev *flowi.LoadResult) []LoadStepView {
	before := map[string]flowi.LoadStats{}
	if prev != nil {
		for _, s := range prev.Steps {
			before[s.ID] = s.Stats
		}
	}
	out := make([]LoadStepView, 0, len(res.Steps))
	for _, s := range res.Steps {
		v := LoadStepView{ID: s.ID, Name: cmp.Or(s.Name, s.ID), Count: s.Stats.Count, Errors: s.Stats.Errors, P50: s.Stats.P50, P95: s.Stats.P95, P99: s.Stats.P99, Max: s.Stats.Max}
		if b, ok := before[s.ID]; ok && b.Count > 0 && b.P95 > 0 {
			v.HasBaseline, v.BaselineP95 = true, b.P95
			v.ChangePct = (s.Stats.P95 - b.P95) / b.P95 * 100
		}
		out = append(out, v)
	}
	return out
}

// Thin keeps at most that many points of a series, evenly spread, always the last: a chart has no use for more than it has
// pixels, and the window is sent the series every second.
func Thin(series []flowi.LoadPoint, most int) []flowi.LoadPoint {
	if most < 2 || len(series) <= most {
		return append([]flowi.LoadPoint{}, series...)
	}
	out := make([]flowi.LoadPoint, 0, most)
	step := float64(len(series)-1) / float64(most-1)
	for i := 0; i < most; i++ {
		out = append(out, series[int(float64(i)*step+0.5)])
	}
	return out
}
