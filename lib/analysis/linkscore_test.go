// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestScoreLink_Given_only_a_common_name_matching_When_scored_Then_it_is_weak(t *testing.T) {
	// Arrange
	target := model.Request{Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/pets/{{id}}"}}}
	source := model.Request{Path: "b", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/owners"}}}

	// Act
	score, reasons := ScoreLink("id", target, SourceField{Name: "id"}, source, false)

	// Assert
	if BandOf(score) != "weak" || len(reasons) != 1 {
		t.Fatalf("score %d, reasons %v", score, reasons)
	}
}

func TestScoreLink_Given_the_response_nests_the_id_in_an_object_named_for_the_input_When_scored_Then_it_is_likely(t *testing.T) {
	target := model.Request{Path: "pay", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/payments"}}}
	source := model.Request{Path: "order", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/orders"}}}

	score, reasons := ScoreLink("customerId", target, SourceField{Field: "$.customer.id", Name: "id"}, source, false)

	if BandOf(score) != "likely" || len(reasons) != 1 || reasons[0] != "it is the id of the customer object in the response" {
		t.Fatalf("score %d, reasons %v", score, reasons)
	}
}

func TestScoreLink_Given_an_array_of_objects_When_scored_Then_the_object_is_named_in_the_singular(t *testing.T) {
	target := model.Request{Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/x"}}}
	source := model.Request{Path: "b", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/y"}}}

	score, _ := ScoreLink("orderId", target, SourceField{Field: "$.orders[0].id", Name: "id"}, source, false)

	if score != 3 {
		t.Fatalf("score %d, want 3", score)
	}
}

func TestScoreLink_Given_an_input_that_a_longer_field_name_ends_with_When_scored_Then_it_fits(t *testing.T) {
	target := model.Request{Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/me"}}}
	source := model.Request{Path: "b", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/auth/token"}}}

	score, reasons := ScoreLink("token", target, SourceField{Field: "$.access_token", Name: "access_token"}, source, false)

	if score != 2 || len(reasons) != 1 {
		t.Fatalf("score %d, reasons %v", score, reasons)
	}
	if other, _ := ScoreLink("name", target, SourceField{Field: "$.username", Name: "username"}, source, false); other != 0 {
		t.Fatalf("a common name must not match by its ending: %d", other)
	}
}

func TestScoreLink_Given_a_parent_that_does_not_name_the_input_When_scored_Then_nothing_is_suggested(t *testing.T) {
	target := model.Request{Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/x"}}}
	source := model.Request{Path: "b", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/y"}}}

	if score, _ := ScoreLink("productId", target, SourceField{Field: "$.customer.id", Name: "id"}, source, false); score != 0 {
		t.Fatalf("score %d, want 0", score)
	}
}
