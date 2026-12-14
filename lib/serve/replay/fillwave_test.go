// SPDX-License-Identifier: Apache-2.0

package replay_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func templated() spec {
	return spec{
		path:     "pets/get",
		versions: get("{{env.base_url}}/pets/{{petId}}"),
		examples: map[string]string{
			"ok": `{"status": 200, "headers": [{"name": "X-Pet", "value": "pet-{{request.path.petId}}"}, {"name": "X-Echo", "value": "{{request.header.x-echo}}"}],
				"body": {"id": "{{request.path.petId}}", "page": "{{request.query.page ?? 'first'}}", "who": "{{request.body.owner.name}}",
				"count": "{{request.body.n + 1}}", "method": "{{request.method}}", "secret": "{{secret.token}}", "env": "{{env.base_url}}",
				"gen": "{{$int(7, 7)}}", "first": "{{request.body.items[0].id}}", "dotted": "{{request.body.items.0.id}}", "legacy": "{{uuid}}"}}`,
		},
	}
}

func TestHandler_Given_a_templated_response_When_called_Then_request_values_fill_it_in_a_sandbox(t *testing.T) {
	// Before: a body could use {{uuid}}, {{now}} and {{request.body.x}} only: no path parameters, no defaults, no
	// expressions, no headers of the answer.
	f := newFixture(t, templated()).materialise().start()
	req := httptest.NewRequestWithContext(context.Background(), "GET", "/pets/42?page=3", strings.NewReader(`{"owner": {"name": "Ann \"A\""}, "n": 4, "items": [{"id": "x1"}]}`))
	req.Header.Set("X-Echo", "hello")

	got := f.doRequest(req)

	m := got.json(t)
	want := map[string]string{"id": "42", "page": "3", "who": `Ann "A"`, "count": "5", "method": "GET", "gen": "7", "first": "x1", "dotted": "x1"}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s = %v, want %q", k, m[k], v)
		}
	}
	if m["secret"] != "{{secret.token}}" || m["env"] != "{{env.base_url}}" {
		t.Errorf("secret and env must not be reachable: %v %v", m["secret"], m["env"])
	}
	if id, _ := m["legacy"].(string); len(id) != 36 {
		t.Errorf("{{uuid}} kept its meaning: %q", id)
	}
	if got.header.Get("X-Pet") != "pet-42" || got.header.Get("X-Echo") != "hello" {
		t.Errorf("headers %v", got.header)
	}
}

func TestHandler_Given_a_default_in_a_placeholder_When_the_value_is_missing_Then_the_default_is_used(t *testing.T) {
	f := newFixture(t, templated()).materialise().start()

	m := f.do("GET", "/pets/1").json(t)

	if m["page"] != "first" {
		t.Errorf("page = %v", m["page"])
	}
}

func TestHandler_Given_a_header_value_with_a_line_break_When_it_is_echoed_Then_the_header_is_dropped(t *testing.T) {
	// A request header cannot carry a line break through HTTP, but a template must not rely on that.
	f := newFixture(t, templated()).materialise().start()
	req := httptest.NewRequestWithContext(context.Background(), "GET", "/pets/1", nil)
	req.Header.Set("X-Echo", "a\r\nSet-Cookie: x=1")

	got := f.doRequest(req)

	if got.header.Get("Set-Cookie") != "" || got.header.Get("X-Echo") != "" {
		t.Errorf("headers %v", got.header)
	}
}
