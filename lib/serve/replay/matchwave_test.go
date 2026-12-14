// SPDX-License-Identifier: Apache-2.0

package replay_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func searchService() spec {
	return spec{
		path:     "pets/search",
		versions: []ver{{label: "1", method: "POST", url: "{{env.base_url}}/pets/search"}},
		examples: map[string]string{
			"any":       `{"status": 200, "default": true, "body": {"hit": "any"}}`,
			"contains":  `{"status": 200, "when": [{"path": "body.q", "test": "contains", "value": "cat"}], "body": {"hit": "contains"}}`,
			"regex":     `{"status": 200, "when": [{"path": "header.x-trace", "test": "regex", "value": "^t-[0-9]+$"}], "body": {"hit": "regex"}}`,
			"jsonpath":  `{"status": 200, "when": [{"path": "body", "test": "jsonpath", "expr": "$.filters[0].tag", "value": "fluffy"}], "body": {"hit": "jsonpath"}}`,
			"rawtext":   `{"status": 200, "when": [{"path": "body", "test": "contains", "value": "needle"}], "body": {"hit": "rawtext"}}`,
			"badregex":  `{"status": 200, "when": [{"path": "body.q", "test": "regex", "value": "("}], "body": {"hit": "badregex"}}`,
			"badexpr":   `{"status": 200, "when": [{"path": "body", "test": "jsonpath", "expr": "$[", "value": "x"}], "body": {"hit": "badexpr"}}`,
			"query":     `{"status": 200, "when": [{"path": "query.page", "test": "equals", "value": "2"}], "body": {"hit": "query"}}`,
			"broad":     `{"status": 200, "when": [{"path": "body.kind", "test": "contains", "value": "do"}], "body": {"hit": "broad"}}`,
			"zz-narrow": `{"status": 200, "when": [{"path": "body.kind", "test": "equals", "value": "dog"}, {"path": "query.page", "test": "present"}], "body": {"hit": "narrow"}}`,
		},
	}
}

func search(f *fixture, target, body string, headers ...string) reply {
	req := httptest.NewRequestWithContext(context.Background(), "POST", target, strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return f.doRequest(req)
}

func hit(t *testing.T, got reply) string {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("status %d: %s", got.status, got.body)
	}
	h, _ := got.json(t)["hit"].(string)
	return h
}

func TestHandler_Given_match_predicates_When_the_call_fits_one_Then_that_example_answers(t *testing.T) {
	// Before: an example could only test that a body, query or header value was missing, present or equal.
	f := newFixture(t, searchService()).materialise().start()
	cases := []struct {
		name, target, body string
		headers            []string
		want               string
	}{
		{"nothing fits", "/pets/search", `{"q": "dog"}`, nil, "any"},
		{"contains on a field", "/pets/search", `{"q": "black cat"}`, nil, "contains"},
		{"regex on a header", "/pets/search", `{}`, []string{"X-Trace", "t-42"}, "regex"},
		{"regex that does not fit", "/pets/search", `{}`, []string{"X-Trace", "t-4x"}, "any"},
		{"jsonpath equals", "/pets/search", `{"filters": [{"tag": "fluffy"}]}`, nil, "jsonpath"},
		{"jsonpath other value", "/pets/search", `{"filters": [{"tag": "bald"}]}`, nil, "any"},
		{"contains on the body text", "/pets/search", `{"note": "a needle here"}`, nil, "rawtext"},
		{"query equals", "/pets/search?page=2", `{}`, nil, "query"},
	}

	for _, c := range cases {
		if got := hit(t, search(f, c.target, c.body, c.headers...)); got != c.want {
			t.Errorf("%s: answered by %q, want %q", c.name, got, c.want)
		}
	}
}

func TestHandler_Given_several_examples_match_When_they_differ_in_specificity_Then_the_most_specific_wins(t *testing.T) {
	// Before: the first example that matched, in file-name order, answered, so "broad" shadowed "zz-narrow".
	f := newFixture(t, searchService()).materialise().start()

	got := hit(t, search(f, "/pets/search?page=1", `{"kind": "dog"}`))
	again := hit(t, search(f, "/pets/search?page=1", `{"kind": "dog"}`))
	broadOnly := hit(t, search(f, "/pets/search", `{"kind": "dog"}`))

	if got != "narrow" || again != "narrow" {
		t.Errorf("two conditions: %q then %q, want narrow", got, again)
	}
	if broadOnly != "broad" {
		t.Errorf("one of the two conditions: %q, want broad", broadOnly)
	}
}

func TestHandler_Given_a_malformed_condition_When_a_call_arrives_Then_the_file_is_not_used(t *testing.T) {
	f := newFixture(t, searchService()).materialise().start()

	got := hit(t, search(f, "/pets/search", `{"q": "("}`))

	if got != "any" {
		t.Fatalf("a bad regular expression answered: %q", got)
	}
}

func TestHandler_Given_a_condition_in_a_saved_response_When_it_matches_Then_the_recording_answers(t *testing.T) {
	f := newFixture(t, spec{
		path:     "pets/list",
		versions: get("{{env.base_url}}/pets"),
		examples: map[string]string{"plain": `{"status": 200, "default": true, "body": {"hit": "plain"}}`},
		saved: map[string]map[string]string{"1": {
			"404": `{"status": 200, "when": [{"path": "query.owner", "test": "regex", "value": "^ann"}], "body": {"json": {"hit": "recording"}}}`,
		}},
	}).materialise().start()

	if got := hit(t, f.do("GET", "/pets?owner=anna")); got != "recording" {
		t.Errorf("matching call: %q", got)
	}
	if got := hit(t, f.do("GET", "/pets?owner=bob")); got != "plain" {
		t.Errorf("other call: %q", got)
	}
}
