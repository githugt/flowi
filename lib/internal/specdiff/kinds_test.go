// SPDX-License-Identifier: Apache-2.0

package specdiff

import (
	"slices"
	"strings"
	"testing"
)

// doc makes a small OpenAPI description with one operation, POST /things, whose body is op (YAML, written at the left
// margin). Every case below is a pair of these, so what differs is the one thing the case is about.
func doc(op string) string {
	var b strings.Builder
	b.WriteString("openapi: 3.0.3\ninfo: {title: t, version: '1'}\ncomponents:\n  securitySchemes:\n    key: {type: apiKey, in: header, name: X-Key}\n    oauth: {type: oauth2, flows: {}}\npaths:\n  /things:\n    post:\n      operationId: createThing\n")
	for _, line := range strings.Split(strings.TrimSpace(op), "\n") {
		b.WriteString("      " + line + "\n")
	}
	return b.String()
}

// respMedia is responses with a 200 whose body has the schema in each of the media types, and any other statuses.
func respMedia(schema string, media []string, others ...string) string {
	out := "responses:\n  '200':\n    description: ok\n    content:\n"
	for _, m := range media {
		out += "      " + m + ":\n        schema: " + schema + "\n"
	}
	for _, o := range others {
		out += "  '" + o + "': {description: other}\n"
	}
	return strings.TrimRight(out, "\n")
}

// resp is a 200 response whose JSON body has the schema.
func resp(schema string) string { return respMedia(schema, []string{"application/json"}) }

// body is a request body with the schema.
func body(required bool, schema string) string {
	return bodyMedia(required, schema, "application/json")
}

func bodyMedia(required bool, schema string, media ...string) string {
	r := "false"
	if required {
		r = "true"
	}
	out := "requestBody:\n  required: " + r + "\n  content:\n"
	for _, m := range media {
		out += "    " + m + ":\n      schema: " + schema + "\n"
	}
	return out + noop
}

func param(in, name string, required bool, schema string) string {
	r := "false"
	if required {
		r = "true"
	}
	return "parameters:\n  - {name: " + name + ", in: " + in + ", required: " + r + ", schema: " + schema + "}\n" + noop
}

// noop is the 200 response every operation has unless a case is about responses.
const noop = "responses:\n  '200':\n    description: ok\n    content:\n      application/json:\n        schema: {type: object}"

type kindCase struct {
	kind      string
	severity  string
	old, next string // the whole description
	field     string // the field or name the change is at, "" when it has none
}

func kindCases() []kindCase {
	const other = "  /other:\n    get:\n      responses:\n        '200': {description: ok}\n"
	obj := func(props, required string) string {
		return "{type: object, required: [" + required + "], properties: {" + props + "}}"
	}
	return []kindCase{
		// Operations
		{OperationAdded, Safe, doc(noop), doc(noop) + other, ""},
		{OperationRemoved, Breaking, doc(noop) + other, doc(noop), ""},
		{OperationMoved, Breaking, doc(noop), strings.Replace(doc(noop), "/things:", "/stuff:", 1), ""},
		{OperationDeprecated, Info, doc(noop), doc("deprecated: true\n" + noop), ""},
		{OperationUndeprecated, Info, doc("deprecated: true\n" + noop), doc(noop), ""},
		// Parameters
		{ParamAddedRequired, Breaking, doc(noop), doc(param("query", "tenant", true, "{type: string}")), "query:tenant"},
		{ParamAddedOptional, Safe, doc(noop), doc(param("query", "limit", false, "{type: integer}")), "query:limit"},
		{ParamRemoved, Breaking, doc(param("query", "limit", false, "{type: integer}")), doc(noop), "query:limit"},
		{ParamNowRequired, Breaking, doc(param("query", "q", false, "{type: string}")), doc(param("query", "q", true, "{type: string}")), "query:q"},
		{ParamNowOptional, Safe, doc(param("header", "X-Tenant", true, "{type: string}")), doc(param("header", "X-Tenant", false, "{type: string}")), "header:X-Tenant"},
		{ParamTypeChanged, Breaking, doc(param("query", "n", false, "{type: integer}")), doc(param("query", "n", false, "{type: string}")), "query:n"},
		{ParamEnumRemoved, Breaking, doc(param("query", "sort", false, "{type: string, enum: [asc, desc, random]}")), doc(param("query", "sort", false, "{type: string, enum: [asc, desc]}")), "query:sort"},
		{ParamEnumAdded, Safe, doc(param("query", "sort", false, "{type: string, enum: [asc]}")), doc(param("query", "sort", false, "{type: string, enum: [asc, desc]}")), "query:sort"},
		// Request body
		{BodyAddedRequired, Breaking, doc(noop), doc(body(true, "{type: object}")), ""},
		{BodyAddedOptional, Safe, doc(noop), doc(body(false, "{type: object}")), ""},
		{BodyRemoved, Breaking, doc(body(false, "{type: object}")), doc(noop), ""},
		{BodyNowRequired, Breaking, doc(body(false, "{type: object}")), doc(body(true, "{type: object}")), ""},
		{BodyNowOptional, Safe, doc(body(true, "{type: object}")), doc(body(false, "{type: object}")), ""},
		{BodyMediaRemoved, Breaking, doc(bodyMedia(true, "{type: object}", "application/json", "application/xml")), doc(body(true, "{type: object}")), "application/xml"},
		{BodyMediaAdded, Safe, doc(body(true, "{type: object}")), doc(bodyMedia(true, "{type: object}", "application/json", "application/xml")), "application/xml"},
		{BodyFieldAddedRequired, Breaking, doc(body(true, obj("name: {type: string}", "name"))), doc(body(true, obj("name: {type: string}, email: {type: string}", "name, email"))), "email"},
		{BodyFieldAddedOptional, Safe, doc(body(true, obj("name: {type: string}", "name"))), doc(body(true, obj("name: {type: string}, nick: {type: string}", "name"))), "nick"},
		{BodyFieldRemoved, Breaking, doc(body(true, obj("name: {type: string}, nick: {type: string}", "name"))), doc(body(true, obj("name: {type: string}", "name"))), "nick"},
		{BodyFieldNowRequired, Breaking, doc(body(true, obj("name: {type: string}", ""))), doc(body(true, obj("name: {type: string}", "name"))), "name"},
		{BodyFieldNowOptional, Safe, doc(body(true, obj("name: {type: string}", "name"))), doc(body(true, obj("name: {type: string}", ""))), "name"},
		{BodyFieldTypeChanged, Breaking, doc(body(true, obj("age: {type: integer}", "age"))), doc(body(true, obj("age: {type: string}", "age"))), "age"},
		{BodyFieldNowNullable, Safe, doc(body(true, obj("age: {type: integer}", "age"))), doc(body(true, obj("age: {type: integer, nullable: true}", "age"))), "age"},
		{BodyFieldNotNullable, Breaking, doc(body(true, obj("age: {type: integer, nullable: true}", "age"))), doc(body(true, obj("age: {type: integer}", "age"))), "age"},
		{BodyEnumRemoved, Breaking, doc(body(true, obj("kind: {type: string, enum: [a, b]}", "kind"))), doc(body(true, obj("kind: {type: string, enum: [a]}", "kind"))), "kind"},
		{BodyEnumAdded, Safe, doc(body(true, obj("kind: {type: string, enum: [a]}", "kind"))), doc(body(true, obj("kind: {type: string, enum: [a, b]}", "kind"))), "kind"},
		// Responses
		{ResponseAdded, Safe, doc(resp("{type: object}")), doc(respMedia("{type: object}", []string{"application/json"}, "404")), "404"},
		{ResponseRemoved, Breaking, doc(respMedia("{type: object}", []string{"application/json"}, "202")), doc("responses:\n  '202': {description: other}"), "200"},
		{ResponseMediaRemoved, Breaking, doc(respMedia("{type: object}", []string{"application/json", "text/csv"})), doc(resp("{type: object}")), "200:text/csv"},
		{ResponseMediaAdded, Safe, doc(resp("{type: object}")), doc(respMedia("{type: object}", []string{"application/json", "text/csv"})), "200:text/csv"},
		{ResponseFieldAdded, Safe, doc(resp(obj("id: {type: string}", "id"))), doc(resp(obj("id: {type: string}, at: {type: string}", "id"))), "at"},
		{ResponseFieldRemoved, Breaking, doc(resp(obj("id: {type: string}, at: {type: string}", "id"))), doc(resp(obj("id: {type: string}", "id"))), "at"},
		{ResponseFieldNowOptional, Breaking, doc(resp(obj("id: {type: string}", "id"))), doc(resp(obj("id: {type: string}", ""))), "id"},
		{ResponseFieldNowRequired, Safe, doc(resp(obj("id: {type: string}", ""))), doc(resp(obj("id: {type: string}", "id"))), "id"},
		{ResponseFieldTypeChanged, Breaking, doc(resp(obj("total: {type: integer}", "total"))), doc(resp(obj("total: {type: string}", "total"))), "total"},
		{ResponseFieldNowNullable, Breaking, doc(resp(obj("total: {type: integer}", "total"))), doc(resp(obj("total: {type: integer, nullable: true}", "total"))), "total"},
		{ResponseFieldNotNullable, Safe, doc(resp(obj("total: {type: integer, nullable: true}", "total"))), doc(resp(obj("total: {type: integer}", "total"))), "total"},
		{ResponseEnumAdded, Breaking, doc(resp(obj("state: {type: string, enum: [open]}", "state"))), doc(resp(obj("state: {type: string, enum: [open, closed]}", "state"))), "state"},
		{ResponseEnumRemoved, Safe, doc(resp(obj("state: {type: string, enum: [open, closed]}", "state"))), doc(resp(obj("state: {type: string, enum: [open]}", "state"))), "state"},
		// Security
		{SecurityAdded, Breaking, doc(noop), doc("security:\n  - key: []\n" + noop), ""},
		{SecurityRemoved, Safe, doc("security:\n  - key: []\n" + noop), doc(noop), ""},
		{SecurityChanged, Breaking, doc("security:\n  - key: []\n" + noop), doc("security:\n  - oauth: []\n" + noop), ""},
	}
}

func TestDiff_Given_one_thing_changed_Then_exactly_that_kind_and_severity_come_back(t *testing.T) {
	// Before: n/a. There was no way to say what a new version of a description changed, or whether it broke a caller.
	for _, c := range kindCases() {
		t.Run(c.kind, func(t *testing.T) {
			old, err := Parse([]byte(c.old))
			if err != nil {
				t.Fatal(err)
			}
			next, err := Parse([]byte(c.next))
			if err != nil {
				t.Fatal(err)
			}

			got := Diff(old, next)

			if len(got) != 1 {
				t.Fatalf("want one %s change, got %d: %+v", c.kind, len(got), texts(got))
			}
			ch := got[0]
			at := ch.Field
			if at == "" {
				at = ch.Name
			}
			if ch.Kind != c.kind || ch.Severity != c.severity || at != c.field || ch.Text == "" {
				t.Errorf("got kind %s severity %s at %q (%q), want %s %s at %q", ch.Kind, ch.Severity, at, ch.Text, c.kind, c.severity, c.field)
			}
		})
	}
}

func TestDiff_Given_the_cases_Then_every_kind_of_change_has_one(t *testing.T) {
	have := map[string]bool{}
	for _, c := range kindCases() {
		have[c.kind] = true
	}
	for _, k := range Kinds() {
		if !have[k] {
			t.Errorf("the kind %s has no case", k)
		}
	}
	if len(Kinds()) != len(have) {
		t.Errorf("%d kinds, %d cases cover distinct kinds", len(Kinds()), len(have))
	}
}

func texts(changes []Change) []string {
	out := make([]string, len(changes))
	for i, c := range changes {
		out[i] = c.Kind + ": " + c.Text
	}
	return out
}

func TestDiff_Given_two_descriptions_Then_the_changes_come_in_a_fixed_order_whatever_the_order_in_the_files(t *testing.T) {
	a := doc(param("query", "a", true, "{type: string}"))
	b := strings.Replace(a, "- {name: a", "- {name: z, in: query, required: true, schema: {type: string}}\n  - {name: a", 1)
	old, _ := Parse([]byte(doc(noop)))
	one, _ := Parse([]byte(a))
	two, _ := Parse([]byte(b))

	first := texts(Diff(old, two))
	second := texts(Diff(old, two))

	if !slices.Equal(first, second) || len(Diff(one, two)) != 1 {
		t.Errorf("order changed or the diff of one parameter was not one change: %v", first)
	}
}
