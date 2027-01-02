// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// streamDoc is a document with one operation, /chat, that answers only with an event stream.
func streamDoc(method, operation string) string {
	return fmt.Sprintf(`openapi: 3.0.3
info: {title: Chat, version: "1.0"}
paths:
  /chat:
    %s:
      operationId: chat
%s
      responses:
        "200":
          description: events
          content:
            text/event-stream:
              schema: {type: string}
`, method, operation)
}

func importChat(t *testing.T, doc string) model.RequestVersion {
	t.Helper()
	got, diags := importDoc(t, doc)
	if diags.HasErrors() || len(got.Requests) != 1 {
		t.Fatalf("%d requests, diags %v", len(got.Requests), diags)
	}
	return got.Requests[0].Versions[0]
}

// sentAddress is the address a stream request connects to when its parameters have these values.
func sentAddress(t *testing.T, v model.RequestVersion, inputs map[string]any) string {
	t.Helper()
	if v.Async == nil {
		t.Fatalf("not a stream request: %+v", v)
	}
	tpl, err := template.Parse(v.Async.Server)
	if err != nil {
		t.Fatalf("server %q: %v", v.Async.Server, err)
	}
	r, err := tpl.Render(template.Scope{Bare: []string{"inputs"},
		Values: map[string]any{"env": map[string]any{"base_url": "http://api"}, "inputs": inputs}})
	if err != nil {
		t.Fatalf("rendering %q: %v", v.Async.Server, err)
	}
	return fmt.Sprint(r.Value)
}

// Before: any operation that answered only with text/event-stream became an SSE request, which can only GET: a
// POST /chat lost its method, its query and its body.
func TestImport_Given_a_streaming_operation_that_is_not_a_GET_When_imported_Then_it_stays_an_HTTP_request(t *testing.T) {
	for _, method := range []string{"post", "put", "patch", "delete"} {
		t.Run(method, func(t *testing.T) {
			// Arrange
			doc := streamDoc(method, `      parameters: [{name: model, in: query, required: true, schema: {type: string}}]
      requestBody:
        content:
          application/json: {example: {prompt: hi}}`)

			// Act
			v := importChat(t, doc)

			// Assert
			want := (operation{method: method}).verb()
			if v.Async != nil || v.Method != want || v.URL != "{{env.base_url}}/chat" {
				t.Fatalf("want an HTTP %s, got %+v", want, v)
			}
			if len(v.Query) != 1 || v.Query[0] != (model.KeyValue{Key: "model", Value: "{{model}}"}) {
				t.Errorf("query %+v", v.Query)
			}
			if v.Body.JSON != "{\n  \"prompt\": \"hi\"\n}" {
				t.Errorf("body %q", v.Body.JSON)
			}
		})
	}
}

// Before: a POST with no request body and no parameters was turned into a GET as well.
func TestImport_Given_a_streaming_POST_without_a_body_When_imported_Then_it_stays_a_POST(t *testing.T) {
	// Act
	v := importChat(t, streamDoc("post", ""))

	// Assert
	if v.Async != nil || v.Method != "POST" {
		t.Fatalf("want an HTTP POST, got %+v", v)
	}
}

// Before: a GET that takes a request body became an SSE request, which sends none.
func TestImport_Given_a_streaming_GET_with_a_request_body_When_imported_Then_it_stays_an_HTTP_request(t *testing.T) {
	// Arrange
	doc := streamDoc("get", `      requestBody:
        content:
          application/json: {example: {since: 1}}`)

	// Act
	v := importChat(t, doc)

	// Assert
	if v.Async != nil || v.Method != "GET" || v.Body.JSON != "{\n  \"since\": 1\n}" {
		t.Fatalf("want an HTTP GET with its body, got %+v", v)
	}
}

// Before: the query parameters of a GET stream were dropped: the SSE request only had the path as its server.
func TestImport_Given_a_streaming_GET_with_required_query_parameters_When_imported_Then_the_server_address_has_them(t *testing.T) {
	// Arrange
	doc := streamDoc("get", `      parameters:
        - {name: topic, in: query, required: true, schema: {type: string}}
        - {name: "filter[kind]", in: query, required: true, schema: {type: string}}`)

	// Act
	v := importChat(t, doc)

	// Assert
	got := sentAddress(t, v, map[string]any{"topic": "news", "filter_kind_": 7})
	if want := "http://api/chat?topic=news&filter%5Bkind%5D=7"; got != want {
		t.Errorf("address %q, want %q", got, want)
	}
}

// Before: an optional query parameter of a GET stream was dropped, so a value given for it went nowhere. As on an
// HTTP request, it is sent when it has a value and left out otherwise.
func TestImport_Given_a_streaming_GET_with_optional_query_parameters_When_imported_Then_only_those_with_a_value_are_sent(t *testing.T) {
	// Arrange
	doc := streamDoc("get", `      parameters:
        - {name: since, in: query, schema: {type: integer}}
        - {name: topic, in: query, required: true, schema: {type: string}}
        - {name: tag, in: query, schema: {type: string}}`)

	// Act
	v := importChat(t, doc)

	// Assert
	cases := []struct {
		name   string
		inputs map[string]any
		want   string
	}{
		{"no value", map[string]any{"topic": "news"}, "http://api/chat?topic=news"},
		{"empty value", map[string]any{"topic": "news", "since": ""}, "http://api/chat?topic=news"},
		{"one value", map[string]any{"topic": "news", "since": 0}, "http://api/chat?topic=news&since=0"},
		{"both values", map[string]any{"topic": "news", "since": 5, "tag": "a"}, "http://api/chat?topic=news&since=5&tag=a"},
	}
	for _, c := range cases {
		if got := sentAddress(t, v, c.inputs); got != c.want {
			t.Errorf("%s: address %q, want %q", c.name, got, c.want)
		}
	}
}

// Before: the path item's parameters, shared by its operations, were dropped from a GET stream like its own. With
// nothing required the address keeps a bare "?", which asks for nothing.
func TestImport_Given_a_streaming_GET_with_only_optional_query_parameters_When_imported_Then_the_address_is_usable(t *testing.T) {
	// Arrange
	doc := `openapi: 3.0.3
info: {title: Chat, version: "1.0"}
paths:
  /chat:
    parameters: [{name: since, in: query, schema: {type: integer}}]
    get:
      operationId: chat
      responses:
        "200": {description: events, content: {text/event-stream: {}}}
`

	// Act
	v := importChat(t, doc)

	// Assert
	if got := sentAddress(t, v, nil); got != "http://api/chat?" {
		t.Errorf("without a value: %q", got)
	}
	if got := sentAddress(t, v, map[string]any{"since": 5}); got != "http://api/chat?&since=5" {
		t.Errorf("with a value: %q", got)
	}
}
