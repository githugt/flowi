// SPDX-License-Identifier: Apache-2.0

package specimpact

import (
	"testing"

	"github.com/githugt/flowi/lib/internal/specdiff"
	"github.com/githugt/flowi/lib/model"
)

func jsonBody(text string) model.Body { return model.Body{JSON: text} }

func TestOwn_Given_a_change_of_what_the_api_takes_Then_what_the_request_sends_decides(t *testing.T) {
	cases := []struct {
		name    string
		change  specdiff.Change
		version model.RequestVersion
		hit     bool
		certain bool
	}{
		// the operation
		{"an operation removed", specdiff.Change{Part: specdiff.PartOperation, Kind: specdiff.OperationRemoved, Operation: "GET /a"}, model.RequestVersion{}, true, true},
		{"an operation moved", specdiff.Change{Part: specdiff.PartOperation, Kind: specdiff.OperationMoved, From: "GET /a", To: "GET /b"}, model.RequestVersion{}, true, true},
		{"an operation only deprecated", specdiff.Change{Part: specdiff.PartOperation, Kind: specdiff.OperationDeprecated}, model.RequestVersion{}, false, false},
		// security
		{"security added to a request that sends none", specdiff.Change{Part: specdiff.PartSecurity, Kind: specdiff.SecurityAdded, To: "bearer"}, model.RequestVersion{}, true, false},
		{"security added to a request with authentication", specdiff.Change{Part: specdiff.PartSecurity, Kind: specdiff.SecurityAdded, To: "bearer"}, model.RequestVersion{Auth: &model.Auth{Type: "bearer"}}, false, false},
		{"security changed for a request with an Authorization header", specdiff.Change{Part: specdiff.PartSecurity, Kind: specdiff.SecurityChanged, To: "bearer"}, model.RequestVersion{Headers: []model.KeyValue{{Key: "authorization", Value: "x"}}}, false, false},
		{"security removed", specdiff.Change{Part: specdiff.PartSecurity, Kind: specdiff.SecurityRemoved}, model.RequestVersion{}, false, false},
		// parameters
		{"a required query parameter the request does not send", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamAddedRequired, Name: "query:tenant"}, model.RequestVersion{}, true, true},
		{"a required query parameter that is switched off", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamNowRequired, Name: "query:tenant"}, model.RequestVersion{Query: []model.KeyValue{{Key: "tenant", Value: "a", Disabled: true}}}, true, true},
		{"a required query parameter the request sends", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamNowRequired, Name: "query:tenant"}, model.RequestVersion{Query: []model.KeyValue{{Key: "tenant", Value: "a"}}}, false, false},
		{"a required header, named in another case", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamAddedRequired, Name: "header:X-Tenant"}, model.RequestVersion{Headers: []model.KeyValue{{Key: "x-tenant", Value: "a"}}}, false, false},
		{"a query parameter removed that the request sends", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamRemoved, Name: "query:limit"}, model.RequestVersion{Query: []model.KeyValue{{Key: "limit", Value: "5"}}}, true, true},
		{"a query parameter removed that the request does not send", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamRemoved, Name: "query:limit"}, model.RequestVersion{}, false, false},
		{"a query name is case sensitive", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamRemoved, Name: "query:limit"}, model.RequestVersion{Query: []model.KeyValue{{Key: "Limit", Value: "5"}}}, false, false},
		{"a parameter that is now an integer sent as text", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamTypeChanged, Name: "query:limit", To: "integer"}, model.RequestVersion{Query: []model.KeyValue{{Key: "limit", Value: "many"}}}, true, true},
		{"a parameter that is now an integer sent as one", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamTypeChanged, Name: "query:limit", To: "integer"}, model.RequestVersion{Query: []model.KeyValue{{Key: "limit", Value: "5"}}}, false, false},
		{"a parameter that is now an integer sent as a template", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamTypeChanged, Name: "query:limit", To: "integer"}, model.RequestVersion{Query: []model.KeyValue{{Key: "limit", Value: "{{n}}"}}}, false, false},
		{"a parameter that is now a boolean sent as yes", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamTypeChanged, Name: "query:all", To: "boolean"}, model.RequestVersion{Query: []model.KeyValue{{Key: "all", Value: "yes"}}}, true, true},
		{"a parameter that is now a number sent as a decimal", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamTypeChanged, Name: "query:rate", To: "number"}, model.RequestVersion{Query: []model.KeyValue{{Key: "rate", Value: "1.5"}}}, false, false},
		{"an enum value removed that the request sends", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamEnumRemoved, Name: "query:status", From: "open"}, model.RequestVersion{Query: []model.KeyValue{{Key: "status", Value: "open"}}}, true, true},
		{"an enum value removed that the request does not send", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamEnumRemoved, Name: "query:status", From: "open"}, model.RequestVersion{Query: []model.KeyValue{{Key: "status", Value: "closed"}}}, false, false},
		{"an enum value removed where a template is sent", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamEnumRemoved, Name: "query:status", From: "open"}, model.RequestVersion{Query: []model.KeyValue{{Key: "status", Value: "{{state}}"}}}, true, false},
		{"a path parameter is not told apart", specdiff.Change{Part: specdiff.PartParam, Kind: specdiff.ParamAddedRequired, Name: "path:id"}, model.RequestVersion{}, false, false},
		// the body
		{"a body now required for a request that sends none", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyNowRequired}, model.RequestVersion{}, true, true},
		{"a body now required for a request that sends one", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyAddedRequired}, model.RequestVersion{Body: jsonBody(`{}`)}, false, false},
		{"a body removed that the request sends", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyRemoved}, model.RequestVersion{Body: model.Body{Text: "x"}}, true, true},
		{"a body removed that the request does not send", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyRemoved}, model.RequestVersion{}, false, false},
		{"a json media removed from a json body", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyMediaRemoved, From: "application/json"}, model.RequestVersion{Body: jsonBody(`{}`)}, true, true},
		{"a json media removed from a graphql body", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyMediaRemoved, From: "application/json"}, model.RequestVersion{Body: model.Body{GraphQL: &model.GraphQL{Query: "{a}"}}}, true, true},
		{"a form media removed from a form body", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyMediaRemoved, From: "application/x-www-form-urlencoded"}, model.RequestVersion{Body: model.Body{Form: []model.KeyValue{{Key: "a", Value: "b"}}}}, true, true},
		{"a multipart media removed from a json body", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyMediaRemoved, From: "multipart/form-data"}, model.RequestVersion{Body: jsonBody(`{}`)}, false, false},
		{"a multipart media removed from a multipart body", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyMediaRemoved, From: "multipart/form-data"}, model.RequestVersion{Body: model.Body{Multipart: []model.Field{{Key: "f", Value: "v"}}}}, true, true},
		{"a text media removed from a text body", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyMediaRemoved, From: "text/plain"}, model.RequestVersion{Body: model.Body{Text: "x"}}, true, true},
		// the fields of a body
		{"a field now required that the body lacks", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldNowRequired, Field: "address.city"}, model.RequestVersion{Body: jsonBody(`{"address":{"street":"s"}}`)}, true, true},
		{"a field now required that the body has", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldAddedRequired, Field: "address.city"}, model.RequestVersion{Body: jsonBody(`{"address":{"city":"c"}}`)}, false, false},
		{"a field now required that a template writes", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldNowRequired, Field: "city"}, model.RequestVersion{Body: jsonBody(`{"city":{{city}}}`)}, false, false},
		// Before: a body with a bare template for a value could not be read, so the removed field it still sent was not found.
		{"a field removed that a body with a bare template still sends", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldRemoved, Field: "legacy"}, model.RequestVersion{Body: jsonBody(`{"id":{{id}},"legacy":"x"}`)}, true, true},
		{"a field removed that an item of a list has", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldRemoved, Field: "items[].sku"}, model.RequestVersion{Body: jsonBody(`{"items":[{"sku":"a"}]}`)}, true, true},
		{"a field removed that the body does not have", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldRemoved, Field: "items[].sku"}, model.RequestVersion{Body: jsonBody(`{"items":[{"id":1}]}`)}, false, false},
		{"a field now an integer written as a string", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldTypeChanged, Field: "qty", To: "integer"}, model.RequestVersion{Body: jsonBody(`{"qty":"3"}`)}, true, true},
		{"a field now a number written as an integer", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldTypeChanged, Field: "qty", To: "number"}, model.RequestVersion{Body: jsonBody(`{"qty":3}`)}, false, false},
		{"a field now a string written by a template", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldTypeChanged, Field: "qty", To: "string"}, model.RequestVersion{Body: jsonBody(`{"qty":"{{n}}"}`)}, false, false},
		{"a field now a boolean written as null", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldTypeChanged, Field: "ok", To: "boolean"}, model.RequestVersion{Body: jsonBody(`{"ok":null}`)}, true, true},
		{"a field that can no longer be null and is", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldNotNullable, Field: "note"}, model.RequestVersion{Body: jsonBody(`{"note":null}`)}, true, true},
		{"a field that can no longer be null and is not", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldNotNullable, Field: "note"}, model.RequestVersion{Body: jsonBody(`{"note":"x"}`)}, false, false},
		{"a body enum value removed that is written", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyEnumRemoved, Field: "kind", From: "a"}, model.RequestVersion{Body: jsonBody(`{"kind":"a"}`)}, true, true},
		{"a body enum value removed that another is written", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyEnumRemoved, Field: "kind", From: "a"}, model.RequestVersion{Body: jsonBody(`{"kind":"b"}`)}, false, false},
		{"a body enum value removed where a template is written", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyEnumRemoved, Field: "kind", From: "a"}, model.RequestVersion{Body: jsonBody(`{"kind":"{{kind}}"}`)}, true, false},
		{"a form field removed that the form has", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldRemoved, Field: "user"}, model.RequestVersion{Body: model.Body{Form: []model.KeyValue{{Key: "user", Value: "u"}}}}, true, true},
		{"a form field now required that is switched off", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldNowRequired, Field: "user"}, model.RequestVersion{Body: model.Body{Form: []model.KeyValue{{Key: "user", Value: "u", Disabled: true}, {Key: "other", Value: "o"}}}}, true, true},
		{"a field of a body that is not json says nothing", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldRemoved, Field: "user"}, model.RequestVersion{Body: model.Body{JSON: "not json"}}, false, false},
		{"a field of a request with no body says nothing", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldNowRequired, Field: "user"}, model.RequestVersion{}, false, false},
		{"a change of a body with no field is not matched to one", specdiff.Change{Part: specdiff.PartBody, Kind: specdiff.BodyFieldRemoved}, model.RequestVersion{Body: jsonBody(`{"a":1}`)}, false, false},
		// the responses
		{"a success response removed", specdiff.Change{Part: specdiff.PartResponse, Kind: specdiff.ResponseRemoved, Name: "200"}, model.RequestVersion{}, true, true},
		{"an error response removed", specdiff.Change{Part: specdiff.PartResponse, Kind: specdiff.ResponseRemoved, Name: "404"}, model.RequestVersion{}, false, false},
	}

	for _, c := range cases {
		got := own(c.change, c.version, Hit{Request: "a/b"})

		if len(got) != btoi(c.hit) {
			t.Errorf("%s: got %d hits %+v, want %d", c.name, len(got), got, btoi(c.hit))
			continue
		}
		if c.hit && (got[0].Certain != c.certain || got[0].Via == "" || got[0].Request != "a/b") {
			t.Errorf("%s: got %+v, want certain=%v and a sentence", c.name, got[0], c.certain)
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestBodyFields_Given_a_json_body_Then_the_fields_are_paths_with_their_types(t *testing.T) {
	cases := []struct {
		name, text string
		want       map[string]value
		ok         bool
	}{
		{"a nested object and a list", `{"a":{"b":1,"c":"x"},"l":[{"k":true}]}`,
			map[string]value{"a": {Type: "object"}, "a.b": {Type: "integer", Literal: "1"}, "a.c": {Type: "string", Literal: "x"}, "l": {Type: "array"}, "l[]": {Type: "object"}, "l[].k": {Type: "boolean", Literal: "true"}}, true},
		{"a decimal and a null", `{"n":1.5,"z":null}`, map[string]value{"n": {Type: "number", Literal: "1.5"}, "z": {Type: valNull}}, true},
		// Before: a template standing where a value stands was masked with a control character, which is not allowed in a
		// JSON string, so a body written that way could not be read and no change reached its request.
		{"a template where a value stands", `{"id":{{id}},"s":"a {{b}} c"}`, map[string]value{"id": {Type: valTemplate}, "s": {Type: valTemplate}}, true},
		{"a template that is never closed", `{"id":{{id`, nil, false},
		{"text that is not json", `hello`, nil, false},
		{"an empty text", ``, nil, false},
	}

	for _, c := range cases {
		got, ok := bodyFields(c.text)

		if ok != c.ok {
			t.Errorf("%s: ok = %v, want %v", c.name, ok, c.ok)
			continue
		}
		for path, want := range c.want {
			if got[path] != want {
				t.Errorf("%s: %s = %+v, want %+v", c.name, path, got[path], want)
			}
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: %d fields %+v, want %d", c.name, len(got), got, len(c.want))
		}
	}
}

func TestMaskTemplates_Given_braces_inside_and_outside_strings_Then_only_those_outside_are_masked(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{"a":{{x}}}`, `{"a":"` + templateMark + `"}`},
		{`{"a":"{{x}}"}`, `{"a":"{{x}}"}`},
		{`{"a":"\"{{x}}"}`, `{"a":"\"{{x}}"}`},
		{`{"a":{{x`, `{"a":{{x`},
		{``, ``},
	}

	for _, c := range cases {
		if got := maskTemplates(c.in); got != c.want {
			t.Errorf("maskTemplates(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLiteralFits_Given_text_and_a_type_Then_it_says_whether_the_text_can_be_one(t *testing.T) {
	cases := []struct {
		text, typ string
		want      bool
	}{
		{"5", "integer", true}, {"-5", "integer", true}, {"5.5", "integer", false}, {"many", "integer", false}, {"", "integer", false},
		{"5.5", "number", true}, {"1e3", "number", true}, {"x", "number", false},
		{"true", "boolean", true}, {"false", "boolean", true}, {"yes", "boolean", false}, {"True", "boolean", false},
		{"anything", "string", true}, {"anything", "", true},
		{"{{n}}", "integer", true}, {"{{n}}", "boolean", true},
	}

	for _, c := range cases {
		if got := literalFits(c.text, c.typ); got != c.want {
			t.Errorf("literalFits(%q, %q) = %v, want %v", c.text, c.typ, got, c.want)
		}
	}
}

func TestValueFits_Given_a_written_value_and_a_type_Then_a_template_always_fits_and_a_number_takes_integers(t *testing.T) {
	cases := []struct {
		v    value
		typ  string
		want bool
	}{
		{value{Type: valTemplate}, "integer", true},
		{value{Type: "string"}, "any", true},
		{value{Type: "string"}, "", true},
		{value{Type: "integer"}, "number", true},
		{value{Type: "number"}, "number", true},
		{value{Type: "number"}, "integer", false},
		{value{Type: "string"}, "integer", false},
		{value{Type: valNull}, "string", false},
	}

	for _, c := range cases {
		if got := c.v.fits(c.typ); got != c.want {
			t.Errorf("%+v fits %q = %v, want %v", c.v, c.typ, got, c.want)
		}
	}
}

func TestNormalize_Given_a_json_path_Then_it_is_the_field_path_of_the_description(t *testing.T) {
	cases := []struct{ in, want string }{
		{"$.items[0].price", "items[].price"},
		{"$.items[12]", "items[]"},
		{"$['x-y'].a", "x-y.a"},
		{"$.a['it\\'s'].b", "a.it's.b"},
		{"$.data.token", "data.token"},
		{"$", ""},
		{"$.a['broken", "a"},
		{"$.a[0", "a"},
	}

	for _, c := range cases {
		if got := normalize(c.in); got != c.want {
			t.Errorf("normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTouches_Given_a_read_and_a_changed_field_Then_a_read_under_the_field_is_reached_unless_the_rule_is_exact(t *testing.T) {
	cases := []struct {
		path, field string
		exact, want bool
	}{
		{"a.b", "a.b", true, true},
		{"a.b.c", "a.b", false, true},
		{"a.b.c", "a.b", true, false},
		{"a.b[].c", "a.b", false, true},
		{"a.bc", "a.b", false, false},
		{"a", "a.b", false, false},
	}

	for _, c := range cases {
		if got := touches(c.path, c.field, c.exact); got != c.want {
			t.Errorf("touches(%q, %q, %v) = %v, want %v", c.path, c.field, c.exact, got, c.want)
		}
	}
}
