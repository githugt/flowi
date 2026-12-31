// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"

	flowi "github.com/githugt/flowi/lib"
)

// The kinds of a step of a question, in the order they apply.
const (
	StepFrom  = "from"
	StepJoin  = "join"
	StepWhere = "where"
	StepGroup = "group"
	StepShow  = "show"
	StepSort  = "sort"
)

// WorkbenchStep is one block of the pipeline a question is drawn as.
type WorkbenchStep struct {
	Kind  string
	Label string
	Text  string
}

// opWord is a condition's test as it is written in a block.
func opWord(op string) string {
	switch op {
	case "is":
		return "="
	case "is_not":
		return "≠"
	case "contains":
		return "contains"
	case "gt":
		return ">"
	case "ge":
		return "≥"
	case "lt":
		return "<"
	case "le":
		return "≤"
	case "empty":
		return "is empty"
	case "present":
		return "has a value"
	}
	return op
}

// showWord goes before a column a block sums up; "" for a column shown as it is.
func showWord(function string) string {
	switch function {
	case "sum":
		return "total of "
	case "avg":
		return "average of "
	case "min":
		return "smallest "
	case "max":
		return "largest "
	}
	return ""
}

// WorkbenchSteps says a question as the steps that are applied to the response called from. A part that is not filled
// in yet is said as such, so its block can be found and finished.
func WorkbenchSteps(q flowi.WorkbenchQuestion, from string) []WorkbenchStep {
	// With one table a column needs no table in front of it.
	name := func(ref string) string {
		if rest, ok := strings.CutPrefix(ref, q.From+"."); ok && len(q.Joins) == 0 {
			return rest
		}
		return ref
	}
	steps := []WorkbenchStep{{Kind: StepFrom, Label: "From", Text: from}}
	for _, j := range q.Joins {
		text := j.Table
		if j.Left == "" || j.Right == "" {
			text += ": choose columns"
		}
		steps = append(steps, WorkbenchStep{Kind: StepJoin, Label: "Join", Text: text})
	}
	var tests []string
	for _, c := range q.Where {
		test := name(c.Column) + " " + opWord(c.Op)
		if c.Op != "empty" && c.Op != "present" {
			if c.Value == "" {
				test += " …"
			} else {
				test += " " + c.Value
			}
		}
		tests = append(tests, test)
	}
	if len(tests) > 0 {
		steps = append(steps, WorkbenchStep{Kind: StepWhere, Label: "Where", Text: strings.Join(tests, " and ")})
	}
	var groups []string
	for _, g := range q.GroupBy {
		groups = append(groups, name(g))
	}
	if len(groups) > 0 {
		steps = append(steps, WorkbenchStep{Kind: StepGroup, Label: "Group by", Text: strings.Join(groups, ", ")})
	}
	var shown []string
	for _, s := range q.Show {
		if s.Func == "count" {
			shown = append(shown, "count of rows")
		} else {
			shown = append(shown, showWord(s.Func)+name(s.Column))
		}
	}
	if len(shown) > 0 {
		steps = append(steps, WorkbenchStep{Kind: StepShow, Label: "Show", Text: strings.Join(shown, ", ")})
	}
	if q.SortBy != "" {
		way := "smallest first"
		if q.Descending {
			way = "largest first"
		}
		steps = append(steps, WorkbenchStep{Kind: StepSort, Label: "Sort by", Text: q.SortBy + ", " + way})
	}
	return steps
}

// OneTotal reports whether a question asks for a single figure per group, which over all the rows is one number.
func OneTotal(q flowi.WorkbenchQuestion) bool {
	return len(q.Show) == 1 && q.Show[0].Func != ""
}

// RowsAsked reports whether the answer to a question is other than its kept rows: they are grouped or summed up.
func RowsAsked(q flowi.WorkbenchQuestion) bool {
	if len(q.GroupBy) > 0 {
		return true
	}
	for _, s := range q.Show {
		if s.Func != "" {
			return true
		}
	}
	return false
}
