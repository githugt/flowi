// SPDX-License-Identifier: Apache-2.0

package replay_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/schemainfer"
)

// schema writes <request>.schemas/<name> for the request at path.
func (f *fixture) schema(path, name, text string) {
	f.t.Helper()
	f.write(filepath.Join(f.dir, "coll", "requests", filepath.FromSlash(path)+".schemas", name), text)
}

const petSchema = `{
  "type": "object",
  "required": ["id", "name", "status"],
  "properties": {
    "id": {"type": "integer", "minimum": 10, "maximum": 20},
    "name": {"type": "string", "minLength": 3, "maxLength": 5},
    "status": {"type": "string", "enum": ["available", "sold"]},
    "email": {"type": "string", "format": "email"},
    "born": {"type": "string", "format": "date-time"},
    "owner": {"type": "string", "format": "uuid"},
    "score": {"type": "number", "minimum": 0.5, "maximum": 1.5},
    "tags": {"type": "array", "minItems": 2, "maxItems": 3, "items": {"type": "string", "maxLength": 4}},
    "vaccinated": {"type": "boolean"},
    "nick": {"type": ["string", "null"]}
  }
}`

func synthService() spec {
	return spec{path: "pets/one", versions: get("{{env.base_url}}/pets/{{petId}}")}
}

func TestHandler_Given_no_example_When_the_operation_has_a_response_schema_Then_a_body_is_synthesized(t *testing.T) {
	// Before: an operation with a response schema and no example or saved response answered 404 "no response".
	f := newFixture(t, synthService()).materialise()
	f.schema("pets/one", "1-200.json", petSchema)
	f.schema("pets/one", "1-404.json", `{"type": "object", "required": ["error"], "properties": {"error": {"type": "string"}}}`)
	f.start()

	got := f.do("GET", "/pets/7")

	if got.status != 200 || got.header.Get("X-Flowi-Source") != "synthesized" {
		t.Fatalf("%d %s source %q", got.status, got.body, got.header.Get("X-Flowi-Source"))
	}
	var schema map[string]any
	_ = json.Unmarshal([]byte(petSchema), &schema)
	var body any
	if err := json.Unmarshal([]byte(got.body), &body); err != nil {
		t.Fatal(err)
	}
	if violations, err := schemainfer.Validate(schema, body); err != nil || len(violations) > 0 {
		t.Fatalf("the body does not fit its schema: %v %v\n%s", violations, err, got.body)
	}
	notFound := f.do("GET", "/pets/7", "X-Flowi-Status", "404")
	if notFound.status != 404 || notFound.json(t)["error"] == nil {
		t.Errorf("the 404 schema: %d %s", notFound.status, notFound.body)
	}
}

func TestHandler_Given_a_synthesized_body_When_the_same_request_repeats_Then_it_is_identical(t *testing.T) {
	f := newFixture(t, synthService()).materialise()
	f.schema("pets/one", "1-200.json", petSchema)
	f.start()

	a, b := f.do("GET", "/pets/7?x=1"), f.do("GET", "/pets/7?x=1")
	other := f.do("GET", "/pets/8?x=1")

	if a.body != b.body {
		t.Errorf("same request, different bodies:\n%s\n%s", a.body, b.body)
	}
	if a.body == other.body {
		t.Errorf("different requests got the same body: %s", a.body)
	}
}

func TestHandler_Given_an_example_and_a_schema_When_called_Then_the_example_answers(t *testing.T) {
	s := synthService()
	s.examples = map[string]string{"pet": ex(200, `{"id": 1}`)}
	f := newFixture(t, s).materialise()
	f.schema("pets/one", "1-200.json", petSchema)
	f.schema("pets/one", "1-404.json", `{"type": "object", "properties": {"error": {"type": "string"}}}`)
	f.start()

	ok := f.do("GET", "/pets/7")
	missing := f.do("GET", "/pets/7", "X-Flowi-Status", "404")

	if ok.header.Get("X-Flowi-Source") != "example" || ok.body != `{"id":1}` {
		t.Errorf("the example must stay the answer: %s from %s", ok.body, ok.header.Get("X-Flowi-Source"))
	}
	if missing.status != 404 || missing.header.Get("X-Flowi-Source") != "synthesized" {
		t.Errorf("a status with no example is synthesized: %d %s", missing.status, missing.header.Get("X-Flowi-Source"))
	}
}

func TestHandler_Given_schema_keywords_When_synthesizing_Then_bounds_enums_and_formats_hold(t *testing.T) {
	f := newFixture(t, synthService()).materialise()
	f.schema("pets/one", "1-200.json", petSchema)
	f.start()
	seen := map[string]bool{}

	for i := range 40 {
		m := f.do("GET", "/pets/"+itoa(i)).json(t)
		id := m["id"].(float64)
		name := m["name"].(string)
		tags := m["tags"].([]any)
		if id < 10 || id > 20 || len(name) < 3 || len(name) > 5 || len(tags) < 2 || len(tags) > 3 {
			t.Fatalf("out of bounds: %v", m)
		}
		seen[m["status"].(string)] = true
	}
	if len(seen) != 2 {
		t.Errorf("an enum should vary across requests: %v", seen)
	}
}
