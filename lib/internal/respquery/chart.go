// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"fmt"
	"strings"

	"github.com/githugt/flowi/lib/dataset"
)

// maxChartBars is the most bars drawn: more is a table, not a chart.
const maxChartBars = 40

// Chart is a bar chart the rows suit: one label and one number for each row.
type Chart struct {
	LabelColumn string
	ValueColumn string
	Labels      []string
	Values      []float64
}

// SuggestChart picks a text column for the labels and the first numeric column for the bars, when there are two to
// maxChartBars rows and every value of the number column is a number. It is nil when the rows do not suit a chart.
func SuggestChart(res dataset.Result) *Chart {
	if len(res.Rows) < 2 || len(res.Rows) > maxChartBars || len(res.Columns) < 2 {
		return nil
	}
	valueCol := -1
	for c, name := range res.Columns {
		if !allNumbers(res.Rows, c) {
			continue
		}
		if valueCol < 0 {
			valueCol = c // the fallback: the first number, even an id
		}
		if !looksLikeID(name) {
			valueCol = c
			break
		}
	}
	if valueCol < 0 {
		return nil
	}
	labelCol := -1
	for c := range res.Columns {
		if c != valueCol && !allNumbers(res.Rows, c) {
			labelCol = c
			break
		}
	}
	if labelCol < 0 { // every column is a number: label by the first one that is not the bars
		for c := range res.Columns {
			if c != valueCol {
				labelCol = c
				break
			}
		}
	}
	chart := &Chart{LabelColumn: res.Columns[labelCol], ValueColumn: res.Columns[valueCol]}
	for _, row := range res.Rows {
		f, _ := number(row[valueCol])
		chart.Labels = append(chart.Labels, fmt.Sprint(row[labelCol]))
		chart.Values = append(chart.Values, f)
	}
	return chart
}

func allNumbers(rows [][]any, c int) bool {
	for _, row := range rows {
		if _, ok := number(row[c]); !ok {
			return false
		}
	}
	return true
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	case string:
		return 0, false
	}
	return 0, false
}

// looksLikeID says a column is an identifier, which is a poor thing to draw bars of: id, user_id, orderId.
func looksLikeID(name string) bool {
	lower := strings.ToLower(name)
	return lower == "id" || strings.HasSuffix(lower, "_id") || strings.HasSuffix(name, "Id")
}
