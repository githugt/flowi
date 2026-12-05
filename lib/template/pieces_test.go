// SPDX-License-Identifier: Apache-2.0

package template

import (
	"reflect"
	"strings"
	"testing"
)

type lockedSecrets struct{}

func (lockedSecrets) Lookup(string) (any, bool) { return nil, false }

func TestPieces_Given_a_url_with_values_When_rendered_Then_each_piece_says_what_it_gave(t *testing.T) {
	tpl := mustParse(t, "{{env.base_url}}/customers/{{customer_id}}/orders")
	s := scope(map[string]any{"env": map[string]any{"base_url": "https://staging.shop.test", "customer_id": "cus_1042"}})

	got := tpl.Pieces(s)

	want := []Piece{
		{Text: "https://staging.shop.test", Expr: "env.base_url"},
		{Text: "/customers/"},
		{Text: "cus_1042", Expr: "customer_id"},
		{Text: "/orders"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Pieces = %+v, want %+v", got, want)
	}
}

func TestPieces_Given_one_undefined_name_When_rendered_Then_the_others_are_still_worked_out(t *testing.T) {
	// Before: Render failed the whole text for one missing name, so a preview could only show the template as written.
	tpl := mustParse(t, "{{env.base_url}}/items/{{sku}}")
	s := scope(map[string]any{"env": map[string]any{"base_url": "https://x.test"}})

	got := tpl.Pieces(s)

	if got[0].Text != "https://x.test" {
		t.Fatalf("the defined piece = %+v", got[0])
	}
	last := got[len(got)-1]
	if last.Text != "" || last.Expr != "sku" || !reflect.DeepEqual(last.Undefined, []string{"sku"}) {
		t.Fatalf("the undefined piece = %+v", last)
	}
}

func TestPieces_Given_a_secret_that_cannot_be_read_When_rendered_Then_the_piece_is_marked_secret(t *testing.T) {
	tpl := mustParse(t, "Bearer {{secret.token}}")
	s := scope(map[string]any{"secret": lockedSecrets{}})

	got := tpl.Pieces(s)

	if !got[1].Secret || got[1].Text != "" {
		t.Fatalf("the secret piece = %+v", got[1])
	}
}

func TestPieces_Given_a_generator_When_rendered_Then_the_piece_is_marked_generator(t *testing.T) {
	tpl := mustParse(t, "id-{{$uuid-v4}}")
	s := scope(nil)
	s.Gen = func(name string, _ []any) (any, error) { return "sample-" + name, nil }

	got := tpl.Pieces(s)

	if !got[1].Generator || got[1].Text != "sample-uuid-v4" {
		t.Fatalf("the generator piece = %+v", got[1])
	}
}

func TestPieces_Given_a_text_without_placeholders_When_rendered_Then_it_is_one_piece_equal_to_Render(t *testing.T) {
	tpl := mustParse(t, "https://a.test/x")

	pieces := tpl.Pieces(scope(nil))
	rendered, err := tpl.Render(scope(nil))

	if err != nil || len(pieces) != 1 || pieces[0].Text != rendered.Value.(string) {
		t.Fatalf("pieces = %+v, render = %v, %v", pieces, rendered.Value, err)
	}
	if strings.Contains(pieces[0].Expr, "{") {
		t.Fatalf("literal text has no expression: %+v", pieces[0])
	}
}
