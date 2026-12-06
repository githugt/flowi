// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: the Auth section had one sentence written in the front end ("adds the header X-Key") that never showed what was in the header.
func TestPreviewAuth_Given_an_api_key_When_previewed_Then_the_line_follows_where_the_key_goes(t *testing.T) {
	cases := map[string]struct {
		in   string
		want string
	}{
		"empty is the header": {"", "x-api-key: {{secret.whatever_key}}"},
		"header":              {"header", "x-api-key: {{secret.whatever_key}}"},
		"query":               {"query", "?x-api-key={{secret.whatever_key}}"},
		"cookie":              {"cookie", "Cookie: x-api-key={{secret.whatever_key}}"},
		"other letter case":   {"Query", "?x-api-key={{secret.whatever_key}}"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			params := map[string]string{"name": "x-api-key", "value": "{{secret.whatever_key}}", "in": c.in}

			got := vm.PreviewAuth("scheme:apikey", "", params)

			if !slices.Equal(got.Lines, []string{c.want}) {
				t.Errorf("lines %q, want %q", got.Lines, c.want)
			}
		})
	}
}

func TestPreviewAuth_Given_an_api_key_in_a_place_the_engine_refuses_When_previewed_Then_it_says_so_and_shows_no_line(t *testing.T) {
	// Before: n/a (new): the typo was found at the first send.
	got := vm.PreviewAuth("scheme:apikey", "", map[string]string{"name": "k", "value": "{{secret.k}}", "in": "body"})

	if len(got.Lines) != 0 || !strings.Contains(got.Note, "header, query, cookie") {
		t.Errorf("preview %+v", got)
	}
}

// Before: n/a (new): a preview must never show a credential that was typed in.
func TestPreviewAuth_Given_credentials_typed_as_text_When_previewed_Then_they_are_hidden_and_templates_stay(t *testing.T) {
	typed := vm.PreviewAuth("scheme:apikey", "", map[string]string{"name": "k", "value": "sk-live-123"})
	mixed := vm.PreviewAuth("scheme:apikey", "", map[string]string{"name": "k", "value": "pre-{{secret.a}}-post"})
	bearer := vm.PreviewAuth("bearer", "abc.def", nil)
	basic := vm.PreviewAuth("scheme:basic", "", map[string]string{"username": "ada", "password": "hunter2"})

	all := strings.Join(slices.Concat(typed.Lines, mixed.Lines, bearer.Lines, basic.Lines), "\n")

	if strings.Contains(all, "sk-live-123") || strings.Contains(all, "pre-") || strings.Contains(all, "post") || strings.Contains(all, "abc.def") || strings.Contains(all, "hunter2") {
		t.Fatalf("a credential shows: %s", all)
	}
	if !slices.Equal(mixed.Lines, []string{"k: •••{{secret.a}}•••"}) || basic.Lines[0] != "Authorization: Basic base64(ada:•••)" {
		t.Errorf("mixed %q basic %q", mixed.Lines, basic.Lines)
	}
}

func TestPreviewAuth_Given_each_scheme_When_previewed_Then_it_shows_the_engines_header_and_defaults(t *testing.T) {
	// Before: n/a (new): examples for every scheme, from the engine's own defaults.
	cases := []struct {
		name, kind, value string
		params            map[string]string
		lines             []string
		note              string
	}{
		{"bearer", "bearer", "{{secret.token}}", nil, []string{"Authorization: Bearer {{secret.token}}"}, ""},
		{"header", "other", "Token {{secret.t}}", nil, []string{"Authorization: •••{{secret.t}}"}, ""},
		{"oauth2 defaults", "scheme:oauth2", "", map[string]string{"token_url": "https://id.test/token"}, []string{"Authorization: Bearer <access token>"}, "client_credentials grant from https://id.test/token"},
		{"oauth2 prefix", "scheme:oauth2", "", map[string]string{"prefix": "Token"}, []string{"Authorization: Token <access token>"}, ""},
		{"jwt", "scheme:jwt", "", nil, []string{"Authorization: Bearer <JWT signed with HS256>"}, ""},
		{"jwt custom header", "scheme:jwt", "", map[string]string{"header": "X-Token", "algorithm": "rs256"}, []string{"X-Token: <JWT signed with RS256>"}, ""},
		{"digest", "scheme:digest", "", map[string]string{"username": "ada"}, []string{`Authorization: Digest username="ada", realm=<from the server>, nonce=<from the server>, response=<hash>`}, "401"},
		{"oauth1", "scheme:oauth1", "", map[string]string{"consumer_key": "ck"}, []string{`Authorization: OAuth oauth_consumer_key="ck", oauth_signature_method="HMAC-SHA1", oauth_nonce=<random>, oauth_timestamp=<now>, oauth_signature=<signature>`}, ""},
		{"hawk", "scheme:hawk", "", map[string]string{"id": "abc"}, []string{`Authorization: Hawk id="abc", ts=<now>, nonce=<random>, mac=<signature>`}, ""},
		{"mtls adds no line", "scheme:mtls", "", nil, nil, "client certificate"},
		{"ntlm", "scheme:ntlm", "", map[string]string{"username": "ada"}, []string{"Authorization: NTLM <negotiate message>", "Authorization: NTLM <answer to the server's challenge>"}, "round trips"},
		{"httpsig", "scheme:httpsig", "", map[string]string{"key_id": "k1"}, []string{`Signature-Input: sig1=("@method" "@authority" "@path");created=<now>;keyid="k1"`, "Signature: sig1=:<signature>:"}, ""},
		{"dpop", "scheme:dpop", "", map[string]string{"access_token": "{{secret.at}}"}, []string{"DPoP: <proof signed with ES256, tied to this method and URL>", "Authorization: DPoP {{secret.at}}"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := vm.PreviewAuth(c.kind, c.value, c.params)

			if !slices.Equal(got.Lines, c.lines) || !strings.Contains(got.Note, c.note) {
				t.Errorf("lines %q note %q", got.Lines, got.Note)
			}
		})
	}
}

func TestPreviewAuth_Given_sigv4_with_a_session_token_When_previewed_Then_the_signing_headers_are_listed(t *testing.T) {
	// Before: n/a (new).
	params := map[string]string{"access_key_id": "{{secret.id}}", "region": "eu-west-1", "service": "s3", "session_token": "{{secret.tok}}"}

	got := vm.PreviewAuth("scheme:aws_sigv4", "", params)

	if len(got.Lines) != 4 || !strings.HasPrefix(got.Lines[0], "Authorization: AWS4-HMAC-SHA256 Credential={{secret.id}}/<date>/eu-west-1/s3/") || got.Lines[3] != "X-Amz-Security-Token: {{secret.tok}}" {
		t.Errorf("lines %q", got.Lines)
	}
}

func TestPreviewAuth_Given_no_kind_or_an_unknown_scheme_When_previewed_Then_it_is_empty(t *testing.T) {
	// Before: n/a (new).
	for _, kind := range []string{"none", "use", "scheme:kerberos", ""} {
		if got := vm.PreviewAuth(kind, "", nil); len(got.Lines) != 0 || got.Note != "" {
			t.Errorf("%q: %+v", kind, got)
		}
	}
}
