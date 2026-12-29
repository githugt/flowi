// SPDX-License-Identifier: Apache-2.0

package notebook

import (
	"strings"
	"testing"
)

const cellsPage = "# Orders\n\nCreate one:\n\n```flowi\nname: create\nrequest: orders/create\n```\n<!-- flowi:result -->\n> ✓ 201 POST in 12ms\n<!-- /flowi:result -->\n\nThen read it:\n\n```flowi\nrequest: orders/get\n```\n<!-- flowi:result -->\n> ✗ 404 GET in 3ms\n<!-- /flowi:result -->\n\nEnd.\n"

func TestCells_Given_a_page_with_results_Then_joining_the_cells_gives_the_page_back(t *testing.T) {
	// Before: n/a. An editor that thinks in cells must not change a byte of the cells it does not touch.
	nb := Parse(cellsPage)

	cells := nb.Cells()

	if got := Join(cells, nil); got != cellsPage {
		t.Errorf("round trip:\n%q\nwant\n%q", got, cellsPage)
	}
	kinds := ""
	for _, c := range cells {
		if c.Markdown() {
			kinds += "m"
		} else {
			kinds += "b"
		}
	}
	if kinds != "mbmbm" {
		t.Errorf("kinds = %s", kinds)
	}
}

func TestCellSavedStatus_Given_results_Then_the_verdict_and_line_are_read(t *testing.T) {
	cells := Parse(cellsPage).Cells()

	s1, line1 := cells[1].SavedStatus()
	s2, _ := cells[3].SavedStatus()
	none, _ := BlockCell(Block{Request: "a"}).SavedStatus()

	if s1 != "passed" || !strings.HasPrefix(line1, "201 POST") || s2 != "failed" || none != "" {
		t.Errorf("%q %q %q %q", s1, line1, s2, none)
	}
}

func TestJoin_Given_a_new_cell_Then_it_is_set_apart_and_the_others_are_not_touched(t *testing.T) {
	src := "# T\nintro\n```flowi\nrequest: a\n```\nafter\n"
	cells := Parse(src).Cells()
	cells = append(cells[:1], append([]Cell{MarkdownCell("new")}, cells[1:]...)...)

	got := Join(cells, []bool{false, true, true, false})

	want := "# T\nintro\n\nnew\n\n```flowi\nrequest: a\n```\nafter\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
