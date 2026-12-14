// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

func obj(props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props}
}

func typed(t string) map[string]any { return map[string]any{"type": t} }

// Before: the page took the analysis of the schemas and the words for each part from one function; the analysis now
// leaves the part as a kind and a status, and the page words it.
func TestPageSchemasOf_Given_an_inventory_When_mapped_Then_parts_are_worded_and_the_counts_carry_over(t *testing.T) {
	// Arrange
	user := obj(map[string]any{"id": typed("string"), "name": typed("string"), "email": typed("string")})
	c := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: []model.Request{{Meta: model.Meta{ID: "r1"}, Path: "users/get"}, {Meta: model.Meta{ID: "r2"}, Path: "users/list"}, {Meta: model.Meta{ID: "r3"}, Path: "health"}}}
	in := []analysis.StoredSchema{
		{Request: "users/get", Node: "r:C1:r1", Kind: "response", Status: 200, Source: "inferred", Schema: user},
		{Request: "users/get", Node: "r:C1:r1", Kind: "request", Source: "user", Schema: user},
		{Request: "users/list", Node: "r:C1:r2", Kind: "message", Source: "openapi", Schema: obj(map[string]any{"items": map[string]any{"type": "array", "items": user}})},
	}

	// Act
	got := pageSchemasOf(analysis.InventoryOfSchemas(c, in))

	// Assert
	if got.Total != 3 || got.Inferred != 1 || got.Document != 1 || got.Edited != 1 {
		t.Fatalf("counts = %+v", got)
	}
	if len(got.Without) != 1 || got.Without[0] != (PageRef{Name: "health", Node: "r:C1:r3"}) {
		t.Fatalf("without = %+v", got.Without)
	}
	labels := []string{}
	for _, p := range got.Requests[0].Parts {
		labels = append(labels, p.Label)
	}
	if len(got.Requests) != 2 || len(labels) != 2 || labels[0] != "response 200" || labels[1] != "request body" || got.Requests[1].Parts[0].Label != "received messages" {
		t.Fatalf("requests = %+v", got.Requests)
	}
	if len(got.Shapes) != 1 || got.Shapes[0].Where[0].Part == "" {
		t.Fatalf("shapes = %+v", got.Shapes)
	}
	if got.Conflicts == nil || got.Links.Inputs != nil {
		t.Errorf("conflicts = %#v, links = %#v", got.Conflicts, got.Links)
	}
}
