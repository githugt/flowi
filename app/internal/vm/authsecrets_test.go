// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"reflect"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: a key typed into the API key's value was written into the file as it was, and nothing asked.
func TestAuthLiterals_Given_a_key_typed_in_as_text_When_listed_Then_it_is_offered_a_secret_name(t *testing.T) {
	values := map[string]string{"name": "X-Api-Key", "value": "abc123", "in": "header"}

	got := vm.AuthLiterals("partner key", model.AuthAPIKey, values)

	want := []vm.AuthLiteral{{Field: "value", Suggested: "partner_key_value"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Before: n/a (new): a template already reads the vault, and an empty value holds nothing to protect.
func TestAuthLiterals_Given_templates_and_empty_values_When_listed_Then_none_is_a_literal(t *testing.T) {
	cases := map[string]map[string]string{
		"a secret":                   {"value": "{{secret.partner}}"},
		"a variable":                 {"value": "{{env.key}}"},
		"empty":                      {"value": ""},
		"blanks":                     {"value": "   "},
		"not a credential parameter": {"name": "X-Api-Key"},
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			got := vm.AuthLiterals("k", model.AuthAPIKey, values)

			if len(got) != 0 {
				t.Errorf("got %+v", got)
			}
		})
	}
}

// Before: n/a (new): the credential parameters come from the scheme, so basic's password and OAuth's secrets count too.
func TestAuthLiterals_Given_several_schemes_When_listed_Then_each_schemes_credential_parameters_are_found_in_form_order(t *testing.T) {
	oauth := map[string]string{"client_id": "app", "client_secret": "s3", "password": "pw", "scope": "read"}

	got := vm.AuthLiterals("sso", model.AuthOAuth2, oauth)
	basic := vm.AuthLiterals("ops", model.AuthBasic, map[string]string{"username": "ada", "password": "pw"})

	if len(got) != 2 || got[0].Field != "client_secret" || got[1].Field != "password" {
		t.Errorf("oauth2: %+v", got)
	}
	if len(basic) != 1 || basic[0].Field != "password" || basic[0].Suggested != "ops_password" {
		t.Errorf("basic: %+v", basic)
	}
}

func TestSuggestSecretName_Given_awkward_names_When_suggested_Then_the_name_is_a_valid_secret_name(t *testing.T) {
	// Before: n/a (new).
	cases := map[[2]string]string{
		{"test api key authentication", "value"}: "test_api_key_authentication_value",
		{"Partner-API!", "client_secret"}:        "partner_api_client_secret",
		{"2fa", "value"}:                         "secret_value",
		{"", "value"}:                            "value",
	}
	for in, want := range cases {
		got := vm.SuggestSecretName(in[0], in[1])

		if got != want || !vm.ValidSecretName(got) {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// Before: the form suggested {{secret.value}} and nothing said no such secret existed, so the send failed later.
func TestMissingAuthSecrets_Given_references_When_checked_Then_those_without_a_stored_value_are_listed_once(t *testing.T) {
	infos := []flowi.SecretInfo{
		{Environment: "dev", Name: "stored", Set: true},
		{Environment: "dev", Name: "empty"},
		{Environment: "dev", Name: "from_env_var", Override: true},
		{Environment: "prod", Name: "elsewhere", Set: true},
	}
	values := map[string]string{
		"name":  "X-Key",
		"value": "{{secret.stored}}{{secret.empty}}{{secret.elsewhere}}{{secret.empty}}{{secret.from_env_var}}",
		"in":    "{{secret.test-api-key-09}}",
	}

	got := vm.MissingAuthSecrets(model.AuthAPIKey, values, "dev", infos)

	want := []vm.AuthMissing{
		{Field: "value", Secret: "empty", Declared: true},
		{Field: "value", Secret: "elsewhere"},
		{Field: "in", Secret: "test-api-key-09"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMissingAuthSecrets_Given_no_environment_or_no_references_When_checked_Then_nothing_is_missing(t *testing.T) {
	// Before: n/a (new): with no environment there is nowhere a secret could be missing from.
	values := map[string]string{"value": "{{secret.k}}", "name": "{{env.header}} and text about secret.k"}

	none := vm.MissingAuthSecrets(model.AuthAPIKey, values, "", nil)
	plain := vm.MissingAuthSecrets(model.AuthAPIKey, map[string]string{"name": "{{env.header}}", "value": "literal"}, "dev", nil)

	if len(none) != 0 || len(plain) != 0 {
		t.Errorf("none %+v plain %+v", none, plain)
	}
}

func TestValidSecretName_Given_names_When_checked_Then_template_safe_names_pass(t *testing.T) {
	// Before: n/a (new): a hyphen is allowed because {{secret.test-api-key-09}} reads as one name.
	for _, ok := range []string{"key", "_k", "test-api-key-09", "A1_b"} {
		if !vm.ValidSecretName(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "1key", "a b", "a.b", "a}}"} {
		if vm.ValidSecretName(bad) {
			t.Errorf("%q should be refused", bad)
		}
	}
}
