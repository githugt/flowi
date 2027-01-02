// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

func TestPreviewSend_should_resolve_variables_without_sending(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("p", model.RequestVersion{Method: "POST", URL: "{{env.base_url}}/login",
		Headers: []model.KeyValue{{Key: "X-Id", Value: "{{email}}"}},
		Body:    model.Body{JSON: `{"email":"{{email}}"}`}})
	in := f.input(r)
	in.With = map[string]string{"email": "a@example.com"}

	got := PreviewSend(f.deps(), in, false)

	if got.Diags.HasErrors() || f.hits.Load() != 0 {
		t.Fatalf("diags %v hits %d", got.Diags, f.hits.Load())
	}
	m := got.Masked
	if m.Method != "POST" || !strings.HasSuffix(m.URL, "/login") || strings.Contains(m.URL, "{{") || m.Body != `{"email":"a@example.com"}` || m.BodyKind != "text" {
		t.Fatalf("preview %+v", m)
	}
	if len(m.Headers) == 0 || m.Headers[0].Name != "X-Id" || m.Headers[0].Value != "a@example.com" {
		t.Fatalf("headers %+v", m.Headers)
	}
	if got.Real != nil {
		t.Fatalf("real request returned without being asked: %+v", got.Real)
	}
}

func TestPreviewSend_Given_unknown_variable_or_generator_Then_kept_verbatim_without_error(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("p", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/{{nope}}/{{$no-such-fn}}",
		Query: []model.KeyValue{{Key: "q", Value: "{{missing.name}}"}}})

	got := PreviewSend(f.deps(), f.input(r), false)

	if got.Diags.HasErrors() {
		t.Fatalf("diags %v", got.Diags)
	}
	if !strings.Contains(got.Masked.URL, "{{nope}}") || !strings.Contains(got.Masked.URL, "{{$no-such-fn}}") {
		t.Fatalf("url %q", got.Masked.URL)
	}
}

func TestPreviewSend_should_mask_secrets_unless_real_values_are_requested(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("p", model.RequestVersion{Method: "POST", URL: "{{env.base_url}}/login",
		Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.password}}"}}})

	masked := PreviewSend(f.deps(), f.input(r), false)
	withSecrets := PreviewSend(f.deps(), f.input(r), true)

	for _, h := range masked.Masked.Headers {
		if strings.Contains(h.Value, secretV) {
			t.Fatalf("secret in masked preview: %+v", masked.Masked.Headers)
		}
	}
	if withSecrets.Real == nil || withSecrets.Real.Headers[0].Value != "Bearer "+secretV {
		t.Fatalf("real %+v", withSecrets.Real)
	}
	if got := withSecrets.Masked.Headers[0].Value; !strings.Contains(got, vault.Mask) {
		t.Fatalf("masked form of the real preview %q", got)
	}
}

func TestPreviewSend_should_describe_form_multipart_and_file_bodies(t *testing.T) {
	f := newFixture(t)
	form := f.addRequest("form", model.RequestVersion{Method: "POST", URL: "http://x", Body: model.Body{Form: []model.KeyValue{{Key: "a", Value: "1"}}}})
	multi := f.addRequest("multi", model.RequestVersion{Method: "POST", URL: "http://x", Body: model.Body{Multipart: []model.Field{{Key: "n", Value: "v"}}}})

	pf := PreviewSend(f.deps(), f.input(form), false).Masked
	pm := PreviewSend(f.deps(), f.input(multi), false).Masked

	if pf.BodyKind != "form" || pf.Body != "a=1" {
		t.Fatalf("form %+v", pf)
	}
	if pm.BodyKind != "multipart" || len(pm.Parts) != 1 || pm.Parts[0].Name != "n" || pm.Parts[0].Value != "v" {
		t.Fatalf("multipart %+v", pm)
	}
}

func TestPreviewSend_should_show_the_default_headers_and_the_clients_user_agent(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("p", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/x"})
	d := f.deps()
	d.UserAgent = "Flowi-UI/9"

	got := PreviewSend(d, f.input(r), false)

	seen := map[string]string{}
	for _, h := range got.Masked.Headers {
		seen[h.Name] = h.Value
	}
	if seen["Accept"] != "*/*" || seen["Cache-Control"] != "no-cache" || seen["User-Agent"] != "Flowi-UI/9" {
		t.Fatalf("headers %+v", got.Masked.Headers)
	}
}

func TestPreviewSend_should_use_request_variables_as_defaults_that_the_environment_overrides(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("p", model.RequestVersion{Method: "GET", URL: "http://x.test/{{var.id}}/{{var.base_url}}/{{id}}",
		Variables: []model.KeyValue{{Key: "id", Value: "7"}, {Key: "base_url", Value: "from-request"}}})

	got := PreviewSend(f.deps(), f.input(r), false)

	envBase := f.srv.URL
	if want := "http://x.test/7/" + envBase + "/7"; got.Masked.URL != want {
		t.Fatalf("url %q, want %q", got.Masked.URL, want)
	}
}

func TestPreviewSend_Given_a_multipart_part_built_from_a_secret_When_previewed_Then_only_the_real_form_carries_it(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("up", model.RequestVersion{Method: "POST", URL: "http://x", Body: model.Body{Multipart: []model.Field{
		{Key: "token", Value: "t={{secret.password}}"},
	}}})

	plain := PreviewSend(f.deps(), f.input(r), false)
	withSecrets := PreviewSend(f.deps(), f.input(r), true)

	if len(plain.Masked.Parts) != 1 || strings.Contains(plain.Masked.Parts[0].Value, secretV) {
		t.Fatalf("a masked-only preview must not read the vault, got %+v", plain.Masked.Parts)
	}
	if got := withSecrets.Masked.Parts[0].Value; got != vault.Mask {
		t.Fatalf("the masked form of the real preview must hide the part, got %q", got)
	}
	if got := withSecrets.Real.Parts[0].Value; got != "t="+secretV {
		t.Fatalf("the real form should carry the value, got %q", got)
	}
}

// Before: a preview left out what the auth block adds, so the cURL of an SSE, WebSocket or HTTP request that needs a
// key was refused by the server it was copied for.
func TestPreviewSend_Given_an_auth_block_When_previewed_Then_the_credential_is_shown_masked_and_in_full_when_asked_for(t *testing.T) {
	// Arrange
	f := newFixture(t)
	header := f.addRequest("header", withAuth(sseVersion("http://localhost:9000/events"), "apikey", "name", "X-Key", "value", "{{secret.password}}"))
	query := f.addRequest("query", withAuth(sseVersion("http://localhost:9000/events"), "apikey", "name", "token", "value", "{{secret.password}}", "in", "query"))
	plain := f.addRequest("plain", withAuth(model.RequestVersion{Method: "GET", URL: "http://localhost:9000/x"}, "apikey", "name", "X-Key", "value", "{{secret.password}}"))

	// Act
	masked := PreviewSend(f.deps(), f.input(header), true)
	inQuery := PreviewSend(f.deps(), f.input(query), true)
	http := PreviewSend(f.deps(), f.input(plain), true)

	// Assert
	headerOf := func(p PreviewRequest, name string) string {
		for _, h := range p.Headers {
			if h.Name == name {
				return h.Value
			}
		}
		return ""
	}
	if got := headerOf(masked.Masked, "X-Key"); got == "" || strings.Contains(got, secretV) {
		t.Errorf("masked SSE header = %q", got)
	}
	if got := headerOf(*masked.Real, "X-Key"); got != secretV {
		t.Errorf("real SSE header = %q, want the key", got)
	}
	if strings.Contains(inQuery.Masked.URL, secretV) || !strings.Contains(inQuery.Masked.URL, "token=") || inQuery.Real.URL != "http://localhost:9000/events?token="+secretV {
		t.Errorf("query: masked %q real %q", inQuery.Masked.URL, inQuery.Real.URL)
	}
	if got := headerOf(*http.Real, "X-Key"); got != secretV {
		t.Errorf("real HTTP header = %q, want the key", got)
	}
}

func TestPreviewSend_Given_an_oauth2_block_When_previewed_Then_nothing_is_fetched_and_no_credential_is_shown(t *testing.T) {
	// Arrange
	f := newFixture(t)
	r := f.addRequest("o", withAuth(model.RequestVersion{Method: "GET", URL: "http://localhost:9000/x"}, "oauth2", "token_url", "http://localhost:1/token"))

	// Act
	got := PreviewSend(f.deps(), f.input(r), true)

	// Assert
	for _, h := range got.Masked.Headers {
		if h.Name == "Authorization" {
			t.Errorf("an Authorization header was invented: %+v", h)
		}
	}
}

func TestPreviewSend_Given_one_unknown_name_in_the_url_Then_the_pieces_still_resolve_the_rest(t *testing.T) {
	// Before: the preview kept the whole URL as written when one name was unknown, so nothing said what the rest would be.
	f := newFixture(t)
	r := f.addRequest("p", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/items/{{nope}}"})

	got := PreviewSend(f.deps(), f.input(r), false)

	if len(got.URL) != 3 || got.URL[0].Text == "" || got.URL[0].Expr != "env.base_url" {
		t.Fatalf("pieces %+v", got.URL)
	}
	last := got.URL[2]
	if last.Expr != "nope" || last.Text != "" || len(last.Undefined) != 1 {
		t.Fatalf("the unknown piece %+v", last)
	}
}

func TestPreviewSend_Given_a_secret_in_the_url_and_a_query_Then_the_pieces_hold_the_mask_and_the_query_follows(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("p", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/x?a=1",
		Query: []model.KeyValue{{Key: "k", Value: "{{secret.password}}"}, {Key: "q", Value: "a b"}, {Key: "off", Value: "z", Disabled: true}}})

	got := PreviewSend(f.deps(), f.input(r), true)

	var text strings.Builder
	for _, p := range got.URL {
		if strings.Contains(p.Text, secretV) {
			t.Fatalf("the secret is in a piece: %+v", p)
		}
		text.WriteString(p.Text)
	}
	if !strings.HasSuffix(text.String(), "/x?a=1&k="+vault.Mask+"&q=a+b") {
		t.Fatalf("pieces read %q", text.String())
	}
	marked := 0
	for _, p := range got.URL {
		if p.Secret {
			marked++
		}
	}
	if marked != 1 {
		t.Fatalf("one piece reads the secret, %d are marked: %+v", marked, got.URL)
	}
}

func TestPreviewSend_Given_a_url_without_placeholders_Then_it_is_one_piece(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("lit", model.RequestVersion{Method: "GET", URL: "http://x"})

	got := PreviewSend(f.deps(), f.input(r), false)

	if len(got.URL) != 1 || got.URL[0].Text != "http://x" || got.URL[0].Expr != "" {
		t.Fatalf("pieces %+v", got.URL)
	}
}

// Before: one secret in a body hid the whole body, so "Request sent" showed six dots for a sign-in.
func TestPreviewSend_Given_a_body_that_reads_a_secret_When_previewed_Then_only_the_secret_parts_are_hidden(t *testing.T) {
	f := newFixture(t)
	json := f.addRequest("json", model.RequestVersion{Method: "POST", URL: "http://x", Body: model.Body{JSON: `{"email":"a@example.com","password":"{{secret.password}}","header":"Basic {{secret.password}}"}`}})
	form := f.addRequest("form", model.RequestVersion{Method: "POST", URL: "http://x", Body: model.Body{Form: []model.KeyValue{{Key: "user", Value: "ada"}, {Key: "pass", Value: "{{secret.password}}"}}}})
	parts := f.addRequest("multi", model.RequestVersion{Method: "POST", URL: "http://x", Body: model.Body{Multipart: []model.Field{{Key: "user", Value: "ada"}, {Key: "pass", Value: "{{secret.password}}"}}}})

	pj := PreviewSend(f.deps(), f.input(json), true)
	pf := PreviewSend(f.deps(), f.input(form), true)
	pm := PreviewSend(f.deps(), f.input(parts), true)

	want := `{"email":"a@example.com","password":"` + vault.Mask + `","header":"Basic ` + vault.Mask + `"}`
	if pj.Masked.Body != want {
		t.Fatalf("json body %q, want %q", pj.Masked.Body, want)
	}
	if pf.Masked.Body != "user=ada&pass="+vault.Mask {
		t.Fatalf("form body %q", pf.Masked.Body)
	}
	if pm.Masked.Parts[0].Value != "ada" || pm.Masked.Parts[1].Value != vault.Mask {
		t.Fatalf("parts %+v", pm.Masked.Parts)
	}
	if !strings.Contains(pj.Real.Body, secretV) {
		t.Fatalf("the real body carries the secret: %q", pj.Real.Body)
	}
}
