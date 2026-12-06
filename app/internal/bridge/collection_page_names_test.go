// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// Before: the page listed "descriptions/Kafka.asyncapi.yaml", and every export said "as it stands, with its overlays
// applied" after its name.
func TestDescribeFile_should_name_a_description_by_what_it_is_called_and_say_its_kind(t *testing.T) {
	tests := []struct{ file, name, kind string }{
		{"descriptions/pets.openapi.yaml", "pets", "OpenAPI"},
		{"descriptions/Flowi-manual-test-Kafka.asyncapi.yaml", "Flowi-manual-test-Kafka", "AsyncAPI"},
		{"descriptions/calc.openrpc.json", "calc", "OpenRPC"},
		{"protos/shop/orders.proto", "shop/orders.proto", "Protobuf"},
	}
	for _, tt := range tests {
		if got := describeFile(tt.file); got.Name != tt.name || got.Kind != tt.kind || got.File != tt.file {
			t.Errorf("%s: %+v", tt.file, got)
		}
	}
}

func TestExportOf_should_list_only_what_Flowi_writes_from_the_requests(t *testing.T) {
	gen, ok1 := exportOf(flowi.ExportItem{ID: flowi.ExportGenerated, Label: "x", File: "requests.openapi.yaml"})
	async, ok2 := exportOf(flowi.ExportItem{ID: flowi.ExportGeneratedAsync, File: "requests.asyncapi.yaml"})
	gql, ok3 := exportOf(flowi.ExportItem{ID: flowi.ExportGraphQL, File: "operations.graphql"})
	_, kept := exportOf(flowi.ExportItem{ID: "kept:Kafka.asyncapi.yaml", Label: "Kafka as it stands", File: "Kafka.asyncapi.yaml"})
	_, proto := exportOf(flowi.ExportItem{ID: "proto:shop.proto", File: "shop.proto"})

	if !ok1 || gen.Kind != "OpenAPI" || gen.Name != "HTTP requests" || gen.Origin != OriginGenerated || gen.Export != flowi.ExportGenerated {
		t.Errorf("generated %+v", gen)
	}
	if !ok2 || async.Kind != "AsyncAPI" || async.Name != "Message requests" {
		t.Errorf("async %+v", async)
	}
	if !ok3 || gql.Kind != "GraphQL" || gql.File != "operations.graphql" {
		t.Errorf("graphql %+v", gql)
	}
	if kept || proto {
		t.Error("a kept document and a .proto file are listed from their own files, not as generated")
	}
}

// Before: a kept description said nothing of the requests it made, and was saved from a second list of the same names.
func TestDocumentsOf_should_list_imported_then_protobuf_then_generated_each_with_what_saves_it(t *testing.T) {
	in := pageInput{
		Specs:   []string{"descriptions/pets.openapi.yaml", "descriptions/Kafka.asyncapi.yaml", "descriptions/calc.openrpc.json", "protos/shop.proto"},
		Counts:  map[string]int{"descriptions/pets.openapi.yaml": 4, "descriptions/Kafka.asyncapi.yaml": 0},
		Exports: []flowi.ExportItem{{ID: "generated", File: "requests.openapi.yaml"}, {ID: "graphql-operations", File: "operations.graphql"}, {ID: "kept:pets.openapi.yaml"}, {ID: "kept:Kafka.asyncapi.yaml"}, {ID: "proto:shop.proto"}},
		Collection: model.Collection{Requests: []model.Request{
			{Meta: model.Meta{ID: "a"}, Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "http://x"}}},
			{Meta: model.Meta{ID: "g"}, Path: "g", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "http://x", Body: model.Body{GraphQL: &model.GraphQL{Query: "{ me { id } }"}}}}},
		}},
	}

	got := documentsOf(in)

	origins := []string{}
	for _, d := range got {
		origins = append(origins, d.Origin)
	}
	if want := []string{"imported", "imported", "imported", "protobuf", "generated", "generated"}; !slices.Equal(origins, want) {
		t.Fatalf("origins %v, want %v", origins, want)
	}
	if d := got[0]; d.Requests != 4 || d.Export != "kept:pets.openapi.yaml" || d.Orphan || !d.Removable {
		t.Errorf("pets %+v", d)
	}
	if d := got[1]; d.Requests != 0 || !d.Orphan || d.Export != "kept:Kafka.asyncapi.yaml" {
		t.Errorf("a description whose requests are gone is an orphan with 0, not unknown: %+v", d)
	}
	if d := got[2]; d.Requests != -1 || d.Orphan || d.Export != "" {
		t.Errorf("a document whose requests are not worked out is not an orphan: %+v", d)
	}
	if d := got[3]; d.Requests != -1 || d.Export != "proto:shop.proto" || d.Removable || d.Orphan {
		t.Errorf("a proto saves as it is and is not removed from here: %+v", d)
	}
	if d := got[5]; d.Kind != "GraphQL" || d.Covers != "1 GraphQL request, the document of each, as written" {
		t.Errorf("graphql %+v", d)
	}
}

// Before: Export listed two documents and said nothing of what they held or left out, so a gRPC or database request
// looked as if it had been exported too.
func TestExportCovers_and_NotIncluded_should_say_what_each_generated_description_holds_and_what_no_one_does(t *testing.T) {
	n := map[model.Family]int{model.FamilyHTTP: 2, model.FamilyGraphQL: 1, model.FamilyMessaging: 1, model.FamilyRPC: 3, model.FamilyDataset: 1}

	http := exportCovers(flowi.ExportGenerated, n)
	async := exportCovers(flowi.ExportGeneratedAsync, n)
	left := notIncluded(n)

	if !strings.HasPrefix(http, "3 requests") || !strings.Contains(http, "1 of them GraphQL") || !strings.Contains(http, "schema is not included") {
		t.Errorf("http %q", http)
	}
	if async != "1 request" {
		t.Errorf("async %q", async)
	}
	if len(left) != 2 || left[0].What != "3 gRPC calls" || left[0].Count != 3 || left[1].What != "1 database query" || left[1].Count != 1 {
		t.Errorf("left out %+v", left)
	}
	if got := notIncluded(map[model.Family]int{model.FamilyHTTP: 4}); got == nil || len(got) != 0 {
		t.Errorf("nothing left out should be an empty list for the page, got %#v", got)
	}
}
