// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// locationFixture is a collection whose create answers 201 with a Location header and no body at all.
func locationFixture() LinksInput {
	in := linksFixture()
	in.Collection.Flows = nil
	in.Schemas = nil
	in.Records = []engine.Record{{RequestPath: "orders/create", Status: 201, Header: []engine.Header{{Name: "Location", Value: "https://shop.test/orders/o_17"}}}}
	return in
}

// Before: a create that answered 201 with only a Location header had nothing to offer the request that reads the new id.
func TestComputeLinks_Given_a_create_that_answers_with_a_Location_header_When_built_Then_the_header_is_suggested_for_the_id_in_the_path(t *testing.T) {
	// Arrange
	in := locationFixture()

	// Act
	got := inputOf(t, ComputeLinks(in), "orders/get", "orderId")

	// Assert
	if got.State != InputSuggested || len(got.Candidates) != 1 {
		t.Fatalf("input = %+v", got)
	}
	c := got.Candidates[0]
	if c.From != "orders/create" || c.Field != LocationField || c.Band != "likely" || !slices.Contains(c.Reasons, "its Location header points at the new order") {
		t.Fatalf("candidate = %+v", c)
	}
}

func TestComputeLinks_Given_a_Location_header_and_an_id_in_the_body_When_built_Then_the_body_field_comes_first_and_nothing_is_ambiguous(t *testing.T) {
	// Arrange
	in := locationFixture()
	in.Schemas = []StoredSchema{created("orders/create", map[string]any{"id": typed("string")})}

	// Act
	got := inputOf(t, ComputeLinks(in), "orders/get", "orderId")

	// Assert
	if len(got.Candidates) != 2 || got.Candidates[0].Field != "$.id" || got.Candidates[1].Field != LocationField {
		t.Fatalf("candidates = %+v", got.Candidates)
	}
	if got.State != InputSuggested {
		t.Fatalf("state = %s, want suggested: the body's id is clearly the better fit", got.State)
	}
}

func TestComputeLinks_Given_a_Location_header_When_the_input_is_not_an_id_or_the_source_is_not_a_create_Then_it_is_not_offered(t *testing.T) {
	// Arrange
	in := locationFixture()
	in.Collection.Requests = append(in.Collection.Requests, linkRequest("r7", "orders/export", "GET", "{{env.base}}/orders/export"))
	in.Records = append(in.Records, engine.Record{RequestPath: "orders/export", Status: 200, Header: []engine.Header{{Name: "location", Value: "/x"}}})

	// Act
	l := ComputeLinks(in)

	// Assert
	for _, c := range inputOf(t, l, "search", "term").Candidates {
		if c.Field == LocationField {
			t.Fatalf("a search term was offered a Location header: %+v", c)
		}
	}
	for _, c := range inputOf(t, l, "orders/get", "orderId").Candidates {
		if c.From == "orders/export" {
			t.Fatalf("a GET's Location was offered as a new id: %+v", c)
		}
	}
}

// Before: a flow that read the Location header was not seen as a link at all.
func TestWiredLinks_Given_a_step_that_reads_the_Location_header_When_found_Then_it_is_a_wired_header_source(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Schemas = nil
	in.Collection.Flows = []model.Flow{{Meta: model.Meta{ID: "f1", Name: "checkout"}, Nodes: []model.Node{
		{ID: "create", Request: &model.RequestCall{Request: model.Ref{ID: "r1"}}},
		{ID: "get", Request: &model.RequestCall{Request: model.Ref{ID: "r2"}, With: []model.KeyValue{{Key: "orderId", Value: `{{last(split(nodes.create.headers.Location, "/"))}}`}}}},
	}}}

	// Act
	got := inputOf(t, ComputeLinks(in), "orders/get", "orderId")

	// Assert
	if got.State != InputWired || len(got.Candidates) != 1 || got.Candidates[0].Field != LocationField {
		t.Fatalf("input = %+v", got)
	}
}

// Before: a link the API description declared looked like any flow's wire, so nothing told the person the API itself said so.
func TestComputeLinks_Given_flows_the_importer_made_from_declared_links_When_built_Then_the_reason_says_the_description_declares_it(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Collection.Flows[0].Path = DeclaredFlowPrefix + "create-to-get"

	// Act
	got := inputOf(t, ComputeLinks(in), "orders/get", "orderId")

	// Assert
	if c := got.Candidates[0]; c.Status != LinkWired || !slices.Equal(c.Reasons, []string{"the API description declares this link"}) {
		t.Fatalf("candidate = %+v", c)
	}
}
