// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"slices"
	"testing"
)

func paths(d []Difference) []string {
	out := []string{}
	for _, x := range d {
		out = append(out, x.Kind+" "+x.Path)
	}
	return out
}

func TestCompare_Given_two_bodies_Then_it_lists_changed_added_and_removed_fields(t *testing.T) {
	a := map[string]any{"id": "o_1", "total": 49.9, "items": []any{map[string]any{"sku": "a"}}, "gone": true}
	b := map[string]any{"id": "o_1", "total": 54.9, "items": []any{map[string]any{"sku": "a"}, map[string]any{"sku": "b"}}, "discount": "SPRING"}

	got := paths(Compare(a, b, nil))

	if !slices.Equal(got, []string{"added $.discount", "removed $.gone", "added $.items[1]", "changed $.total"}) {
		t.Fatalf("got %v", got)
	}
}

func TestCompare_Given_ignored_paths_Then_they_and_what_is_under_them_are_left_out(t *testing.T) {
	a := map[string]any{"id": "1", "meta": map[string]any{"at": "x"}, "items": []any{map[string]any{"at": "1"}, map[string]any{"at": "2"}}}
	b := map[string]any{"id": "2", "meta": map[string]any{"at": "y"}, "items": []any{map[string]any{"at": "9"}, map[string]any{"at": "8"}}}

	if got := Compare(a, b, []string{"$.id", "$.meta", "$.items[*].at"}); len(got) != 0 {
		t.Fatalf("got %v", paths(got))
	}
}

func TestCompare_Given_the_same_number_written_two_ways_Then_it_is_the_same(t *testing.T) {
	if got := Compare(map[string]any{"n": 1}, map[string]any{"n": 1.0}, nil); len(got) != 0 {
		t.Fatalf("got %v", paths(got))
	}
	if got := Compare(map[string]any{"n": "1"}, map[string]any{"n": 1}, nil); len(got) != 1 {
		t.Fatalf("a string and a number are not the same: %v", paths(got))
	}
}
