// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: an API key's "in" showed as an empty box named "in", and nothing said it is where the key is sent.
func TestAuthFieldHelpOf_Given_the_api_key_in_parameter_When_asked_Then_it_offers_the_engines_places_and_default(t *testing.T) {
	h := vm.AuthFieldHelpOf(model.AuthAPIKey, "in")

	if !slices.Equal(h.Options, model.APIKeyLocations()) || h.Default != model.APIKeyDefaultLocation {
		t.Errorf("options %v default %q", h.Options, h.Default)
	}
	if !strings.Contains(h.Label, "where the key is sent") || !strings.Contains(h.EmptyNote, "header") || h.Help == "" {
		t.Errorf("help %+v", h)
	}
}

func TestAuthFieldHelpOf_Given_a_parameter_without_help_When_asked_Then_it_is_empty(t *testing.T) {
	// Before: n/a (new): only the API key's parameters are explained so far.
	if h := vm.AuthFieldHelpOf(model.AuthBasic, "password"); h.Help != "" || h.Options != nil {
		t.Errorf("basic: %+v", h)
	}
	if h := vm.AuthFieldHelpOf(model.AuthAPIKey, "value"); h.Help != "" || h.Options != nil {
		t.Errorf("value: %+v", h)
	}
}

// Before: the API key's own "name" box was labelled "name", which read as the name of the saved authentication.
func TestAuthFieldHelpOf_Given_the_api_key_name_parameter_When_asked_Then_it_says_it_is_the_key_not_the_authentication(t *testing.T) {
	h := vm.AuthFieldHelpOf(model.AuthAPIKey, "name")

	if !strings.Contains(h.Label, "header, query parameter or cookie") || !strings.Contains(h.Help, "not the name of this authentication") || h.Options != nil {
		t.Errorf("name: %+v", h)
	}
}
