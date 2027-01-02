// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestURLWithQuery_should_append_the_params_that_have_a_name(t *testing.T) {
	tests := map[string]struct {
		base  string
		query []model.KeyValue
		want  string
	}{
		"none":            {"http://x/a", nil, "http://x/a"},
		"two":             {"http://x/a", []model.KeyValue{{Key: "a", Value: "1"}, {Key: "b", Value: "{{env.x}}"}}, "http://x/a?a=1&b={{env.x}}"},
		"empty row":       {"http://x/a", []model.KeyValue{{Key: "", Value: ""}, {Key: "a", Value: ""}}, "http://x/a?a="},
		"base has a ?":    {"http://x/a?z=9", []model.KeyValue{{Key: "a", Value: "1"}}, "http://x/a?z=9&a=1"},
		"only empty rows": {"http://x/a", []model.KeyValue{{}}, "http://x/a"},
	}
	for name, tc := range tests {
		if got := URLWithQuery(tc.base, tc.query); got != tc.want {
			t.Errorf("%s: got %q want %q", name, got, tc.want)
		}
	}
}

func TestSplitURL_should_move_the_query_string_into_params_and_keep_their_descriptions(t *testing.T) {
	old := []model.KeyValue{{Key: "page", Value: "1", Description: "which page"}}

	base, query := SplitURL("http://x/a?page=2&sort=name&flag&t={{env.a}}?b=1&c={{ x ?? \"&\" }}", old)

	want := []model.KeyValue{{Key: "page", Value: "2", Description: "which page"}, {Key: "sort", Value: "name"}, {Key: "flag"},
		{Key: "t", Value: "{{env.a}}?b=1"}, {Key: "c", Value: `{{ x ?? "&" }}`}}
	if base != "http://x/a" || len(query) != len(want) {
		t.Fatalf("base %q query %+v", base, query)
	}
	for i := range want {
		if query[i] != want[i] {
			t.Errorf("param %d: got %+v want %+v", i, query[i], want[i])
		}
	}
}

func TestSplitURL_Given_no_query_Then_params_are_empty(t *testing.T) {
	base, query := SplitURL("{{env.base_url}}/users", []model.KeyValue{{Key: "a", Value: "1"}})

	if base != "{{env.base_url}}/users" || len(query) != 0 {
		t.Fatalf("base %q query %+v", base, query)
	}
}

// A ? inside {{ }} belongs to the expression, not to the query string.
func TestSplitURL_should_not_split_inside_a_template(t *testing.T) {
	base, query := SplitURL(`http://x/{{ a ? "b" : "c" }}?q=1`, nil)

	if base != `http://x/{{ a ? "b" : "c" }}` || len(query) != 1 || query[0].Key != "q" {
		t.Fatalf("base %q query %+v", base, query)
	}
}

func TestURLBar_Given_switched_off_params_Then_the_bar_shows_only_what_is_sent_and_typing_keeps_the_rest(t *testing.T) {
	// Before: a parameter could not be switched off, so the bar and the Params list always agreed.
	query := []model.KeyValue{{Key: "page", Value: "1"}, {Key: "debug", Value: "1", Disabled: true, Description: "noisy"}}

	shown := URLWithQuery("http://x/a", query)
	_, edited := SplitURL("http://x/a?page=2", query)
	_, cleared := SplitURL("http://x/a", query)
	_, retyped := SplitURL("http://x/a?debug=7", query)

	if shown != "http://x/a?page=1" {
		t.Errorf("bar %q", shown)
	}
	if len(edited) != 2 || edited[0].Value != "2" || edited[1].Key != "debug" || !edited[1].Disabled || edited[1].Description != "noisy" {
		t.Errorf("edited %+v", edited)
	}
	if len(cleared) != 1 || cleared[0].Key != "debug" || !cleared[0].Disabled {
		t.Errorf("cleared %+v", cleared)
	}
	if len(retyped) != 1 || retyped[0].Disabled || retyped[0].Value != "7" {
		t.Errorf("typing a switched-off name again turns it on once, not twice: %+v", retyped)
	}
}

// Before: a saved URL that already held a query showed "No query parameters".
func TestWithOwnQuery_Given_a_query_written_in_the_URL_When_shown_Then_it_is_among_the_rows_decoded_and_the_URL_stays(t *testing.T) {
	// Arrange
	v := model.RequestVersion{URL: "{{env.base}}/orders?limit=100&q=a%20b&x={{vars.y}}", Query: []model.KeyValue{{Key: "page", Value: "2"}}}

	// Act
	got := WithOwnQuery(v)

	// Assert
	want := []model.KeyValue{{Key: "limit", Value: "100"}, {Key: "q", Value: "a b"}, {Key: "x", Value: "{{vars.y}}"}, {Key: "page", Value: "2"}}
	if got.URL != v.URL || !slices.Equal(got.Query, want) {
		t.Fatalf("url %q query %+v", got.URL, got.Query)
	}
}

func TestOwnQuery_Given_no_query_or_a_fragment_When_split_Then_the_URL_is_left_alone(t *testing.T) {
	for _, raw := range []string{"http://x/a", "http://x/a?b=1#top", `{{env.u ?? "http://x"}}/a`} {
		// Act
		base, rows := OwnQuery(raw)

		// Assert
		if base != raw || rows != nil {
			t.Errorf("%q: base %q rows %+v", raw, base, rows)
		}
	}
}

// Before: a pasted %20 was kept as text in the row and sent as %2520.
func TestSplitURL_Given_escapes_in_a_pasted_query_When_split_Then_the_rows_hold_what_they_stand_for(t *testing.T) {
	// Arrange
	pasted := `http://x/a%20b?q=a%20b&tag%5B%5D=x%26y&phone=+91&half=100%&bin=%FF&t={{ n % 2 }}%2F`

	// Act
	base, rows := SplitURL(pasted, nil)

	// Assert
	want := []model.KeyValue{{Key: "q", Value: "a b"}, {Key: "tag[]", Value: "x&y"}, {Key: "phone", Value: "+91"},
		{Key: "half", Value: "100%"}, {Key: "bin", Value: "%FF"}, {Key: "t", Value: "{{ n % 2 }}/"}}
	if base != "http://x/a%20b" || !slices.Equal(rows, want) {
		t.Fatalf("base %q rows %+v", base, rows)
	}
}

// Before: an & in a value split it in two as soon as the bar was edited.
func TestURLBar_Given_rows_the_bar_could_misread_When_shown_and_read_back_Then_they_are_unchanged(t *testing.T) {
	// Arrange
	rows := []model.KeyValue{{Key: "a=b", Value: "x&y"}, {Key: "literal", Value: "a%20b"}, {Key: "half", Value: "100%"},
		{Key: "lines", Value: "one\ntwo"}, {Key: "t", Value: "{{ a && b }}"}, {Key: "eq", Value: "k=v"}}

	// Act
	shown := URLWithQuery("http://x/a", rows)
	_, got := SplitURL(shown, nil)

	// Assert
	if want := "http://x/a?a%3Db=x%26y&literal=a%2520b&half=100%&lines=one%0Atwo&t={{ a && b }}&eq=k=v"; shown != want {
		t.Errorf("bar %q want %q", shown, want)
	}
	if !slices.Equal(got, rows) {
		t.Errorf("rows %+v", got)
	}
}

// Before: "web+app" was sent as "web%2Bapp" with nothing to say why.
func TestPlusNote_Given_a_value_with_a_plus_Then_it_says_how_it_is_sent(t *testing.T) {
	typed := PlusNote([]model.KeyValue{{Key: "q", Value: "web+app"}})
	quiet := PlusNote([]model.KeyValue{{Key: "q", Value: "web app"}, {Key: "n", Value: "{{ a + b }}"}, {Key: "off", Value: "+1", Disabled: true}})

	if !strings.Contains(typed, "%2B") || quiet != "" {
		t.Fatalf("typed %q, quiet %q", typed, quiet)
	}
}
