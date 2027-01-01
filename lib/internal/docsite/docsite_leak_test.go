// SPDX-License-Identifier: Apache-2.0

package docsite

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// leakInput is a collection whose requests hold typed credentials in places a docs site must not show.
func leakInput(v model.RequestVersion) Input {
	v.Label = "1"
	return Input{Collection: model.Collection{
		Manifest: model.Manifest{Meta: model.Meta{Name: "Shop"}},
		Requests: []model.Request{{Meta: model.Meta{Name: "Create"}, Path: "orders/create", Default: "1", Versions: []model.RequestVersion{v}}},
	}}
}

func TestBuild_Given_a_credential_named_with_underscores_or_other_words_Then_the_page_does_not_show_its_value(t *testing.T) {
	// Before: only names with a dash (api-key) or the word apikey were taken for credentials, so a header or query
	// parameter written api_key, private_key, x-jwt or pwd was published with its typed value.
	tests := []struct {
		name string
		v    model.RequestVersion
	}{
		{"header with an underscore", model.RequestVersion{Method: "GET", URL: "https://x/y", Headers: []model.KeyValue{{Key: "X-Api_Key", Value: "typed-leak"}}}},
		{"header private key", model.RequestVersion{Method: "GET", URL: "https://x/y", Headers: []model.KeyValue{{Key: "private_key", Value: "typed-leak"}}}},
		{"header jwt", model.RequestVersion{Method: "GET", URL: "https://x/y", Headers: []model.KeyValue{{Key: "X-Jwt", Value: "typed-leak"}}}},
		{"query pwd", model.RequestVersion{Method: "GET", URL: "https://x/y", Query: []model.KeyValue{{Key: "pwd", Value: "typed-leak"}}}},
		{"query api_key", model.RequestVersion{Method: "GET", URL: "https://x/y", Query: []model.KeyValue{{Key: "api_key", Value: "typed-leak"}}}},
		{"form field", model.RequestVersion{Method: "POST", URL: "https://x/y", Body: model.Body{Form: []model.KeyValue{{Key: "client_secret", Value: "typed-leak"}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for file, page := range Build(leakInput(tt.v)) {
				if strings.Contains(page, "typed-leak") {
					t.Errorf("%s shows the typed value:\n%s", file, page)
				}
			}
		})
	}
}

func TestBuild_Given_a_credential_typed_in_the_url_or_a_body_with_templates_Then_the_page_does_not_show_it(t *testing.T) {
	// Before: the URL line and a JSON body that is not plain JSON (it has a {{template}} outside a string) were shown
	// exactly as written.
	tests := []struct {
		name string
		v    model.RequestVersion
	}{
		{"query in the url", model.RequestVersion{Method: "GET", URL: "https://x/y?limit=3&api_key=typed-leak"}},
		{"json body with a template", model.RequestVersion{Method: "POST", URL: "https://x/y", Body: model.Body{JSON: `{"password": "typed-leak", "n": {{vars.n}}}`}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for file, page := range Build(leakInput(tt.v)) {
				if strings.Contains(page, "typed-leak") {
					t.Errorf("%s shows the typed value:\n%s", file, page)
				}
			}
		})
	}
}

func TestShownURL_Given_addresses_Then_only_typed_credential_values_are_left_out(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://x/y", "https://x/y"},
		{"https://x/y?limit=3", "https://x/y?limit=3"},
		{"https://x/y?limit=3&api_key=typed-leak", "https://x/y?limit=3&api_key=(redacted)"},
		{"https://x/y?token={{secret.t}}&a=1", "https://x/y?token={{secret.t}}&a=1"},
		{"https://x/y?access%5Ftoken=typed-leak#top", "https://x/y?access%5Ftoken=(redacted)#top"},
		{"https://ada:typed-leak@x/y", "https://ada:(redacted)@x/y"},
		{"https://ada@x/y", "https://ada@x/y"},
		{"{{env.base}}/orders?flag", "{{env.base}}/orders?flag"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := shownURL(tt.in); got != tt.want {
			t.Errorf("shownURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBuild_Given_a_notebook_block_with_a_typed_credential_Then_the_page_does_not_show_it(t *testing.T) {
	in := leakInput(model.RequestVersion{Method: "GET", URL: "https://x/y"})
	in.Notebooks = map[string]string{"login": "# Login\n\n```flowi\nname: login\nrequest: orders/create\nwith:\n  email: ada@example.com\n  password: typed-leak\n  token: \"{{blocks.x.token}}\"\n```\n"}

	pages := Build(in)

	page := pages["notebooks/login.html"]
	if strings.Contains(page, "typed-leak") || !strings.Contains(page, "ada@example.com") || !strings.Contains(page, "{{blocks.x.token}}") {
		t.Errorf("notebook page:\n%s", page)
	}
}

// Before: a text body and a GraphQL query were published exactly as written, password and all.
func TestBuild_Given_a_credential_typed_in_a_text_body_or_a_query_Then_the_page_does_not_show_it(t *testing.T) {
	text := func(s string) model.Body { return model.Body{Text: s} }
	query := func(s string) model.Body { return model.Body{GraphQL: &model.GraphQL{Query: s}} }
	tests := []struct {
		name string
		body model.Body
		kept string // what must still be on the page
	}{
		{"form-like text", text("user=ada&password=typed-leak&n=1"), "user=ada"},
		{"header lines", text("X-Trace: 1\nAuthorization: Bearer typed-leak"), "X-Trace: 1"},
		{"yaml", text("name: ada\nclient_secret: typed-leak"), "name: ada"},
		{"private key and session", text("private_key=typed-leak&session=typed-leak&n=2"), "n=2"},
		{"json as text", text(`{"a": "b", "password": "typed\"-leak"}`), `&#34;a&#34;`},
		{"xml element", text("<user>ada</user><wsse:Password Type=\"x\">typed-leak</wsse:Password>"), "ada"},
		{"xml cdata", text("<token><![CDATA[typed-leak]]></token>"), "token"},
		{"graphql argument", query(`mutation { login(email: "ada@example.com", password: "typed-leak") { id } }`), "ada@example.com"},
		{"graphql block string", query(`mutation { set(apiKey: """typed-leak""") }`), "apiKey"},
		{"graphql default", query(`mutation L($password: String = "typed-leak") { login(password: $password) { id } }`), "login(password: $password)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := allPages(Build(leakInput(model.RequestVersion{Method: "POST", URL: "https://x/y", Body: tt.body})))

			if strings.Contains(page, "leak") || !strings.Contains(page, tt.kept) {
				t.Errorf("want the value left out and %q kept:\n%s", tt.kept, page)
			}
		})
	}
}

// Before: n/a. What names where a value comes from, and what is not a credential, stays as written.
func TestBuild_Given_templates_types_and_ordinary_names_in_a_body_Then_they_are_shown(t *testing.T) {
	tests := []struct {
		name string
		body model.Body
		want string
	}{
		{"template", model.Body{Text: "password={{secret.pw}}"}, "password={{secret.pw}}"},
		{"graphql variable types", model.Body{GraphQL: &model.GraphQL{Query: "query Q($token: String!, $password: String) { a(token: $token) }"}}, "$token: String!, $password: String"},
		{"author", model.Body{Text: "author: ada\n<author>ada</author>"}, "author: ada"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := allPages(Build(leakInput(model.RequestVersion{Method: "POST", URL: "https://x/y", Body: tt.body})))

			if !strings.Contains(page, tt.want) {
				t.Errorf("%q is not shown:\n%s", tt.want, page)
			}
		})
	}
}

func allPages(pages map[string]string) string {
	var all strings.Builder
	for _, page := range pages {
		all.WriteString(page)
	}
	return all.String()
}
