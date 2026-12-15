// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
)

func typed(t string) map[string]any { return map[string]any{"type": t} }

func user(idType string) map[string]any {
	return obj(map[string]any{"id": typed(idType), "name": typed("string"), "email": typed("string")})
}

func schemasFixture() (model.Collection, []StoredSchema) {
	c := model.Collection{
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}},
		Requests: []model.Request{{Meta: model.Meta{ID: "r1"}, Path: "users/get"}, {Meta: model.Meta{ID: "r2"}, Path: "users/list"}, {Meta: model.Meta{ID: "r3"}, Path: "orders/get"}, {Meta: model.Meta{ID: "r4"}, Path: "health"}},
	}
	in := []StoredSchema{
		{Request: "users/get", Node: "r:C1:r1", Kind: "response", Status: 200, Source: "inferred", Schema: user("string")},
		{Request: "users/list", Node: "r:C1:r2", Kind: "response", Status: 200, Source: SchemaFromOpenAPI,
			Schema: obj(map[string]any{"items": map[string]any{"type": "array", "items": user("integer")}, "total": typed("integer")})},
		{Request: "orders/get", Node: "r:C1:r3", Kind: "response", Status: 200, Source: SchemaFromUser,
			Schema: obj(map[string]any{"id": typed("string"), "buyer": user("string"), "total": typed("number")})},
	}
	return c, in
}

// Before: nothing on the page said what schemas were stored, which requests had none, or where two of them disagreed.
func TestInventoryOfSchemas_Given_stored_schemas_When_built_Then_it_counts_them_by_source_and_lists_requests_without(t *testing.T) {
	// Arrange
	c, in := schemasFixture()

	// Act
	got := InventoryOfSchemas(c, in)

	// Assert
	if got.Total != 3 || got.Inferred != 1 || got.Document != 1 || got.Edited != 1 {
		t.Fatalf("counts = %+v", got)
	}
	if len(got.Without) != 1 || got.Without[0].Name != "health" || got.Without[0].Node != "r:C1:r4" {
		t.Fatalf("without = %+v", got.Without)
	}
	if len(got.Requests) != 3 || got.Requests[0].Request != "orders/get" || got.Requests[0].Parts[0].Fields != 3 {
		t.Fatalf("requests = %+v", got.Requests)
	}
}

func TestInventoryOfSchemas_Given_the_same_fields_in_several_requests_When_built_Then_one_shape_names_where_each_sits(t *testing.T) {
	// Arrange
	c, in := schemasFixture()

	// Act
	got := InventoryOfSchemas(c, in)

	// Assert
	if len(got.Shapes) != 1 {
		t.Fatalf("shapes = %+v", got.Shapes)
	}
	s := got.Shapes[0]
	if s.Requests != 3 || !slices.Equal(s.Fields, []string{"email", "id", "name"}) || len(s.Where) != 3 {
		t.Fatalf("shape = %+v", s)
	}
	wheres := []string{s.Where[0].Where, s.Where[1].Where, s.Where[2].Where}
	if !slices.Equal(wheres, []string{"$.buyer", "$", "$.items[]"}) {
		t.Fatalf("where = %v", wheres)
	}
}

func TestInventoryOfSchemas_Given_a_small_object_in_two_requests_When_built_Then_it_is_not_a_shape(t *testing.T) {
	// Arrange
	c := model.Collection{}
	pair := obj(map[string]any{"id": typed("string"), "name": typed("string")})
	in := []StoredSchema{
		{Request: "a", Kind: "request", Schema: pair},
		{Request: "b", Kind: "request", Schema: pair},
	}

	// Act
	got := InventoryOfSchemas(c, in)

	// Assert
	if len(got.Shapes) != 0 {
		t.Fatalf("shapes = %+v", got.Shapes)
	}
}

func TestInventoryOfSchemas_Given_a_field_of_two_types_When_built_Then_it_is_a_conflict_with_each_type_and_place(t *testing.T) {
	// Arrange
	c, in := schemasFixture()

	// Act
	got := InventoryOfSchemas(c, in)

	// Assert
	var id *SchemaConflict
	for i := range got.Conflicts {
		if got.Conflicts[i].Field == "id" {
			id = &got.Conflicts[i]
		}
		if got.Conflicts[i].Field == "total" {
			t.Fatalf("an integer and a number are one type, got %+v", got.Conflicts[i])
		}
	}
	if id == nil || len(id.Variants) != 2 {
		t.Fatalf("conflicts = %+v", got.Conflicts)
	}
	if id.Variants[0].Type != "string" || len(id.Variants[0].Where) != 3 || id.Variants[1].Type != "number" || id.Variants[1].Where[0].Request != "users/list" {
		t.Fatalf("id = %+v", id)
	}
}

func TestTypeKey_Given_null_and_integer_When_named_Then_null_is_left_out_and_integer_is_a_number(t *testing.T) {
	// Arrange
	s := schemainfer.Schema{"type": []any{"null", "integer", "string"}}

	// Act
	got := typeKey(s)

	// Assert
	if got != "number|string" {
		t.Fatalf("typeKey = %q", got)
	}
}
