// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestImport_should_keep_each_documented_response_with_its_media_types(t *testing.T) {
	spec := `openapi: 3.0.3
info: {title: t, version: "1"}
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
          content:
            application/json; charset=utf-8: {schema: {type: array}}
            text/csv: {}
        "204": {description: nothing}
        2XX: {description: other success}
        "999": {description: not a status}
        default: {description: error, content: {application/problem+json: {}}}
`
	n := 0
	got, diags := Import([]byte(spec), Options{NewID: func() model.ID { n++; return model.ID("01JA00000000000000000000" + string(rune('0'+n))) }})

	if diags.HasErrors() {
		t.Fatal(diags)
	}
	docs := got.Responses[got.Requests[0].Path]["1"]
	if !slices.Equal(docs["200"], []string{"application/json", "text/csv"}) {
		t.Errorf("200: %v", docs["200"])
	}
	if v, ok := docs["204"]; !ok || len(v) != 0 {
		t.Errorf("a response with no content is documented, with no media type: %v", docs)
	}
	if _, bad := docs["999"]; bad || docs["default"][0] != "application/problem+json" || docs["2XX"] == nil {
		t.Errorf("docs %v", docs)
	}
}
