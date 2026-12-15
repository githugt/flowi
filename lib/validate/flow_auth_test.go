// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// Before: n/a. A flow authentication that names a flow the collection lacks is found by validation, not at the first send.
func TestCheckAuth_Given_a_flow_authentication_names_a_missing_flow_Then_it_is_an_invalid_authentication(t *testing.T) {
	f := newFixture(t)
	c := f.collection("a")
	f.request(&c, "r", "1")
	f.namedAuth(&c, "login", model.Auth{Type: model.AuthFlow, Params: []model.KeyValue{{Key: "flow", Value: "auth/gone"}, {Key: "value", Value: "Bearer {{outputs.token}}"}}})

	diags := Validate(Target{Collections: []model.Collection{c}})

	if len(diags) != 1 || diags[0].Code != diag.CodeAuthInvalid {
		t.Fatalf("diags %v", diags)
	}
}

func TestCheckAuth_Given_a_flow_authentication_with_its_flow_Then_it_is_fine_and_without_a_flow_name_it_is_not(t *testing.T) {
	f := newFixture(t)
	c := f.collection("a")
	f.request(&c, "r", "1")
	c.Flows = append(c.Flows, model.Flow{Meta: model.Meta{ID: f.ids.New(), Name: "sign in"}, Path: "auth/sign-in"})
	f.namedAuth(&c, "ok", model.Auth{Type: model.AuthFlow, Params: []model.KeyValue{{Key: "flow", Value: "auth/sign-in"}, {Key: "value", Value: "Bearer {{outputs.token}}"}}})
	f.namedAuth(&c, "nameless", model.Auth{Type: model.AuthFlow, Params: []model.KeyValue{{Key: "value", Value: "x"}}})

	diags := Validate(Target{Collections: []model.Collection{c}})

	if len(diags) != 1 || diags[0].Code != diag.CodeAuthInvalid {
		t.Fatalf("diags %v", diags)
	}
}
