// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: a mistake in a statement had no line or column.
func TestPlaceInSQL_Given_a_part_of_the_second_line_When_placed_Then_the_line_is_split_around_it(t *testing.T) {
	statement := "SELECT 'é😀'\nFORM orders\nLIMIT 1"
	start := len("SELECT 'é😀'\n")

	p := vm.PlaceInSQL(statement, start, start+4)

	want := vm.SQLPlace{Line: 2, Column: 1, At: "FORM", After: " orders", Start: 13, End: 17}
	if p != want {
		t.Fatalf("%+v", p)
	}
}

func TestPlaceInSQL_Given_no_place_When_placed_Then_nothing_is_marked(t *testing.T) {
	if p := vm.PlaceInSQL("SELECT 1", -1, -1); p != (vm.SQLPlace{}) {
		t.Fatalf("%+v", p)
	}
}
