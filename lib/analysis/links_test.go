// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func linkRequest(id, path, method, url string) model.Request {
	return model.Request{Meta: model.Meta{ID: model.ID(id)}, Path: path, File: path + ".req.yaml", Versions: []model.RequestVersion{{Label: "1", Method: method, URL: url}}}
}

func created(request string, fields map[string]any) StoredSchema {
	return StoredSchema{Request: request, Node: "n:" + request, Kind: "response", Status: 201, Schema: obj(fields)}
}

func linksFixture() LinksInput {
	c := model.Collection{
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}},
		Requests: []model.Request{
			linkRequest("r1", "orders/create", "POST", "{{env.base}}/orders"),
			linkRequest("r2", "orders/get", "GET", "{{env.base}}/orders/{{orderId}}"),
			linkRequest("r3", "orders/pay", "POST", "{{env.base}}/orders/{{orderId}}/pay"),
			linkRequest("r4", "users/create", "POST", "{{env.base}}/users"),
			linkRequest("r5", "users/get", "GET", "{{env.base}}/users/{{userId}}"),
			linkRequest("r6", "search", "GET", "{{env.base}}/search?q={{term}}"),
		},
		Flows: []model.Flow{{Meta: model.Meta{ID: "f1", Name: "checkout"}, Nodes: []model.Node{
			{ID: "create", Request: &model.RequestCall{Request: model.Ref{ID: "r1"}}},
			{ID: "get", Request: &model.RequestCall{Request: model.Ref{ID: "r2"}, With: []model.KeyValue{{Key: "orderId", Value: "{{nodes.create.body.id}}"}}}},
		}}},
	}
	return LinksInput{
		Collection: c,
		Schemas: []StoredSchema{
			created("orders/create", map[string]any{"id": typed("string"), "total": typed("number")}),
			created("users/create", map[string]any{"id": typed("string"), "email": typed("string")}),
		},
		Configured: map[string]bool{"base": true},
	}
}

func inputOf(t *testing.T, l Links, request, name string) LinkInput {
	t.Helper()
	for _, i := range l.Inputs {
		if i.Request == request && i.Name == name {
			return i
		}
	}
	t.Fatalf("no input %s %s in %+v", request, name, l.Inputs)
	return LinkInput{}
}

// Before: nothing said where the value of {{orderId}} came from, and a collection with no flows had no answer at all.
func TestComputeLinks_Given_a_flow_that_feeds_an_input_When_built_Then_it_is_wired_with_the_flows_that_say_so(t *testing.T) {
	// Arrange
	in := linksFixture()

	// Act
	got := inputOf(t, ComputeLinks(in), "orders/get", "orderId")

	// Assert
	if got.State != InputWired || len(got.Candidates) != 1 {
		t.Fatalf("input = %+v", got)
	}
	if c := got.Candidates[0]; c.Status != LinkWired || c.From != "orders/create" || c.Field != "$.id" || !slices.Equal(c.Flows, []string{"checkout"}) {
		t.Fatalf("candidate = %+v", c)
	}
	if !slices.Equal(got.Where, []string{"url"}) {
		t.Fatalf("where = %v", got.Where)
	}
}

func TestComputeLinks_Given_no_flow_When_built_Then_the_resource_and_the_verb_make_a_strong_suggestion_and_it_says_why(t *testing.T) {
	// Arrange
	in := linksFixture()

	// Act
	l := ComputeLinks(in)

	// Assert
	pay := inputOf(t, l, "orders/pay", "orderId")
	if pay.State != InputSuggested || len(pay.Candidates) != 1 {
		t.Fatalf("pay = %+v", pay)
	}
	if c := pay.Candidates[0]; c.Status != LinkSuggested || c.Band != "strong" || c.From != "orders/create" || len(c.Reasons) != 3 {
		t.Fatalf("candidate = %+v", c)
	}
	user := inputOf(t, l, "users/get", "userId")
	if len(user.Candidates) != 1 || user.Candidates[0].From != "users/create" {
		t.Fatalf("user = %+v", user)
	}
}

func TestComputeLinks_Given_nothing_that_fits_When_built_Then_the_input_says_nothing_produces_it(t *testing.T) {
	// Arrange
	in := linksFixture()

	// Act
	got := inputOf(t, ComputeLinks(in), "search", "term")

	// Assert
	if got.State != InputNothing || len(got.Candidates) != 0 {
		t.Fatalf("term = %+v", got)
	}
}

func TestComputeLinks_Given_a_name_an_environment_gives_a_value_When_built_Then_it_is_not_an_input(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Configured["term"] = true

	// Act
	l := ComputeLinks(in)

	// Assert
	for _, i := range l.Inputs {
		if i.Name == "term" || i.Name == "base" {
			t.Fatalf("%+v should not be an input", i)
		}
	}
}

func TestComputeLinks_Given_two_equally_good_sources_When_built_Then_the_input_is_ambiguous_and_none_is_picked(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Schemas = []StoredSchema{
		created("search", map[string]any{"orderId": typed("string")}),
		created("users/create", map[string]any{"orderId": typed("string")}),
	}
	in.Collection.Flows = nil

	// Act
	got := inputOf(t, ComputeLinks(in), "orders/get", "orderId")

	// Assert
	if got.State != InputAmbiguous {
		t.Fatalf("state = %s, candidates %+v", got.State, got.Candidates)
	}
	for _, c := range got.Candidates {
		if c.Status != LinkSuggested {
			t.Fatalf("a suggestion was taken for the person: %+v", c)
		}
	}
}

func TestComputeLinks_Given_flows_that_feed_one_input_from_different_places_When_built_Then_it_is_a_disagreement(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Collection.Flows = append(in.Collection.Flows, model.Flow{Meta: model.Meta{ID: "f2", Name: "nightly"}, Nodes: []model.Node{
		{ID: "make", Request: &model.RequestCall{Request: model.Ref{ID: "r4"}}},
		{ID: "get", Request: &model.RequestCall{Request: model.Ref{ID: "r2"}, With: []model.KeyValue{{Key: "orderId", Value: "{{nodes.make.body.id}}"}}}},
	}})

	// Act
	got := inputOf(t, ComputeLinks(in), "orders/get", "orderId")

	// Assert
	if got.State != InputDisagree || len(got.Candidates) != 2 {
		t.Fatalf("input = %+v", got)
	}
}

func TestComputeLinks_Given_decisions_When_built_Then_a_rejection_hides_the_suggestion_and_a_confirmation_is_a_fact_not_a_flow(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Decisions = []LinkDecision{
		{Request: "orders/pay", Input: "orderId", From: "orders/create", Field: "$.id", Rejected: true},
		{Request: "users/get", Input: "userId", From: "users/create", Field: "$.id"},
	}

	// Act
	l := ComputeLinks(in)

	// Assert
	pay := inputOf(t, l, "orders/pay", "orderId")
	if pay.State != InputNothing || len(pay.Rejected) != 1 || len(pay.Candidates) != 0 {
		t.Fatalf("pay = %+v", pay)
	}
	user := inputOf(t, l, "users/get", "userId")
	if user.State != InputConfirmed || user.Candidates[0].Status != LinkConfirmed || len(user.Candidates[0].Flows) != 0 {
		t.Fatalf("user = %+v", user)
	}
}

func TestComputeLinks_Given_a_decision_whose_field_is_gone_When_built_Then_it_is_kept_as_stale_with_the_reason(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Decisions = []LinkDecision{
		{Request: "users/get", Input: "userId", From: "users/create", Field: "$.uid"},
		{Request: "gone/get", Input: "x", From: "users/create", Field: "$.id", Rejected: true},
	}

	// Act
	l := ComputeLinks(in)

	// Assert
	if len(l.Stale) != 2 {
		t.Fatalf("stale = %+v", l.Stale)
	}
	if l.Stale[0].Why != "that response field is no longer in the stored schemas" || l.Stale[1].Why != "the request no longer reads this input" {
		t.Fatalf("stale = %+v", l.Stale)
	}
}

// Before: a request that takes a value under the very name another one reads was not linked to it without a schema.
func TestComputeLinks_Given_a_request_that_extracts_the_name_Then_it_is_the_strong_source(t *testing.T) {
	list := linkRequest("r1", "invoices/list", "GET", "{{env.base}}/invoices")
	list.Versions[0].Extract = []model.Extraction{{Name: "invoiceId", From: "body", Path: "$[0].id", Keep: model.KeepCollection}}
	pay := linkRequest("r2", "invoices/pay", "POST", "{{env.base}}/invoices/{{invoiceId}}/pay")
	c := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: []model.Request{list, pay}}

	links := ComputeLinks(LinksInput{Collection: c, Configured: map[string]bool{"base": true}})

	if len(links.Inputs) != 1 || len(links.Inputs[0].Candidates) != 1 {
		t.Fatalf("inputs %+v", links.Inputs)
	}
	got := links.Inputs[0].Candidates[0]
	if got.From != "invoices/list" || got.Field != "$[0].id" || got.Band != "strong" || links.Inputs[0].State != InputSuggested {
		t.Fatalf("source %+v state %s", got, links.Inputs[0].State)
	}
}
