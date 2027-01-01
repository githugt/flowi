// SPDX-License-Identifier: Apache-2.0

package replay_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

const createSpec = `{
  "parameters": [
    {"name": "limit", "key": "limit", "in": "query", "required": false, "schema": {"type": "integer", "minimum": 1, "maximum": 50}},
    {"name": "X-Tenant", "key": "X_Tenant", "in": "header", "required": true, "schema": {"type": "string"}},
    {"name": "ownerId", "key": "ownerId", "in": "path", "required": true, "schema": {"type": "integer"}}
  ],
  "requestBody": {"required": true, "schema": {"type": "object", "required": ["name"], "properties": {"name": {"type": "string", "minLength": 2}, "age": {"type": "integer"}}, "additionalProperties": false}}
}`

func strictFixture(t *testing.T, strict bool) *fixture {
	t.Helper()
	f := newFixture(t, spec{
		path:     "owners/pets/create",
		versions: []ver{{label: "1", method: "POST", url: "{{env.base_url}}/owners/{{ownerId}}/pets"}},
		examples: map[string]string{"created": ex(201, `{"ok": true}`)},
	}).materialise()
	f.schema("owners/pets/create", "1-spec.json", createSpec)
	f.options.Strict = strict
	return f.start()
}

func create(f *fixture, target, body string, headers ...string) reply {
	req := httptest.NewRequestWithContext(context.Background(), "POST", target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return f.doRequest(req)
}

func problemOf(t *testing.T, got reply) map[string]any {
	t.Helper()
	if got.status != 400 || got.header.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("want a 400 problem, got %d %q: %s", got.status, got.header.Get("Content-Type"), got.body)
	}
	m := got.json(t)
	for _, k := range []string{"type", "title", "status", "detail", "instance", "errors"} {
		if m[k] == nil {
			t.Errorf("the problem has no %q: %s", k, got.body)
		}
	}
	return m
}

func TestHandler_Given_strict_mode_When_the_call_fits_the_description_Then_it_is_answered_normally(t *testing.T) {
	f := strictFixture(t, true)

	got := create(f, "/owners/5/pets?limit=10", `{"name": "Rex", "age": 3}`, "X-Tenant", "acme")

	if got.status != 201 {
		t.Fatalf("%d %s", got.status, got.body)
	}
}

func TestHandler_Given_strict_mode_When_the_call_breaks_the_description_Then_a_problem_says_what(t *testing.T) {
	// Before: the replayer answered the example whatever was sent, so a client that sent a bad call was never told.
	f := strictFixture(t, true)
	cases := []struct {
		name, target, body string
		headers            []string
		want               []string
	}{
		{"missing header", "/owners/5/pets", `{"name": "Rex"}`, nil, []string{"X-Tenant"}},
		{"bad query type", "/owners/5/pets?limit=ten", `{"name": "Rex"}`, []string{"X-Tenant", "a"}, []string{"limit", "not an integer"}},
		{"query out of range", "/owners/5/pets?limit=99", `{"name": "Rex"}`, []string{"X-Tenant", "a"}, []string{"limit"}},
		{"bad path parameter", "/owners/abc/pets", `{"name": "Rex"}`, []string{"X-Tenant", "a"}, []string{"ownerId", "not an integer"}},
		{"missing body", "/owners/5/pets", ``, []string{"X-Tenant", "a"}, []string{"body", "required"}},
		{"body breaks the schema", "/owners/5/pets", `{"name": "R", "color": "red"}`, []string{"X-Tenant", "a"}, []string{"body"}},
		{"body is not JSON", "/owners/5/pets", `{nope`, []string{"X-Tenant", "a"}, []string{"body"}},
	}

	for _, c := range cases {
		m := problemOf(t, create(f, c.target, c.body, c.headers...))
		detail, _ := m["detail"].(string)
		for _, w := range c.want {
			if !strings.Contains(detail, w) {
				t.Errorf("%s: detail %q lacks %q", c.name, detail, w)
			}
		}
	}
}

func TestHandler_Given_strict_mode_When_path_or_method_are_unknown_Then_400_not_404(t *testing.T) {
	f := strictFixture(t, true)

	path := f.do("GET", "/nothing/here")
	method := f.do("DELETE", "/owners/5/pets")

	if m := problemOf(t, path); m["type"] != "urn:flowi:problem:unknown-path" {
		t.Errorf("path problem type %v", m["type"])
	}
	if m := problemOf(t, method); m["type"] != "urn:flowi:problem:unknown-method" || method.header.Get("Allow") != "POST" {
		t.Errorf("method problem %v allow %q", m["type"], method.header.Get("Allow"))
	}
}

func TestHandler_Given_no_strict_mode_When_the_call_breaks_the_description_Then_it_is_still_answered(t *testing.T) {
	f := strictFixture(t, false)

	bad := create(f, "/owners/abc/pets?limit=ten", `{"x": 1}`)
	unknown := f.do("GET", "/nothing/here")

	if bad.status != 201 || unknown.status != 404 {
		t.Fatalf("lenient mode changed: %d and %d", bad.status, unknown.status)
	}
}

func TestHandler_Given_strict_mode_and_a_hand_made_request_When_called_Then_only_path_and_method_are_checked(t *testing.T) {
	f := newFixture(t, spec{path: "a/b", versions: get("{{env.base_url}}/a"), examples: map[string]string{"x": ex(200, `{}`)}}).materialise()
	f.options.Strict = true
	f.start()

	if got := f.do("GET", "/a?whatever=1"); got.status != 200 {
		t.Fatalf("%d %s", got.status, got.body)
	}
}

// Before: a list in the query was never sent to a strict replayer in a test, repeated or comma separated.
func TestHandler_Given_strict_mode_and_a_list_in_the_query_Then_every_item_is_checked(t *testing.T) {
	f := newFixture(t, spec{
		path:     "pets/list",
		versions: []ver{{label: "1", method: "GET", url: "{{env.base_url}}/pets"}},
		examples: map[string]string{"ok": ex(200, `[]`)},
	}).materialise()
	f.schema("pets/list", "1-spec.json", `{"parameters": [{"name": "id", "key": "id", "in": "query", "required": true, "schema": {"type": "array", "items": {"type": "integer"}, "maxItems": 3}}]}`)
	f.options.Strict = true
	f.start()
	get := func(query string) int {
		return f.doRequest(httptest.NewRequestWithContext(context.Background(), "GET", "/pets?"+query, nil)).status
	}

	for query, want := range map[string]int{"id=1&id=2": 200, "id=1,2,3": 200, "id=1,x": 400, "id=1,2&id=3,4": 400} {
		if got := get(query); got != want {
			t.Errorf("%s: status %d, want %d", query, got, want)
		}
	}
}
