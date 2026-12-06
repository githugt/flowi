// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/template"
	"github.com/githugt/flowi/lib/vault"
)

// Before: nothing said what a request would really send, only the templates it was written with.
func TestRequestService_SendsTo_Given_resolved_pieces_When_asked_Then_each_part_says_where_it_comes_from(t *testing.T) {
	reqs, v, _, app, b := openLoginWith(t)
	b.SecretList = []flowi.SecretInfo{{Environment: "staging", Name: "password", Set: true}}
	app.Workspace().SelectEnvironment("staging")
	next := v.Current
	next.URL = "{{env.base_url}}/users/{{sku}}?k={{secret.password}}"
	reqs.Edit(v.Node, next)
	b.PreviewResult = engine.Preview{URL: []template.Piece{
		{Text: "https://s", Expr: "env.base_url"},
		{Text: "/users/"},
		{Expr: "sku", Undefined: []string{"sku"}},
		{Text: "?k="},
		{Text: "never-shown", Expr: "secret.password", Secret: true},
	}}

	got := reqs.SendsTo(v.Node)

	if got.Environment != "staging" || got.Error != "" || len(got.Pieces) != 5 {
		t.Fatalf("got %+v", got)
	}
	sources := []string{got.Pieces[0].Source, got.Pieces[1].Source, got.Pieces[2].Source, got.Pieces[4].Source}
	if strings.Join(sources, " ") != "env text missing secret" {
		t.Fatalf("sources %v", sources)
	}
	if strings.Contains(got.Text, "never-shown") || got.Text != "https://s/users/⟨sku⟩?k="+vault.Mask {
		t.Fatalf("text %q", got.Text)
	}
	if len(b.PreviewOpts) == 0 || b.PreviewOpts[len(b.PreviewOpts)-1].Env != "staging" {
		t.Fatalf("the preview was not made for the selected environment: %+v", b.PreviewOpts)
	}
}

func TestRequestService_SendsTo_Given_the_preview_fails_Then_it_says_so_and_has_no_pieces(t *testing.T) {
	reqs, v, _, _, b := openLoginWith(t)
	b.PreviewRequestErr = errors.New("the collection could not be read")

	got := reqs.SendsTo(v.Node)

	if got.Error == "" || len(got.Pieces) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestRequestService_SendsTo_Given_a_request_that_is_not_open_Then_it_is_empty(t *testing.T) {
	reqs, _, _, _, _ := openLoginWith(t)

	got := reqs.SendsTo("r:none:none")

	if len(got.Pieces) != 0 || got.Error != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestRequestService_VariableCard_Given_a_variable_Then_it_lists_every_environment_and_never_a_secrets_value(t *testing.T) {
	reqs, _, _, app, _ := openLoginWith(t)
	app.Workspace().SelectEnvironment("staging")

	plain := reqs.VariableCard("env.base_url")
	secret := reqs.VariableCard("secret.password")

	if plain.Kind != "env" || !plain.Set || plain.Value != "https://s" || len(plain.Rows) < 2 || !plain.CanSet {
		t.Fatalf("plain %+v", plain)
	}
	if secret.Kind != "secret" || strings.Contains(secret.Text, "never") {
		t.Fatalf("secret %+v", secret)
	}
	for _, r := range secret.Rows {
		if r.Value != "" && r.Value != vault.Mask {
			t.Fatalf("a secret row shows %q", r.Value)
		}
	}
}

func TestRequestService_SetVariable_Given_an_environment_When_set_Then_the_file_is_saved_with_the_value(t *testing.T) {
	reqs, _, _, _, b := openLoginWith(t)

	problem := reqs.SetVariable("staging", "sku", "A-1")

	if problem != "" || len(b.SavedEnvs) != 1 {
		t.Fatalf("problem %q, saved %+v", problem, b.SavedEnvs)
	}
	last := b.SavedEnvs[0].Vars[len(b.SavedEnvs[0].Vars)-1]
	if b.SavedEnvs[0].Name != "staging" || last.Name != "sku" || last.Value != "A-1" {
		t.Fatalf("saved %+v", b.SavedEnvs[0])
	}
}

func TestRequestService_SetVariable_Given_a_secret_or_a_bad_name_or_a_missing_environment_Then_nothing_is_saved(t *testing.T) {
	reqs, _, _, _, b := openLoginWith(t)

	secret := reqs.SetVariable("staging", "password", "x")
	bad := reqs.SetVariable("staging", "a b", "x")
	gone := reqs.SetVariable("nowhere", "a", "x")

	if secret == "" || bad == "" || gone == "" || len(b.SavedEnvs) != 0 {
		t.Fatalf("problems %q %q %q, saved %+v", secret, bad, gone, b.SavedEnvs)
	}
}

func TestRequestService_SendsTo_Given_a_secret_that_holds_no_value_Then_the_piece_is_missing_and_still_masked(t *testing.T) {
	reqs, v, _, app, b := openLoginWith(t)
	app.Workspace().SelectEnvironment("staging")
	next := v.Current
	next.URL = "{{env.base_url}}/{{secret.password}}"
	reqs.Edit(v.Node, next)
	b.PreviewResult = engine.Preview{URL: []template.Piece{{Text: "https://s", Expr: "env.base_url"}, {Text: "/"}, {Text: "leak", Expr: "secret.password", Secret: true}}}

	got := reqs.SendsTo(v.Node)

	if got.Pieces[2].Source != "missing" || got.Pieces[2].Text != vault.Mask {
		t.Fatalf("piece %+v", got.Pieces[2])
	}
}

func TestRequestService_TemplateSpans_should_say_where_each_variable_comes_from(t *testing.T) {
	reqs, v, _, app, _ := openLoginWith(t)
	app.Workspace().SelectEnvironment("staging")

	spans := reqs.TemplateSpans(v.Node, "{{env.base_url}} {{secret.password}} {{$uuid-v4}} {{nope}} plain")

	got := map[string]string{}
	for _, s := range spans {
		got[s.Text] = s.Source
	}
	want := []struct{ text, source string }{
		{"{{env.base_url}}", "env"}, {"{{secret.password}}", "secret"}, {"{{$uuid-v4}}", "generator"}, {"{{nope}}", "missing"}, {" plain", ""},
	}
	for _, w := range want {
		if got[w.text] != w.source {
			t.Errorf("source of %q = %q, want %q (all: %v)", w.text, got[w.text], w.source, got)
		}
	}
}
