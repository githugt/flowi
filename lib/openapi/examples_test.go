// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func exampleSpec(t *testing.T, examples bool) Result {
	t.Helper()
	spec := `
openapi: 3.0.3
info: {title: Shop, version: "1"}
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                type: array
                items: {$ref: "#/components/schemas/Pet"}
        "404": {description: none}
        "2XX": {description: a range is not a status}
    post:
      operationId: addPet
      responses:
        "201":
          description: made
          content:
            application/json:
              example: {id: 99, name: from-the-spec}
              schema: {$ref: "#/components/schemas/Pet"}
  /pets/{id}:
    delete:
      operationId: removePet
      parameters: [{name: id, in: path, required: true, schema: {type: string}}]
      responses:
        "204": {description: gone}
components:
  schemas:
    Pet:
      type: object
      required: [id, name]
      properties:
        id: {type: integer, minimum: 5}
        name: {type: string, minLength: 8}
        born: {type: string, format: date-time}
        mail: {type: string, format: email}
        kind: {type: string, enum: [cat, dog]}
        weight: {type: number}
        alive: {type: boolean}
        tags: {type: array, items: {type: string}}
        secret: {type: string, writeOnly: true}
        parent: {$ref: "#/components/schemas/Pet"}
`
	r, diags := Import([]byte(spec), Options{NewID: func() model.ID { return "" }, Examples: examples})
	if diags.HasErrors() {
		t.Fatal(diags.Err())
	}
	return r
}

func TestImport_Given_examples_are_not_asked_for_Then_there_are_none(t *testing.T) {
	// Before: n/a. The importer wrote requests and contracts only, and still does unless asked.
	r := exampleSpec(t, false)

	if len(r.Examples) != 0 {
		t.Fatalf("examples %+v", r.Examples)
	}
}

func TestImport_Given_examples_Then_each_exact_status_has_one_and_ranges_do_not(t *testing.T) {
	r := exampleSpec(t, true)

	got := map[string]int{}
	for _, e := range r.Examples {
		got[e.RequestPath+" "+e.Name] = e.Status
	}
	if len(got) != 4 {
		t.Fatalf("examples %v: GET 200, GET 404, POST 201 and DELETE 204, and not the 2XX range", got)
	}
	for _, e := range r.Examples {
		if e.Name == "2XX" || e.Status == 0 {
			t.Errorf("example %+v", e)
		}
	}
}

func find(t *testing.T, r Result, status int) (body any, headers int) {
	t.Helper()
	for _, e := range r.Examples {
		if e.Status == status {
			return e.Body, len(e.Headers)
		}
	}
	t.Fatalf("no example with status %d in %+v", status, r.Examples)
	return nil, 0
}

func TestImport_Given_a_media_example_Then_it_is_used_as_it_is(t *testing.T) {
	body, _ := find(t, exampleSpec(t, true), 201)

	m, _ := body.(map[string]any)
	if m["name"] != "from-the-spec" || fmt.Sprint(m["id"]) != "99" {
		t.Fatalf("body %v", body)
	}
}

func TestImport_Given_a_schema_Then_the_example_fits_it_and_is_the_same_every_time(t *testing.T) {
	first, _ := find(t, exampleSpec(t, true), 200)
	second, _ := find(t, exampleSpec(t, true), 200)

	list, ok := first.([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("a list of one pet: %v", first)
	}
	pet, _ := list[0].(map[string]any)
	want := map[string]any{
		"id": int64(5), "name": "stringxx", "born": "2024-01-01T00:00:00Z", "mail": "user@example.com", "kind": "cat",
		"weight": 1.5, "alive": true, "tags": []any{"string"},
	}
	for k, v := range want {
		if !reflect.DeepEqual(pet[k], v) {
			t.Errorf("%s: %#v, want %#v", k, pet[k], v)
		}
	}
	if _, has := pet["secret"]; has {
		t.Error("a write-only field is in a response")
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("two imports gave different examples")
	}
}

func TestImport_Given_a_schema_that_contains_itself_Then_the_example_ends(t *testing.T) {
	// Before: n/a. A schema whose property is itself, as Pet.parent is a Pet, would never end.
	deep := map[string]any{"type": "object", "properties": map[string]any{}}
	deep["properties"].(map[string]any)["child"] = deep // a cycle in memory

	out, err := json.Marshal(exampleOf(deep, 0))

	if err != nil || len(out) > 4096 {
		t.Fatalf("err %v len %d", err, len(out))
	}
}

func TestImport_Given_a_response_with_no_content_Then_the_example_has_a_status_and_no_body(t *testing.T) {
	body, headers := find(t, exampleSpec(t, true), 204)

	if body != nil || headers != 0 {
		t.Fatalf("body %v headers %d", body, headers)
	}
}

func TestImport_Given_two_versions_of_a_request_Then_their_examples_do_not_share_a_name(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: T, version: "1"}
paths:
  /v1/things:
    get:
      operationId: listThings1
      responses: {"200": {description: ok, content: {application/json: {schema: {type: object, properties: {a: {type: string}}}}}}}
  /v2/things:
    get:
      operationId: listThings2
      responses: {"200": {description: ok, content: {application/json: {schema: {type: object, properties: {b: {type: string}}}}}}}
`
	r, diags := Import([]byte(spec), Options{NewID: func() model.ID { return "" }, Examples: true})
	if diags.HasErrors() {
		t.Fatal(diags.Err())
	}

	names := map[string]bool{}
	for _, e := range r.Examples {
		if names[e.RequestPath+"/"+e.Name] {
			t.Errorf("two examples are called %s of %s", e.Name, e.RequestPath)
		}
		names[e.RequestPath+"/"+e.Name] = true
	}
	if len(r.Examples) != 2 {
		t.Fatalf("examples %+v", r.Examples)
	}
}
