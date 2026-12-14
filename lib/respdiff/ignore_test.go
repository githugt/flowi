// SPDX-License-Identifier: Apache-2.0

package respdiff_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/respdiff"
)

func TestCompare_Given_ignore_patterns_When_a_field_changes_Then_it_is_left_out_and_counted(t *testing.T) {
	// Before: the ignore rules were parsed and applied in the window's TypeScript, so the command line could not use them.
	older := jsonRec(200, map[string]any{"at": "1", "items": []any{map[string]any{"id": 1.0, "n": 1.0}, map[string]any{"id": 2.0, "n": 1.0}}})
	newer := jsonRec(200, map[string]any{"at": "2", "items": []any{map[string]any{"id": 3.0, "n": 2.0}, map[string]any{"id": 4.0, "n": 1.0}}})

	d := respdiff.Compare(older, newer, respdiff.Options{Ignore: []string{"$.at", "$.items[*].id", "not a path"}})

	got := strings.Join(paths(d.Body), "|")
	if got != `changed $.items[0].n "1"→"2"` || d.Ignored != 3 {
		t.Fatalf("got %q ignored %d", got, d.Ignored)
	}
}

func TestPattern_Given_each_spelling_When_matched_Then_the_same_field_is_found(t *testing.T) {
	tests := []struct {
		pattern, path string
		want          bool
	}{
		{"$.a.b", "$.a.b", true},
		{"$['a']['x-id']", `$.a["x-id"]`, true},
		{"$.a['x-id']", `$.a["x-id"]`, true},
		{`$.a["x id"]`, `$.a["x id"]`, true},
		{"$.a[*]", "$.a[3]", true},
		{"$.a[*]", "$.a.b", false},
		{"$.a[2]", "$.a[3]", false},
		{"$.a", "$.a.b", false},
		{"$.a['it\\'s']", `$.a["it's"]`, true},
	}

	for _, tt := range tests {
		p, err := respdiff.ParsePattern(tt.pattern)
		if err != nil {
			t.Fatalf("%q: %v", tt.pattern, err)
		}
		if got := p.Matches(tt.path); got != tt.want {
			t.Errorf("%q matches %q = %v, want %v", tt.pattern, tt.path, got, tt.want)
		}
	}
}

func TestParsePattern_Given_text_that_is_not_a_path_Then_it_is_refused(t *testing.T) {
	for _, s := range []string{"", "a.b", "$.", "$.a[", "$.a[x]", "$[-1]", "$.a['b"} {
		if _, err := respdiff.ParsePattern(s); err == nil {
			t.Errorf("%q was accepted", s)
		}
	}
}

func TestPatternOf_Given_a_path_with_list_positions_Then_every_position_is_any(t *testing.T) {
	got, err := respdiff.PatternOf(`$.items[3]["x id"].price[0]`)

	if err != nil || got != `$.items[*]["x id"].price[*]` {
		t.Fatalf("got %q, %v", got, err)
	}
}
