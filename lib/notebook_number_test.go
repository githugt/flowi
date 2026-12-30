// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"testing"
)

func TestPageOf_Given_blocks_that_set_a_number_Then_the_ones_below_count_on_from_it(t *testing.T) {
	block := func(extra string) string { return "```flowi\n" + extra + "request: a\n```\n" }
	page := pageOf("n", block("")+block("")+"## Part two\n\n"+block("number: 1\n")+block("")+block("number: 10\n")+block(""))

	var shown, set []int
	for _, b := range page.Blocks {
		shown, set = append(shown, b.Number), append(set, b.StartsAt)
	}

	if !slices.Equal(shown, []int{1, 2, 1, 2, 10, 11}) || !slices.Equal(set, []int{0, 0, 1, 0, 10, 0}) {
		t.Fatalf("shown %v, set %v", shown, set)
	}
}
