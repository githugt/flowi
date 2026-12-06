// SPDX-License-Identifier: Apache-2.0

package template

import (
	"slices"
	"strings"
	"testing"
)

func interpolationScope() Scope {
	return Scope{
		Values: map[string]any{
			"body": map[string]any{"name": "flowi-663", "id": 55, "tag": nil},
			"vars": map[string]any{"example_name": "flowi-663", "n": 55, "prefix": "flowi"},
		},
		Bare: []string{"vars"},
	}
}

// Before: the braces of a check were part of its text, so body.name == "{{example_name}}" compared with the
// characters {{example_name}} and could never pass, and "{{example-id}}" != empty always passed.
func TestCheck_Given_a_placeholder_in_a_string_Then_it_is_replaced_by_its_value(t *testing.T) {
	tests := map[string]bool{
		`body.name == "{{example_name}}"`:        true,
		`body.name == '{{ example_name }}'`:      true,
		`body.name == "{{prefix}}-663"`:          true,
		`body.name == "{{prefix}}-{{n}}"`:        false,
		`body.id == 55 and "{{n}}" == "55"`:      true,
		`body.name contains "{{prefix}}"`:        true,
		`"{{body.tag}}" == ""`:                   true,
		`body.name == "{{example_name}}x"`:       false,
		`body.name == "a {{ prefix ?? \"z\" }}"`: false,
		`body.name == "plain"`:                   false,
	}
	for check, want := range tests {
		got, _, err := Check(check, interpolationScope())
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v want %v", check, got, err, want)
		}
	}
}

func TestCheck_Given_a_placeholder_names_nothing_Then_it_is_undefined_by_its_own_name(t *testing.T) {
	_, _, err := Check(`body.name == "{{missing_name}}"`, interpolationScope())

	if got := Undefined(err); !slices.Equal(got, []string{"missing_name"}) {
		t.Fatalf("undefined %v from %v", got, err)
	}
}

func TestCheck_Given_braces_that_never_close_Then_they_stay_text(t *testing.T) {
	got, _, err := Check(`"a{{b" == "a{{b"`, interpolationScope())

	if err != nil || !got {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestReferences_Given_a_placeholder_in_a_check_string_Then_the_name_counts_as_read(t *testing.T) {
	refs, err := References(`body.name == "{{example_name}}"`, true)

	var names []string
	for _, r := range refs {
		names = append(names, r.Path[0])
	}
	if err != nil || !slices.Equal(names, []string{"body", "example_name"}) {
		t.Fatalf("refs %v, %v", names, err)
	}
}

func TestCheckSyntax_Given_a_placeholder_in_a_string_Then_it_still_compiles(t *testing.T) {
	if err := CheckSyntax(`body.name == "{{example_name}}"`); err != nil {
		t.Fatal(err)
	}
}

// Before: {{example_body}} != empty failed with expr's "a map key must be a quoted string".
func TestCheck_Given_braces_around_an_expression_outside_a_string_Then_they_are_dropped(t *testing.T) {
	tests := map[string]bool{
		`{{example_name}} != empty`:             true,
		`{{ body.name }} == "flowi-663"`:        true,
		`{{n}} + 1 == 56`:                       true,
		`{{prefix}} == "flowi" and {{n}} == 55`: true,
		`{{example_name}} == "other"`:           false,
	}
	for check, want := range tests {
		got, _, err := Check(check, interpolationScope())
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v want %v", check, got, err, want)
		}
	}
}

// Before: response.body contains {{example_id}} failed with expr's "interface {} is int, not string (1:15)" and said
// nothing about what to write instead.
func TestCheck_Given_a_text_operator_is_given_a_number_Then_the_error_says_to_quote_it(t *testing.T) {
	scope := Scope{Values: map[string]any{"response": map[string]any{"body": `{"id": 71}`}, "vars": map[string]any{"example_id": 71}}, Bare: []string{"vars"}}
	tests := map[string]string{
		`response.body contains {{example_id}}`:    `Try contains "{{example_id}}": in quotes the value is compared as text`,
		`response.body contains example_id`:        `Try contains "{{example_id}}": in quotes the value is compared as text`,
		`response.body startsWith vars.example_id`: `Try startsWith "{{vars.example_id}}": in quotes the value is compared as text`,
	}
	for check, hint := range tests {
		_, _, err := Check(check, scope)

		if err == nil || !strings.Contains(err.Error(), hint) {
			t.Errorf("%s: got %v, want the hint %q", check, err, hint)
		}
	}
}

func TestCheck_Given_the_value_is_quoted_Then_it_is_compared_as_text(t *testing.T) {
	scope := Scope{Values: map[string]any{"response": map[string]any{"body": `{"id": 71}`}, "vars": map[string]any{"example_id": 71}}, Bare: []string{"vars"}}

	got, _, err := Check(`response.body contains "{{example_id}}"`, scope)

	if err != nil || !got {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestCheck_Given_another_error_Then_no_hint_is_added(t *testing.T) {
	_, _, err := Check(`missing contains "x"`, interpolationScope())

	if err == nil || strings.Contains(err.Error(), "Try ") {
		t.Fatalf("got %v", err)
	}
}
