// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

func response(request string, json any) engine.Record {
	return engine.Record{RequestPath: request, Status: 201, Body: engine.Body{JSON: json}}
}

func sent(request, url string, headers []engine.Header, body any) engine.Record {
	rec := engine.Record{RequestPath: request, Status: 200, Request: engine.SentRequest{Method: "GET", URL: url, Header: headers}}
	if body != nil {
		rec.Request.Body = &engine.Body{JSON: body}
	}
	return rec
}

func evidenceFixture() LinksInput {
	c := model.Collection{
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}},
		Requests: []model.Request{
			linkRequest("r1", "orders/create", "POST", "{{env.base}}/orders"),
			linkRequest("r2", "refunds/get", "GET", "{{env.base}}/refunds/{{ref}}"),
		},
	}
	return LinksInput{Collection: c, Configured: map[string]bool{"base": true}}
}

// Before: with no name that fits there was no suggestion, though a value the request was sent with came back in
// another request's response.
func TestComputeLinks_Given_a_value_sent_that_a_stored_response_returned_When_built_Then_it_is_suggested_without_a_name_fit_and_without_the_value_shown(t *testing.T) {
	// Arrange
	in := evidenceFixture()
	in.Records = []engine.Record{
		response("orders/create", map[string]any{"id": "ord_91f3a7c2"}),
		sent("refunds/get", "https://shop.test/refunds/ord_91f3a7c2", nil, nil),
	}

	// Act
	got := inputOf(t, ComputeLinks(in), "refunds/get", "ref")

	// Assert
	if got.State != InputSuggested || len(got.Candidates) != 1 {
		t.Fatalf("input = %+v", got)
	}
	c := got.Candidates[0]
	if c.From != "orders/create" || c.Field != "$.id" || c.Band != "likely" {
		t.Fatalf("candidate = %+v", c)
	}
	for _, r := range c.Reasons {
		if r == "ord_91f3a7c2" {
			t.Fatalf("the value was shown: %v", c.Reasons)
		}
	}
}

func TestComputeLinks_Given_a_value_that_matches_and_a_name_that_fits_When_built_Then_the_evidence_adds_to_the_name(t *testing.T) {
	// Arrange
	in := evidenceFixture()
	in.Collection.Requests[1] = linkRequest("r2", "refunds/get", "GET", "{{env.base}}/refunds/{{id}}")
	in.Records = []engine.Record{
		response("orders/create", map[string]any{"id": "ord_91f3a7c2"}),
		sent("refunds/get", "https://shop.test/refunds/ord_91f3a7c2", nil, nil),
	}

	// Act
	got := inputOf(t, ComputeLinks(in), "refunds/get", "id")

	// Assert
	if c := got.Candidates[0]; c.Band != "strong" || len(c.Reasons) != 2 {
		t.Fatalf("candidate = %+v", c)
	}
}

func TestComputeLinks_Given_stored_responses_but_no_stored_schema_When_built_Then_their_fields_are_still_sources(t *testing.T) {
	// Arrange
	in := evidenceFixture()
	in.Records = []engine.Record{response("orders/create", map[string]any{"data": map[string]any{"ref": "ord_91f3a7c2"}})}

	// Act
	got := inputOf(t, ComputeLinks(in), "refunds/get", "ref")

	// Assert
	if len(got.Candidates) != 1 || got.Candidates[0].Field != "$.data.ref" {
		t.Fatalf("input = %+v", got)
	}
}

func TestComputeLinks_Given_a_value_that_differs_When_built_Then_there_is_no_evidence(t *testing.T) {
	// Arrange
	in := evidenceFixture()
	in.Records = []engine.Record{
		response("orders/create", map[string]any{"id": "ord_91f3a7c2"}),
		sent("refunds/get", "https://shop.test/refunds/ord_00000000", nil, nil),
	}

	// Act
	got := inputOf(t, ComputeLinks(in), "refunds/get", "ref")

	// Assert
	if got.State != InputNothing {
		t.Fatalf("input = %+v", got)
	}
}
