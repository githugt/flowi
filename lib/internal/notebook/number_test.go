// SPDX-License-Identifier: Apache-2.0

package notebook

import (
	"strings"
	"testing"
)

func TestParse_Given_a_block_with_a_number_When_written_again_Then_the_number_is_kept(t *testing.T) {
	// Before: blocks were numbered by their place only, and a part of a page could not start again from 1.
	nb := Parse("```flowi\nnumber: 5\nrequest: a\n```\n")

	b := nb.Blocks()[0]

	if b.Number != 5 || b.Problem != "" || !strings.HasPrefix(b.YAML(), "number: 5\n") {
		t.Fatalf("number %d, problem %q, yaml %q", b.Number, b.Problem, b.YAML())
	}
}

func TestParse_Given_a_number_that_is_not_one_Then_the_block_says_so(t *testing.T) {
	for _, value := range []string{"0", "-2", "first", "1.5", "10000"} {
		b := Parse("```flowi\nnumber: " + value + "\nrequest: a\n```\n").Blocks()[0]

		if b.Number != 0 || !strings.Contains(b.Problem, "number: is a whole number") {
			t.Errorf("%s: number %d, problem %q", value, b.Number, b.Problem)
		}
	}
}

func TestParse_Given_a_key_this_version_does_not_have_Then_the_problem_names_it(t *testing.T) {
	// Before: "the block is not valid YAML", which sent the reader looking for a typing mistake.
	b := Parse("```flowi\nchart: latency\n```\n").Blocks()[0]

	if !strings.Contains(b.Problem, "does not know chart in a block") {
		t.Fatalf("problem %q", b.Problem)
	}
}
