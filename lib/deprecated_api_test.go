// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
)

const leavingSpec = `openapi: 3.0.3
info: {title: Pets, version: "1", description: pets}
paths:
  /pets:
    get:
      summary: List pets
      operationId: listPets
      security: []
      responses: {"200": {description: ok}}
  /pets/{id}:
    get:
      summary: One pet
      operationId: getPet
      deprecated: true
      security: []
      parameters: [{name: id, in: path, required: true, schema: {type: string}}]
      responses: {"200": {description: ok}}
`

func deprecatedProblems(l diag.List) []diag.Diagnostic {
	return slices.DeleteFunc(slices.Clone(l), func(d diag.Diagnostic) bool { return d.Code != diag.CodeRequestDeprecated })
}

func TestValidate_Given_a_request_of_a_deprecated_operation_Then_it_warns_on_that_request_only(t *testing.T) {
	// Before: an operation the description marks deprecated looked like any other.
	w, c := petsCollection(t)
	plan, err := w.previewImport(ImportOpenAPI, []byte(leavingSpec), c)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Imports().Apply(plan, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}

	got := deprecatedProblems(w.Maintenance().Validate())

	if len(got) != 1 || got[0].Severity != diag.SeverityWarning || got[0].Pos.Line == 0 {
		t.Fatalf("problems %v, want one warning with a line", got)
	}
	if text := fmt.Sprint(got[0]); !strings.Contains(text, "GET /pets/{id}") || !strings.Contains(text, "descriptions/imported.openapi.yaml") {
		t.Fatalf("message %q", text)
	}
}

func TestValidate_Given_an_overlay_that_lifts_the_deprecation_Then_there_is_no_warning(t *testing.T) {
	w, c := petsCollection(t)
	plan, err := w.previewImport(ImportOpenAPI, []byte(leavingSpec), c)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Imports().Apply(plan, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	root := collectionRoot(t, w, c)
	if len(deprecatedProblems(w.Maintenance().Validate())) != 1 {
		t.Fatal("want the warning before the overlay")
	}
	writeKept(t, root, "imported.edits.overlay.yaml", "overlay: 1.0.0\ninfo: {title: edits, version: 1.0.0}\nactions:\n  - target: $.paths['/pets/{id}'].get\n    update: {deprecated: false}\n")

	if got := deprecatedProblems(w.Maintenance().Validate()); len(got) != 0 {
		t.Fatalf("problems %v, want none", got)
	}
}
