// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: a field gave no sign which environments held the secret it names.
func TestSecretPlaces_Given_environments_Then_each_says_how_it_stands(t *testing.T) {
	envs := []model.Environment{
		{Name: "local", Vars: []model.EnvVar{{Name: "token", Secret: true}}},
		{Name: "staging", Vars: []model.EnvVar{{Name: "token", Secret: true}}},
		{Name: "prod"},
		{Name: "qa", Vars: []model.EnvVar{{Name: "token", Value: "x"}}},
		{Name: "ci", Vars: []model.EnvVar{{Name: "token", Secret: true, Provider: "op"}}},
	}

	got := vm.SecretPlaces("token", envs, []flowi.SecretInfo{{Environment: "local", Name: "token", Set: true}}, nil)

	var states []string
	for _, p := range got {
		states = append(states, p.State)
	}
	want := []string{vm.PlaceStored, vm.PlaceEmpty, vm.PlaceAbsent, vm.PlacePlain, vm.PlaceProvider}
	if !slices.Equal(states, want) {
		t.Errorf("states %v, want %v", states, want)
	}
}

func TestReadSecretField_Given_a_value_Then_plain_secret_or_neither(t *testing.T) {
	tests := map[string]vm.SecretField{
		"":                          {},
		"Bearer":                    {},
		"{{env.token}}":             {},
		"fake-value":                {Kind: vm.FieldPlain, Literal: "fake-value"},
		"Bearer fake-value":         {Kind: vm.FieldPlain, Prefix: "Bearer ", Literal: "fake-value"},
		"GenieKey {{secret.genie}}": {Kind: vm.FieldSecret, Prefix: "GenieKey ", Name: "genie"},
	}

	for value, want := range tests {
		if got := vm.ReadSecretField(value); got != want {
			t.Errorf("%q: got %+v, want %+v", value, got, want)
		}
	}
}

// Before: Save wrote a token typed into a header or an auth block into the request's file, and asked nothing.
func TestPlainSecrets_Given_typed_credentials_Then_the_new_ones_are_listed_and_can_be_replaced(t *testing.T) {
	saved := model.RequestVersion{Headers: []model.KeyValue{{Key: "X-Api-Key", Value: "fake-old"}}}
	draft := model.RequestVersion{
		URL:     "https://user:fake-pass@api.example/x",
		Headers: []model.KeyValue{{Key: "X-Api-Key", Value: "fake-old"}, {Key: "Authorization", Value: "Bearer fake-token"}, {Key: "Accept", Value: "text/plain"}},
		Auth:    &model.Auth{Type: model.AuthBasic, Params: []model.KeyValue{{Key: "username", Value: "ada"}, {Key: "password", Value: "fake-pw"}}},
	}
	shared := draft

	got := vm.PlainSecrets(draft, saved)

	var ids []string
	for _, p := range got {
		ids = append(ids, p.ID)
	}
	if want := []string{"url", "header:Authorization", "auth:password"}; !slices.Equal(ids, want) {
		t.Fatalf("ids %v, want %v", ids, want)
	}
	for _, id := range ids {
		if !vm.WithSecretRef(&draft, id, "{{secret.k}}") {
			t.Errorf("%s was not replaced", id)
		}
	}
	if draft.URL != "https://user:{{secret.k}}@api.example/x" || draft.Headers[1].Value != "Bearer {{secret.k}}" || draft.Auth.Params[1].Value != "{{secret.k}}" {
		t.Errorf("draft %q %+v %+v", draft.URL, draft.Headers, draft.Auth.Params)
	}
	if shared.Headers[1].Value != "Bearer fake-token" || shared.Auth.Params[1].Value != "fake-pw" {
		t.Error("the rows the draft shared were changed in place")
	}
}
