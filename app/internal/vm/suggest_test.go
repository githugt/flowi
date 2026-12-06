// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"testing"
)

func suggestSource() SuggestSource {
	return SuggestSource{
		Env:        []string{"base_url", "token", "tenant"},
		Secrets:    []string{"password"},
		Vars:       []string{"id", "page"},
		Generators: []Generator{{Name: "uuid-v4", Detail: "Random UUID"}, {Name: "first-name"}, {Name: "email"}, {Name: "int", Detail: "(min, max)"}},
	}
}

func texts(c Completion) []string {
	var out []string
	for _, it := range c.Items {
		out = append(out, it.Insert)
	}
	return out
}

func TestSuggest_should_filter_generators_by_what_follows_the_dollar(t *testing.T) {
	tests := map[string]struct {
		text string
		want []string
	}{
		"all functions":    {"{{$", []string{"$email", "$first-name", "$int"}},
		"starting at uu":   {"{{$uu", []string{"$uuid-v4"}},
		"no match":         {"{{$zz", nil},
		"after other text": {"http://x/{{$e", []string{"$email"}},
	}
	for name, tc := range tests {
		got := texts(Suggest(tc.text, len(tc.text), suggestSource(), WithLimit(3)))
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
}

// Before: only var.<name> and env.<name> were offered, so the plain {{page}} the engine resolves was never suggested.
func TestSuggest_should_offer_variables_after_two_braces_and_keep_namespaces_apart(t *testing.T) {
	tests := map[string]struct {
		text string
		want []string
	}{
		"just braces":      {"{{", []string{"id", "page", "base_url", "env.base_url", "env.tenant", "env.token", "secret.password", "tenant", "token", "vars.id", "vars.page", "vars.", "with.", "saved.", "env.", "collection_var.", "secret."}},
		"bare prefix":      {"{{pa", []string{"page"}},
		"bare env name":    {"{{te", []string{"tenant"}},
		"env namespace":    {"{{env.t", []string{"env.tenant", "env.token"}},
		"env only":         {"{{env.", []string{"env.base_url", "env.tenant", "env.token"}},
		"request variable": {"{{vars.", []string{"vars.id", "vars.page"}},
		"vars prefix":      {"{{vars.p", []string{"vars.page"}},
		"secrets":          {"{{secret.", []string{"secret.password"}},
		"spaces tolerated": {"{{  env.ba", []string{"env.base_url"}},
	}
	for name, tc := range tests {
		got := texts(Suggest(tc.text, len(tc.text), suggestSource(), Unbounded()))
		if name == "just braces" {
			slices.Sort(got)
			slices.Sort(tc.want)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
}

func TestSuggest_Given_a_name_in_the_request_and_the_environment_Then_the_bare_name_is_offered_once(t *testing.T) {
	src := SuggestSource{Env: []string{"page"}, Vars: []string{"page"}}

	got := Suggest("{{pa", len("{{pa"), src, Unbounded())

	if len(got.Items) != 1 || got.Items[0].Detail != "request variable" {
		t.Fatalf("got %+v", got.Items)
	}
}

func TestSuggest_should_stop_at_the_limit(t *testing.T) {
	got := texts(Suggest("{{", 2, suggestSource(), WithLimit(2)))

	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestSuggest_should_say_nothing_outside_an_open_template(t *testing.T) {
	for name, text := range map[string]string{"plain": "http://x/a", "closed": "{{env.base_url}}/a", "single brace": "{env"} {
		if got := Suggest(text, len(text), suggestSource(), WithLimit(3)); len(got.Items) != 0 {
			t.Errorf("%s: got %v", name, texts(got))
		}
	}
}

func TestSuggest_should_use_the_text_before_the_caret_only(t *testing.T) {
	text := "{{$uu}} and {{env.t}}"

	got := Suggest(text, len("{{$uu"), suggestSource(), WithLimit(3))

	if !slices.Equal(texts(got), []string{"$uuid-v4"}) {
		t.Fatalf("got %v", texts(got))
	}
}

func TestSuggest_should_offer_the_collections_variables_in_their_own_namespace(t *testing.T) {
	src := suggestSource()
	src.Collection = []string{"region", "api_base"}

	got := texts(Suggest("{{collection_var.", len("{{collection_var."), src, WithLimit(10)))

	if !slices.Equal(got, []string{"collection_var.api_base", "collection_var.region"}) {
		t.Fatalf("got %v", got)
	}
}

// Before: picking $int wrote "$int" and the person had to know it takes a minimum and a maximum.
func TestSuggest_Given_a_function_with_arguments_When_listed_Then_it_applies_with_them_and_the_others_apply_as_they_are(t *testing.T) {
	// Arrange
	src := suggestSource()
	src.Generators[3].Args = "(min, max)"

	// Act
	c := Suggest("{{$", 3, src, WithLimit(10))

	// Assert
	applied := map[string]string{}
	for _, it := range c.Items {
		applied[it.Insert] = it.Apply
	}
	if applied["$int"] != "$int(min, max)" || applied["$email"] != "" {
		t.Fatalf("apply = %v", applied)
	}
}

// Before: only the names inside a namespace were offered, so typing "vars" found nothing in a request without
// variables and "with" found nothing at all.
func TestSuggest_Given_a_namespace_is_typed_Then_the_namespace_is_offered_and_its_names_follow_once_it_is_complete(t *testing.T) {
	src := SuggestSource{Vars: []string{"page"}}

	tests := map[string]struct {
		text string
		want []string
	}{
		"vars":        {"{{var", []string{"vars.", "vars.page"}},
		"with":        {"{{wi", []string{"with."}},
		"with names":  {"{{with.", []string{"with.page"}},
		"saved":       {"{{sa", []string{"saved."}},
		"not twice":   {"{{vars.", []string{"vars.page"}},
		"no variable": {"{{vars", []string{"vars.", "vars.page"}},
	}
	for name, tc := range tests {
		got := texts(Suggest(tc.text, len(tc.text), src, Unbounded()))
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
}
