// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestWorkbenchSteps_Given_a_question_When_said_Then_each_part_is_a_step_in_the_order_it_applies(t *testing.T) {
	// Before: a question was a form of dropdowns, with nothing that said it as a whole.
	q := flowi.WorkbenchQuestion{From: "orders", GroupBy: []string{"orders.customer"}, SortBy: "sum_amount", Descending: true}
	q.Where = []flowi.WorkbenchCondition{{Column: "orders.status", Op: "is", Value: "paid"}}
	q.Show = []flowi.WorkbenchShow{{Func: "sum", Column: "orders.amount"}}

	got := vm.WorkbenchSteps(q, "List orders")

	want := []vm.WorkbenchStep{
		{Kind: "from", Label: "From", Text: "List orders"}, {Kind: "where", Label: "Where", Text: "status = paid"},
		{Kind: "group", Label: "Group by", Text: "customer"}, {Kind: "show", Label: "Show", Text: "total of amount"},
		{Kind: "sort", Label: "Sort by", Text: "sum_amount, largest first"},
	}
	if !slices.Equal(got, want) || !vm.OneTotal(q) || !vm.RowsAsked(q) {
		t.Fatalf("got %+v", got)
	}
}

func TestWorkbenchSteps_Given_parts_not_filled_in_When_said_Then_they_show_what_is_missing(t *testing.T) {
	// Before: an unfinished choice was left out of the query with no sign of it.
	q := flowi.WorkbenchQuestion{From: "orders"}
	q.Joins = []flowi.WorkbenchJoin{{Table: "users"}}
	q.Where = []flowi.WorkbenchCondition{{Column: "orders.total", Op: "gt"}}

	got := vm.WorkbenchSteps(q, "List orders")

	if got[1].Text != "users: choose columns" || got[2].Text != "orders.total > …" || vm.RowsAsked(q) || vm.OneTotal(q) {
		t.Fatalf("got %+v", got)
	}
}
