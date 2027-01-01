// SPDX-License-Identifier: Apache-2.0

package specdiff

import (
	"errors"
	"strings"
	"testing"
)

func TestParse_Given_a_swagger_2_document_Then_it_is_not_openapi_3(t *testing.T) {
	_, err := Parse([]byte("swagger: '2.0'\ninfo: {title: t, version: '1'}\npaths: {}\n"))

	if !errors.Is(err, ErrNotOpenAPI) {
		t.Errorf("err = %v, want ErrNotOpenAPI", err)
	}
}

func TestParse_Given_refs_and_allOf_Then_the_fields_are_those_of_the_merged_schema(t *testing.T) {
	s, err := Parse([]byte(`openapi: 3.0.3
info: {title: t, version: '1'}
paths:
  /pets:
    get:
      responses:
        '200':
          $ref: '#/components/responses/Pets'
components:
  responses:
    Pets:
      description: ok
      content:
        application/json:
          schema:
            type: array
            items: {$ref: '#/components/schemas/Dog'}
  schemas:
    Base:
      type: object
      required: [id]
      properties: {id: {type: string}}
    Dog:
      allOf:
        - $ref: '#/components/schemas/Base'
        - type: object
          required: [bark]
          properties: {bark: {type: boolean}}
`))
	if err != nil {
		t.Fatal(err)
	}

	fields := s.Operations["GET /pets"].Responses["200"].Fields

	for path, want := range map[string]Field{
		"[]":      {Type: "object", Required: true},
		"[].id":   {Type: "string", Required: true},
		"[].bark": {Type: "boolean", Required: true},
	} {
		if got := fields[path]; got.Type != want.Type || got.Required != want.Required {
			t.Errorf("%q = %+v, want %+v (all: %v)", path, got, want, fields)
		}
	}
}

func TestParse_Given_a_recursive_schema_Then_it_ends(t *testing.T) {
	s, err := Parse([]byte(`openapi: 3.0.3
info: {title: t, version: '1'}
paths:
  /tree:
    get:
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Node'}
components:
  schemas:
    Node:
      type: object
      properties:
        value: {type: string}
        child: {$ref: '#/components/schemas/Node'}
`))
	if err != nil {
		t.Fatal(err)
	}

	fields := s.Operations["GET /tree"].Responses["200"].Fields

	if _, hasValue := fields["value"]; !hasValue || fields["child"].Type != "object" || len(fields) != 2 {
		t.Errorf("want value and child (the node inside itself, not followed), got %v", fields)
	}
}

func TestParse_Given_openapi_3_1_nullable_type_Then_it_is_the_type_and_nullable(t *testing.T) {
	s, err := Parse([]byte(`openapi: 3.1.0
info: {title: t, version: '1'}
paths:
  /n:
    get:
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema:
                type: object
                properties:
                  note: {type: [string, 'null']}
`))
	if err != nil {
		t.Fatal(err)
	}

	f := s.Operations["GET /n"].Responses["200"].Fields["note"]

	if f.Type != "string" || !f.Nullable {
		t.Errorf("note = %+v, want a nullable string", f)
	}
}

func TestParse_Given_a_path_level_parameter_Then_an_operation_has_it_unless_it_overrides_it(t *testing.T) {
	s, err := Parse([]byte(`openapi: 3.0.3
info: {title: t, version: '1'}
paths:
  /a/{id}:
    parameters:
      - {name: id, in: path, required: true, schema: {type: string}}
      - {name: v, in: query, schema: {type: string}}
    get:
      parameters:
        - {name: v, in: query, required: true, schema: {type: integer}}
      responses: {'200': {description: ok}}
`))
	if err != nil {
		t.Fatal(err)
	}

	op := s.Operations["GET /a/{id}"]

	if !op.Params["path:id"].Required || op.Params["query:v"].Type != "integer" || !op.Params["query:v"].Required {
		t.Errorf("params = %+v", op.Params)
	}
}

func TestDiff_Given_an_operation_moved_with_its_operationId_Then_it_is_one_move_not_a_removal_and_an_addition(t *testing.T) {
	old, _ := Parse([]byte(doc(noop)))
	moved, _ := Parse([]byte(strings.Replace(doc(noop), "/things:", "/stuff:", 1)))

	got := Diff(old, moved)

	if len(got) != 1 || got[0].Kind != OperationMoved || got[0].From != "POST /things" || got[0].To != "POST /stuff" {
		t.Errorf("changes = %v", texts(got))
	}
}

func TestDiff_Given_a_field_removed_from_a_schema_that_contains_itself_Then_it_is_one_change(t *testing.T) {
	// Before: the schema was followed seven levels deep, so one removed field was reported eight times.
	spec := func(props string) string {
		return `openapi: 3.0.3
info: {title: t, version: '1'}
paths:
  /pets/{id}:
    get:
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
components:
  schemas:
    Pet:
      type: object
      properties:
        parent: {$ref: '#/components/schemas/Pet'}
` + props
	}
	old, _ := Parse([]byte(spec("        name: {type: string}\n        age: {type: integer}\n")))
	removed, _ := Parse([]byte(spec("        age: {type: integer}\n")))

	got := Diff(old, removed)

	if len(got) != 1 || got[0].Kind != ResponseFieldRemoved || got[0].Field != "name" {
		t.Errorf("changes = %v, want one removal of name", texts(got))
	}
}

func TestVersion_Given_descriptions_Then_it_is_info_version_as_written_or_empty_when_there_is_none(t *testing.T) {
	// Before: nothing read the version a description gives itself, so a review could not say "1.0 → 1.1".
	for name, tc := range map[string]struct{ doc, want string }{
		"openapi 3, quoted":      {"openapi: 3.0.3\ninfo: {title: t, version: '1.0'}\n", "1.0"},
		"swagger 2":              {"swagger: '2.0'\ninfo: {title: t, version: 2.1.0}\n", "2.1.0"},
		"a number without quote": {"openapi: 3.0.3\ninfo:\n  title: t\n  version: 1.0\n", "1.0"},
		"an integer":             {"openapi: 3.0.3\ninfo:\n  title: t\n  version: 2\n", "2"},
		"json":                   {`{"openapi":"3.1.0","info":{"title":"t","version":"2024-05-01"}}`, "2024-05-01"},
		"no version":             {"openapi: 3.0.3\ninfo: {title: t}\n", ""},
		"no info":                {"openapi: 3.0.3\npaths: {}\n", ""},
		"a list":                 {"openapi: 3.0.3\ninfo: {title: t, version: [1]}\n", ""},
		"not a document":         {"{: [", ""},
	} {
		if got := Version([]byte(tc.doc)); got != tc.want {
			t.Errorf("%s: Version = %q, want %q", name, got, tc.want)
		}
	}
}
