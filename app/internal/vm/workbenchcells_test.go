// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"reflect"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
	flowi "github.com/githugt/flowi/lib"
)

// Before: a true or false of the response was shown as 1 or 0.
func TestBoolWords_Given_a_column_of_true_and_false_When_shown_Then_the_words_are_written_and_numbers_are_left(t *testing.T) {
	tables := []flowi.WorkbenchTable{
		{Name: "a", Columns: []string{"ok", "n", "both"}, Kinds: []string{"bool", "number", "bool"}},
		{Name: "b", Columns: []string{"ok", "both"}, Kinds: []string{"bool", "number"}},
	}
	rows := [][]string{{"1", "1", "1", "0"}, {"0", "0", "0", "null"}}

	vm.BoolWords([]string{"ok", "n", "both", "b_ok"}, rows, tables)

	want := [][]string{{"true", "1", "1", "false"}, {"false", "0", "0", "null"}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("%v", rows)
	}
}
