// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
	"github.com/githugt/flowi/lib/vault"

	"github.com/githugt/flowi/app/internal/vm"
)

func cardEnvs() []model.Environment {
	return []model.Environment{
		envOf("local", "", model.EnvVar{Name: "base_url", Value: "http://localhost:8080"}, model.EnvVar{Name: "token", Secret: true}),
		envOf("staging", "", model.EnvVar{Name: "base_url", Value: "https://staging.shop.test"}, model.EnvVar{Name: "token", Secret: true}),
		envOf("production", "staging", model.EnvVar{Name: "base_url", Value: "https://api.shop.com"}),
	}
}

// Before: a variable's value in another environment meant opening that environment and finding the row.
func TestCardOf_Given_a_variable_in_three_environments_When_staging_is_selected_Then_every_value_is_listed(t *testing.T) {
	m := vm.CompareEnvironments(cardEnvs(), nil)

	card := vm.CardOf("env.base_url", "staging", vm.VariableHint{Text: "base_url → https://staging.shop.test", Known: true}, m)

	if card.Kind != vm.CardEnv || card.Name != "base_url" || !card.Set || card.Value != "https://staging.shop.test" || !card.CanSet || card.Secret {
		t.Fatalf("card %+v", card)
	}
	if card.Text != "From the staging environment." {
		t.Fatalf("sentence %q", card.Text)
	}
	if len(card.Rows) != 3 || card.Rows[2].Environment != "production" || card.Rows[2].Value != "https://api.shop.com" || card.Rows[0].Current || !card.Rows[1].Current {
		t.Fatalf("rows %+v", card.Rows)
	}
}

func TestCardOf_Given_a_name_no_environment_has_Then_each_row_is_missing_and_it_can_be_set(t *testing.T) {
	m := vm.CompareEnvironments(cardEnvs(), nil)

	card := vm.CardOf("sku", "staging", vm.VariableHint{}, m)

	if card.Set || card.Value != "" || !card.CanSet || card.Name != "sku" || card.Text != "sku has no value in staging." {
		t.Fatalf("card %+v", card)
	}
	for _, r := range card.Rows {
		if r.State != vm.CellMissing {
			t.Fatalf("row %+v", r)
		}
	}
}

func TestCardOf_Given_a_secret_with_a_value_Then_the_card_holds_the_mask_and_never_a_value(t *testing.T) {
	infos := []flowi.SecretInfo{{Environment: "staging", Name: "token", Set: true}}
	m := vm.CompareEnvironments(cardEnvs(), infos)

	card := vm.CardOf("secret.token", "staging", vm.VariableHint{Text: "token → •••• (secret of staging)", Known: true}, m)

	if card.Kind != vm.CardSecret || !card.Set || !card.Secret || card.Value != vault.Mask {
		t.Fatalf("card %+v", card)
	}
	if card.Rows[0].State != vm.CellSecretUnset || card.Rows[0].Value != "" || card.Rows[1].Value != vault.Mask {
		t.Fatalf("rows %+v", card.Rows)
	}
}

func TestCardOf_Given_a_secret_read_as_env_Then_it_is_hidden_and_says_how_to_read_it(t *testing.T) {
	// Before: {{env.token}} for a secret showed as a plain variable with a Copy button, though its value is hidden.
	infos := []flowi.SecretInfo{{Environment: "staging", Name: "token", Set: true}}
	m := vm.CompareEnvironments(cardEnvs(), infos)

	card := vm.CardOf("env.token", "staging", vm.VariableHint{}, m)

	if !card.Secret || card.Value != vault.Mask || !strings.Contains(card.Text, "{{secret.token}}") {
		t.Fatalf("card %+v", card)
	}
}

func TestCardOf_Given_a_value_inherited_from_a_base_Then_the_sentence_names_it(t *testing.T) {
	envs := cardEnvs()
	envs[2].Vars = nil // production keeps nothing of its own
	m := vm.CompareEnvironments(envs, nil)

	card := vm.CardOf("base_url", "production", vm.VariableHint{}, m)

	if card.Text != "From staging, which production builds on." || card.Value != "https://staging.shop.test" {
		t.Fatalf("card %+v", card)
	}
}

func TestCardOf_Given_a_generator_or_a_run_value_Then_there_are_no_rows_and_nothing_to_set(t *testing.T) {
	m := vm.CompareEnvironments(cardEnvs(), nil)

	gen := vm.CardOf("$uuid-v4", "staging", vm.VariableHint{Text: "a new one every send"}, m)
	run := vm.CardOf("nodes.login.token", "staging", vm.VariableHint{}, m)
	call := vm.CardOf("len(env.x)", "staging", vm.VariableHint{}, m)

	if gen.Kind != vm.CardGenerator || run.Kind != vm.CardRuntime || call.Kind != vm.CardExpression {
		t.Fatalf("kinds %q %q %q", gen.Kind, run.Kind, call.Kind)
	}
	if len(gen.Rows)+len(run.Rows)+len(call.Rows) != 0 || gen.CanSet || run.CanSet || call.CanSet {
		t.Fatalf("cards %+v %+v %+v", gen, run, call)
	}
}

func TestCardOf_Given_no_environment_selected_Then_it_cannot_be_set(t *testing.T) {
	m := vm.CompareEnvironments(cardEnvs(), nil)

	card := vm.CardOf("base_url", "", vm.VariableHint{}, m)

	if card.CanSet || card.Set {
		t.Fatalf("card %+v", card)
	}
}

func TestWithVariable_should_add_or_change_a_plain_variable_and_refuse_secrets_and_bad_names(t *testing.T) {
	env := envOf("staging", "", model.EnvVar{Name: "retries", Value: "3", Kind: model.VarNumber}, model.EnvVar{Name: "token", Secret: true})

	added, p1 := vm.WithVariable(env, "sku", "A-1")
	changed, p2 := vm.WithVariable(env, "retries", "five")
	_, p3 := vm.WithVariable(env, "token", "x")
	_, p4 := vm.WithVariable(env, "bad name", "x")

	if p1 != "" || len(added.Vars) != 3 || added.Vars[2].Name != "sku" || len(env.Vars) != 2 {
		t.Fatalf("added %+v, problem %q, original %+v", added.Vars, p1, env.Vars)
	}
	if p2 != "" || changed.Vars[0].Value != "five" || changed.Vars[0].Kind != model.VarString {
		t.Fatalf("a value that does not fit its number type is read as text: %+v %q", changed.Vars[0], p2)
	}
	if !strings.Contains(p3, "vault") || p4 == "" {
		t.Fatalf("problems %q %q", p3, p4)
	}
}

// Before: nothing showed what a request would send; the engine kept the whole URL as written for one unknown name.
func TestSendPieces_Given_pieces_from_the_engine_Then_each_part_has_its_source_and_a_secret_is_the_mask(t *testing.T) {
	pieces := []template.Piece{
		{Text: "https://staging.shop.test", Expr: "env.base_url"},
		{Text: "/customers/"},
		{Text: "cus_1042", Expr: "customer_id"},
		{Expr: "sku", Undefined: []string{"sku"}},
		{Text: "never-shown", Expr: "secret.token", Secret: true},
		{Text: "f3b8", Expr: "$uuid-v4", Generator: true},
		{Text: "7", Expr: "var.id"},
	}
	isEnv := func(n string) bool { return n == "customer_id" }

	got := vm.SendPieces(pieces, isEnv, func(e string) bool { return e == "sku" })

	want := []string{vm.SourceEnv, vm.SourceText, vm.SourceEnv, vm.SourceMissing, vm.SourceSecret, vm.SourceGenerator, vm.SourceValue}
	for i, p := range got {
		if p.Source != want[i] {
			t.Errorf("piece %d (%+v) source %q, want %q", i, p, p.Source, want[i])
		}
	}
	if got[4].Text != vault.Mask || strings.Contains(vm.SendsToText(got), "never-shown") {
		t.Fatalf("the secret leaked: %+v", got[4])
	}
	if vm.SendsToText(got) != "https://staging.shop.test/customers/cus_1042⟨sku⟩"+vault.Mask+"f3b87" {
		t.Fatalf("text %q", vm.SendsToText(got))
	}
}

func TestSendPieces_Given_a_secret_with_no_value_Then_it_is_missing_and_still_never_shows_text(t *testing.T) {
	pieces := []template.Piece{{Text: "x", Expr: "secret.token", Secret: true}}

	got := vm.SendPieces(pieces, nil, func(e string) bool { return e == "secret.token" })

	if got[0].Source != vm.SourceMissing || got[0].Text != vault.Mask {
		t.Fatalf("piece %+v", got[0])
	}
}

func TestSourceOfExpr_should_say_where_a_placeholders_value_comes_from(t *testing.T) {
	// Before: every {{template}} in an editor was tinted alike, whether a secret, a generator or an environment value.
	tests := []struct {
		expr string
		own  bool
		want string
	}{
		{"env.base_url", false, vm.SourceEnv},
		{" customer_id ", false, vm.SourceEnv},
		{"customer_id", true, vm.SourceValue},
		{"secret.token", false, vm.SourceSecret},
		{"$uuid-v4", false, vm.SourceGenerator},
		{"nodes.login.token", false, vm.SourceValue},
		{"len(env.x)", false, vm.SourceValue},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			if got := vm.SourceOfExpr(tt.expr, tt.own); got != tt.want {
				t.Fatalf("SourceOfExpr(%q, %v) = %q, want %q", tt.expr, tt.own, got, tt.want)
			}
		})
	}
}
