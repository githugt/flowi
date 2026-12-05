// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"testing"
)

// everything is a source with a name of every kind, so one list shows what a template offers and in which order.
func everything() SuggestSource {
	src := suggestSource()
	src.Collection = []string{"region"}
	src.Kept = []KeptItem{{Name: "example_id", Detail: "kept by create (collection)"}}
	return src
}

// The order is part of what a person sees: the bare names they write most come first (the request's own, what other
// sends kept, then the environment), then the namespaces to pick one from, then the same names under their namespace.
func TestSuggest_Given_a_bare_open_template_Then_everything_is_offered_in_a_fixed_order(t *testing.T) {
	want := []string{
		"id", "page", // the request's own variables
		"example_id",                  // kept by other sends
		"base_url", "tenant", "token", // the environment
		"vars.", "with.", "saved.", "env.", "collection_var.", "secret.", // the namespaces
		"saved.example_id", "vars.id", "vars.page", "env.base_url", "env.tenant", "env.token", "collection_var.region", "secret.password",
	}

	got := texts(Suggest("{{", 2, everything(), Unbounded()))

	if !slices.Equal(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

// Before: a limit was a bare number, 0 meaning "all", so a test could not tell "all" from a limit it forgot to set.
func TestSuggest_Given_options_Then_the_limit_cuts_the_same_list_and_unbounded_is_the_default(t *testing.T) {
	src := everything()
	all := texts(Suggest("{{", 2, src, Unbounded()))
	limited := WithLimit(4)

	byDefault := texts(Suggest("{{", 2, src))
	first := texts(Suggest("{{", 2, src, limited))
	again := texts(Suggest("{{", 2, src, limited)) // the same option, used again
	none := texts(Suggest("{{", 2, src, WithLimit(0)))
	negative := texts(Suggest("{{", 2, src, WithLimit(-3)))

	if !slices.Equal(byDefault, all) || !slices.Equal(none, all) || !slices.Equal(negative, all) {
		t.Fatalf("no limit, 0 and a negative number list everything: %v / %v / %v", byDefault, none, negative)
	}
	if !slices.Equal(first, all[:4]) || !slices.Equal(again, first) {
		t.Fatalf("a limit keeps the first of the same order, every time: %v then %v", first, again)
	}
}

func TestSuggest_Given_a_later_option_Then_it_wins(t *testing.T) {
	got := texts(Suggest("{{", 2, everything(), WithLimit(2), Unbounded()))

	if len(got) <= 2 {
		t.Fatalf("Unbounded after WithLimit lists everything: %v", got)
	}
}

// What each thing typed after the braces offers, with every name listed (no limit hides a missing one).
func TestSuggest_Given_what_is_typed_Then_these_are_offered_in_this_order(t *testing.T) {
	tests := map[string]struct {
		typed string
		want  []string
	}{
		"the start of a namespace word": {"{{va", []string{"vars.", "vars.id", "vars.page"}},
		"with, for a flow step":         {"{{wi", []string{"with."}},
		"with, once typed":              {"{{with.", []string{"with.id", "with.page"}},
		"kept, as a bare name":          {"{{exa", []string{"example_id"}},
		"kept, under saved":             {"{{saved.", []string{"saved.example_id"}},
		"environment, by a bare name":   {"{{t", []string{"tenant", "token"}},
		"environment, in its own":       {"{{env.t", []string{"env.tenant", "env.token"}},
		"the collection's":              {"{{collection_var.", []string{"collection_var.region"}},
		"secrets":                       {"{{secret.", []string{"secret.password"}},
		"generators, sorted":            {"{{$", []string{"$email", "$first-name", "$int", "$uuid-v4"}},
		"a generator by prefix":         {"{{$u", []string{"$uuid-v4"}},
		"nothing that matches":          {"{{zz", nil},
		"case does not matter":          {"{{ENV.BA", []string{"env.base_url"}},
	}
	for name, tc := range tests {
		got := texts(Suggest(tc.typed, len(tc.typed), everything(), Unbounded()))

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q gave %v, want %v", name, tc.typed, got, tc.want)
		}
	}
}

func TestSuggest_Given_a_name_in_two_places_Then_it_is_offered_bare_once_and_each_namespace_keeps_its_own(t *testing.T) {
	src := SuggestSource{Vars: []string{"page"}, Env: []string{"page"}, Kept: []KeptItem{{Name: "page", Detail: "kept"}}}

	bare := texts(Suggest("{{pa", 4, src, Unbounded()))
	namespaced := texts(Suggest("{{vars.", 7, src, Unbounded()))

	if !slices.Equal(bare, []string{"page"}) || !slices.Equal(namespaced, []string{"vars.page"}) {
		t.Fatalf("bare %v namespaced %v", bare, namespaced)
	}
}

func TestSuggest_Given_an_open_template_Then_the_range_to_replace_is_the_word_typed(t *testing.T) {
	text := "https://x/{{ env.ba"

	c := Suggest(text, len(text), everything(), Unbounded())

	if text[c.From:c.To] != "env.ba" {
		t.Fatalf("replaces %q", text[c.From:c.To])
	}
}

// What a check or a filter can start a word with, in the order the field shows it after the names of the response.
func TestExpressionVocabulary_Given_a_request_check_Then_the_roots_come_before_the_functions_and_keywords(t *testing.T) {
	var got []string
	for _, s := range ExpressionVocabulary(ExprRequestCheck) {
		got = append(got, s.Insert)
	}

	roots := got[:7]
	if !slices.Equal(roots, []string{"status", "body", "headers", "response.", "request.", "env.", "vars."}) {
		t.Fatalf("roots %v", roots)
	}
	if i, j := slices.Index(got, "len("), slices.Index(got, "empty"); i < 7 || j < i {
		t.Fatalf("functions then keywords after the roots: len( at %d, empty at %d", i, j)
	}
}
