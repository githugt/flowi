// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func collectionReading() model.Collection {
	return model.Collection{
		Requests: []model.Request{{
			Path: "orders/list", File: "requests/orders/list.req.yaml",
			Versions: []model.RequestVersion{{
				Label:   "1",
				URL:     "{{env.base_url}}/orders?region={{collection_var.region}}",
				Headers: []model.KeyValue{{Key: "X-Key", Value: "{{secret.api_key}}"}},
				Assert:  []string{"env.expect_status == 200"},
				Auth:    &model.Auth{Type: "bearer", Params: []model.KeyValue{{Key: "token", Value: "{{secret.token}}"}}},
				Docs:    "Call {{env.only_in_docs}} first.",
			}},
		}},
		Flows: []model.Flow{{Path: "nightly", File: "flows/nightly.arazzo.yaml", Outputs: []model.Output{{Name: "n", Value: "{{env.base_url ?? 'x'}}"}}}},
		Auths: []model.NamedAuth{{Meta: model.Meta{Name: "partner"}, Auth: model.Auth{Type: "bearer", Params: []model.KeyValue{{Key: "token", Value: "{{env.partner_token}}"}}}}},
	}
}

// Before: only secrets were found by scanning text, so nothing said which variables a collection reads or whether they
// are defined.
func TestVariableReads_should_find_what_requests_flows_and_auths_read_from_the_environment_the_collection_and_the_secrets(t *testing.T) {
	got := VariableReadsOf(collectionReading())

	type key struct{ ns, name, kind, owner string }
	have := map[key]bool{}
	for _, r := range got {
		have[key{r.Namespace, r.Name, r.Kind, r.Owner}] = true
	}
	for _, want := range []key{
		{"env", "base_url", "request", "orders/list"},
		{"env", "expect_status", "request", "orders/list"}, // an assert is a bare expression
		{"collection_var", "region", "request", "orders/list"},
		{"secret", "api_key", "request", "orders/list"},
		{"secret", "token", "request", "orders/list"}, // the authentication of a request version
		{"env", "base_url", "flow", "nightly"},
		{"env", "partner_token", "auth", "partner"},
	} {
		if !have[want] {
			t.Errorf("missing %+v in %+v", want, got)
		}
	}
	if have[key{"env", "only_in_docs", "request", "orders/list"}] {
		t.Error("the docs text was taken for a read")
	}
}

func TestVariableReads_should_say_a_read_is_guarded_only_when_every_read_of_it_in_the_file_is(t *testing.T) {
	got := VariableReadsOf(collectionReading())

	for _, r := range got {
		switch {
		case r.Kind == "flow" && r.Name == "base_url" && !r.Guarded:
			t.Errorf("the flow reads base_url with ??: %+v", r)
		case r.Kind == "request" && r.Name == "base_url" && r.Guarded:
			t.Errorf("the request reads base_url bare: %+v", r)
		}
	}
}

func TestVariableReads_Given_a_template_that_does_not_parse_Then_it_is_skipped_and_the_rest_still_listed(t *testing.T) {
	// Arrange
	c := model.Collection{Requests: []model.Request{{
		Path: "orders/list", File: "requests/orders/list.req.yaml",
		Versions: []model.RequestVersion{{
			Label:   "1",
			URL:     "{{env.base_url}}/orders",
			Headers: []model.KeyValue{{Key: "X-Broken", Value: "{{env.never_closed"}, {Key: "X-Key", Value: "{{secret.api_key}}"}},
		}},
	}}}

	// Act
	got := VariableReadsOf(c)

	// Assert
	names := map[string]bool{}
	for _, r := range got {
		names[r.Namespace+"."+r.Name] = true
	}
	if !names["env.base_url"] || !names["secret.api_key"] || names["env.never_closed"] {
		t.Fatalf("reads %+v", got)
	}
}

func TestSavedReads_Given_an_unknown_collection_Then_FLW_WS_005(t *testing.T) {
	w := demoWorkspace(t)

	got, err := w.Saved().Reads("01JZ00000000000000000GONE0")

	if codes := codesOfErr(err); len(got) != 0 || len(codes) != 1 || codes[0] != diag.CodeWSUnknownCollection {
		t.Fatalf("reads %v, err %v", got, err)
	}
}

func TestSavedReads_Given_a_collection_Then_the_login_request_reads_its_environment_and_secret(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	got, err := w.Saved().Reads(c.Manifest.ID)

	var base, password bool
	for _, r := range got {
		base = base || (r.Namespace == ReadEnv && r.Name == "base_url" && r.Kind == UseRequest && r.Owner == "auth/login")
		password = password || (r.Namespace == ReadSecret && r.Name == "password" && r.Owner == "auth/login")
	}
	if err != nil || !base || !password {
		t.Fatalf("reads %+v, err %v", got, err)
	}
}
