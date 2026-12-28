// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
)

// Before: a failed response arrived as a status chip and a body. Nothing read it, so the reader decoded the JWT, the
// Retry-After header or Go's TLS text by hand. These tests pin what Diagnose may say, and that it says nothing when
// the evidence does not support a claim.

func sentAt() time.Time { return time.Date(2026, 12, 3, 12, 36, 0, 0, time.UTC) }

type h = engine.Header

func failed(status int, header []h, body any) engine.Record {
	return engine.Record{At: sentAt(), Status: status, Header: header, Body: engine.Body{JSON: body}, Request: engine.SentRequest{Method: "POST", URL: "https://api.example.test/orders"}}
}

func noAnswer(err string) engine.Record {
	return engine.Record{At: sentAt(), Request: engine.SentRequest{Method: "GET", URL: "https://legacy.example.test/orders"}, Attempts: []engine.AttemptRecord{{Error: err}}}
}

// fakeJWT is a token with only an exp claim and no signature: obviously not a credential.
func fakeJWT(exp int64) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(fmt.Sprintf(`{"exp":%d}`, exp))) + ".fake"
}

func has(list []string, part string) bool {
	for _, s := range list {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

func TestDiagnose_Given_a_401_When_the_token_is_a_jwt_Then_exp_is_compared_with_the_send_time(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		exp        time.Time
		wantTitle  string
		wantInEvid string
	}{
		{"expired five minutes before", sentAt().Add(-5 * time.Minute), "Your token expired 5 minutes before this was sent", "exp claim is " + sentAt().Add(-5*time.Minute).Local().Format(time.TimeOnly)},
		{"not yet expired", sentAt().Add(time.Hour), "The server did not accept the credentials", "is not expired by its own exp claim"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := failed(401, nil, nil)
			rec.Request.Header = []h{{Name: "authorization", Value: "Bearer " + fakeJWT(tc.exp.Unix())}}

			got := Diagnose(rec, nil)

			if got == nil || got.Kind != DiagAuth {
				t.Fatalf("got %+v, want an auth diagnosis", got)
			}
			if got.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", got.Title, tc.wantTitle)
			}
			if !has(got.Evidence, tc.wantInEvid) {
				t.Errorf("evidence %q lacks %q", got.Evidence, tc.wantInEvid)
			}
		})
	}
}

func TestDiagnose_Given_a_401_When_the_server_describes_the_error_Then_only_what_it_said_is_claimed(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		header    []h
		body      any
		auth      string
		wantTitle string
		wantEvid  []string
	}{
		{
			name:      "www-authenticate says expired",
			header:    []h{{Name: "WWW-Authenticate", Value: `Bearer error="invalid_token", error_description="The access token expired"`}},
			auth:      "Bearer opaque",
			wantTitle: "The server says the token expired",
			wantEvid:  []string{`says "invalid_token": "The access token expired"`},
		},
		{
			name:      "body says expired",
			body:      map[string]any{"message": "Token has expired"},
			auth:      "Bearer opaque",
			wantTitle: "The server says the token expired",
			wantEvid:  []string{`The response body says "Token has expired"`},
		},
		{
			name:      "no explanation at all",
			auth:      "Bearer opaque",
			wantTitle: "The server did not accept the credentials",
			wantEvid:  []string{"The server answered 401"},
		},
		{
			name:      "no credentials were sent",
			wantTitle: "The server did not accept the credentials",
			wantEvid:  []string{"No Authorization header was sent"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := failed(401, tc.header, tc.body)
			if tc.auth != "" {
				rec.Request.Header = []h{{Name: "Authorization", Value: tc.auth}}
			}

			got := Diagnose(rec, nil)

			if got == nil {
				t.Fatal("no diagnosis")
			}
			if got.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", got.Title, tc.wantTitle)
			}
			for _, e := range tc.wantEvid {
				if !has(got.Evidence, e) {
					t.Errorf("evidence %q lacks %q", got.Evidence, e)
				}
			}
			if len(got.Fixes) != 1 || got.Fixes[0].Kind != FixRenewLogin {
				t.Errorf("fixes = %+v, want one fresh-credential offer", got.Fixes)
			}
		})
	}
}

func TestDiagnose_Given_a_masked_token_When_it_is_a_401_Then_no_expiry_is_claimed(t *testing.T) {
	t.Parallel()
	rec := failed(401, nil, nil)
	rec.Request.Header = []h{{Name: "Authorization", Value: "Bearer ••••••"}}

	got := Diagnose(rec, nil)

	if got == nil || strings.Contains(got.Title, "expired") {
		t.Fatalf("got %+v, want a diagnosis that does not claim expiry", got)
	}
}

func TestDiagnose_Given_a_validation_body_When_it_has_a_known_shape_Then_each_field_is_listed_with_its_path(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		status    int
		body      any
		want      []FieldError
		wantShape string
	}{
		{
			name:   "errors list with field and message",
			status: 422,
			body: map[string]any{"errors": []any{
				map[string]any{"field": "items[0].qty", "message": "must be at least 1"},
				map[string]any{"field": "customer_id", "message": "no such customer"},
			}},
			want: []FieldError{
				{Field: "items[0].qty", Message: "must be at least 1", Where: "body", Path: []string{"items", "0", "qty"}},
				{Field: "customer_id", Message: "no such customer", Where: "body", Path: []string{"customer_id"}},
			},
			wantShape: "errors[] with a field and a message",
		},
		{
			name:   "fastapi detail with loc and msg",
			status: 422,
			body: map[string]any{"detail": []any{
				map[string]any{"loc": []any{"body", "items", float64(0), "qty"}, "msg": "Input should be greater than 0", "type": "greater_than"},
				map[string]any{"loc": []any{"query", "page"}, "msg": "Field required", "type": "missing"},
			}},
			want: []FieldError{
				{Field: "items.0.qty", Message: "Input should be greater than 0", Where: "body", Path: []string{"items", "0", "qty"}},
				{Field: "page", Message: "Field required", Where: "query", Path: []string{"page"}},
			},
			wantShape: "detail[] with loc and msg",
		},
		{
			name:   "errors keyed by field with lists of messages",
			status: 422,
			body: map[string]any{"message": "The given data was invalid.", "errors": map[string]any{
				"email": []any{"is invalid", "is taken"},
				"name":  []any{"can't be blank"},
			}},
			want: []FieldError{
				{Field: "email", Message: "is invalid; is taken", Where: "body", Path: []string{"email"}},
				{Field: "name", Message: "can't be blank", Where: "body", Path: []string{"name"}},
			},
			wantShape: "errors with a list of messages per field",
		},
		{
			name:   "json pointer names, as json:api writes them",
			status: 400,
			body: map[string]any{"errors": []any{
				map[string]any{"source": map[string]any{"pointer": "/data/attributes/na~1me"}, "detail": "is required"},
			}},
			want:      []FieldError{{Field: "/data/attributes/na~1me", Message: "is required", Where: "body", Path: []string{"data", "attributes", "na/me"}}},
			wantShape: "errors[] with a field and a message",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Diagnose(failed(tc.status, nil, tc.body), nil)

			if got == nil || got.Kind != DiagValidation {
				t.Fatalf("got %+v, want a validation diagnosis", got)
			}
			if len(got.Fields) != len(tc.want) {
				t.Fatalf("fields = %+v, want %d", got.Fields, len(tc.want))
			}
			for i, w := range tc.want {
				g := got.Fields[i]
				if g.Field != w.Field || g.Message != w.Message || g.Where != w.Where || strings.Join(g.Path, "/") != strings.Join(w.Path, "/") {
					t.Errorf("field %d = %+v, want %+v", i, g, w)
				}
			}
			if !has(got.Evidence, tc.wantShape) {
				t.Errorf("evidence %q lacks the shape %q", got.Evidence, tc.wantShape)
			}
			if want := fmt.Sprintf("The server rejected %d field", len(tc.want)); !strings.HasPrefix(got.Title, want) {
				t.Errorf("title = %q, want it to start %q", got.Title, want)
			}
		})
	}
}

func TestDiagnose_Given_a_number_outside_the_bound_the_server_states_When_validation_fails_Then_a_set_value_fix_is_offered(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		sent    any
		field   map[string]any
		wantFix string // "" for none
	}{
		{"message states a minimum", map[string]any{"items": []any{map[string]any{"qty": float64(0)}}}, map[string]any{"field": "items[0].qty", "message": "must be at least 1"}, "1"},
		{"message states a maximum", map[string]any{"items": []any{map[string]any{"qty": float64(500)}}}, map[string]any{"field": "items[0].qty", "message": "must be at most 100"}, "100"},
		{"number is already inside the bound", map[string]any{"items": []any{map[string]any{"qty": float64(3)}}}, map[string]any{"field": "items[0].qty", "message": "must be at least 1"}, ""},
		{"value is a string, not a number", map[string]any{"items": []any{map[string]any{"qty": "zero"}}}, map[string]any{"field": "items[0].qty", "message": "must be at least 1"}, ""},
		{"message states no bound", map[string]any{"items": []any{map[string]any{"qty": float64(0)}}}, map[string]any{"field": "items[0].qty", "message": "is not allowed"}, ""},
		{"strict bound is not guessed at", map[string]any{"items": []any{map[string]any{"qty": float64(0)}}}, map[string]any{"field": "items[0].qty", "message": "must be greater than 0"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := failed(422, nil, map[string]any{"errors": []any{tc.field}})
			rec.Request.Body = &engine.Body{JSON: tc.sent}

			got := Diagnose(rec, nil)

			if got == nil || len(got.Fields) != 1 {
				t.Fatalf("got %+v", got)
			}
			fix := got.Fields[0].Fix
			if tc.wantFix == "" {
				if fix != nil {
					t.Errorf("fix = %+v, want none", fix)
				}
				return
			}
			if fix == nil || fix.Kind != FixSetValue || fix.Value != tc.wantFix {
				t.Errorf("fix = %+v, want set-value %s", fix, tc.wantFix)
			}
			// Before: the button said "Set to 1" and did not say it sends the request again.
			if want := "Set to " + tc.wantFix + " and send"; fix.Label != want {
				t.Errorf("label = %q, want %q", fix.Label, want)
			}
		})
	}
}

func TestDiagnose_Given_pydantic_bounds_When_the_value_is_outside_Then_its_own_bound_is_used(t *testing.T) {
	t.Parallel()
	rec := failed(422, nil, map[string]any{"detail": []any{
		map[string]any{"loc": []any{"body", "qty"}, "msg": "Input should be greater than or equal to 2", "type": "greater_than_equal", "ctx": map[string]any{"ge": float64(2)}},
	}})
	rec.Request.Body = &engine.Body{JSON: map[string]any{"qty": float64(1)}}

	got := Diagnose(rec, nil)

	if got == nil || got.Fields[0].Fix == nil || got.Fields[0].Fix.Value != "2" {
		t.Fatalf("got %+v, want a fix to 2", got)
	}
}

func TestDiagnose_Given_a_429_When_Retry_After_is_given_Then_the_wait_is_read_in_both_forms(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		header   []h
		wantAt   string // "" for no wait known
		wantFix  bool
		wantEvid string
	}{
		{"seconds", []h{{Name: "Retry-After", Value: "6"}}, "2026-12-03T12:36:06Z", true, "Retry-After: 6 means"},
		{"http date, measured from the server's own clock", []h{
			{Name: "Date", Value: "Thu, 03 Dec 2026 12:30:00 GMT"},
			{Name: "Retry-After", Value: "Thu, 03 Dec 2026 12:30:10 GMT"},
		}, "2026-12-03T12:36:10Z", true, "Retry-After: Thu, 03 Dec 2026 12:30:10 GMT means"},
		{"http date with no date header, measured from the send", []h{{Name: "Retry-After", Value: "Thu, 03 Dec 2026 12:36:30 GMT"}}, "2026-12-03T12:36:30Z", true, "means you can send again"},
		{"a date already past waits no time", []h{{Name: "Retry-After", Value: "Thu, 03 Dec 2026 12:00:00 GMT"}}, "2026-12-03T12:36:00Z", true, "means you can send again"},
		{"more than the cap is not waited for", []h{{Name: "Retry-After", Value: "3600"}}, "2026-12-03T13:36:00Z", false, "too long to wait here"},
		{"no header", nil, "", false, "no usable Retry-After"},
		{"unreadable header", []h{{Name: "Retry-After", Value: "soon"}}, "", false, "no usable Retry-After"},
		{"negative seconds", []h{{Name: "Retry-After", Value: "-4"}}, "", false, "no usable Retry-After"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Diagnose(failed(429, tc.header, map[string]any{"error": "rate_limited"}), nil)

			if got == nil || got.Kind != DiagRateLimit || got.Tone != "warn" {
				t.Fatalf("got %+v, want a rate-limit diagnosis", got)
			}
			if got.RetryAt != tc.wantAt {
				t.Errorf("retryAt = %q, want %q", got.RetryAt, tc.wantAt)
			}
			if (len(got.Fixes) == 1 && got.Fixes[0].Kind == FixRetryAt) != tc.wantFix {
				t.Errorf("fixes = %+v, want retry offer = %v", got.Fixes, tc.wantFix)
			}
			if !has(got.Evidence, tc.wantEvid) {
				t.Errorf("evidence %q lacks %q", got.Evidence, tc.wantEvid)
			}
		})
	}
}

func TestDiagnose_Given_a_415_When_the_server_names_a_type_Then_the_header_fix_uses_what_it_named(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		ct        string
		body      engine.Body
		respHdr   []h
		respBody  any
		wantFix   string // "" for none
		wantTitle string
	}{
		{"message names one type", "text/plain", engine.Body{JSON: map[string]any{"a": 1}}, nil, map[string]any{"message": "Content-Type must be application/json"}, "application/json", `The server does not accept "text/plain" bodies`},
		{"accept-post names the types", "text/plain; charset=utf-8", engine.Body{}, []h{{Name: "Accept-Post", Value: "application/xml"}}, nil, "application/xml", `The server does not accept "text/plain" bodies`},
		{"two types named: no choice is made", "text/plain", engine.Body{}, nil, map[string]any{"message": "use application/json or application/xml"}, "", `The server does not accept "text/plain" bodies`},
		{"server named nothing but the body is json", "text/plain", engine.Body{Text: `{"a":1}`}, nil, nil, "application/json", `The server does not accept "text/plain" bodies`},
		{"server named nothing, body is not json", "text/plain", engine.Body{Text: "hello"}, nil, nil, "", `The server does not accept "text/plain" bodies`},
		{"no content type sent", "", engine.Body{}, nil, map[string]any{"message": "send application/json"}, "application/json", "The server does not accept this body as sent"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := failed(415, tc.respHdr, tc.respBody)
			rec.Request.Body = &tc.body
			if tc.ct != "" {
				rec.Request.Header = []h{{Name: "content-type", Value: tc.ct}}
			}

			got := Diagnose(rec, nil)

			if got == nil || got.Kind != DiagMediaType {
				t.Fatalf("got %+v, want a media-type diagnosis", got)
			}
			if got.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", got.Title, tc.wantTitle)
			}
			switch {
			case tc.wantFix == "" && len(got.Fixes) != 0:
				t.Errorf("fixes = %+v, want none", got.Fixes)
			case tc.wantFix != "" && (len(got.Fixes) != 1 || got.Fixes[0].Kind != FixSetHeader || got.Fixes[0].Name != "Content-Type" || got.Fixes[0].Value != tc.wantFix):
				t.Errorf("fixes = %+v, want Content-Type %s", got.Fixes, tc.wantFix)
			}
		})
	}
}

func TestDiagnose_Given_a_guess_When_the_server_named_nothing_Then_the_words_say_looks_like(t *testing.T) {
	t.Parallel()
	rec := failed(415, nil, nil)
	rec.Request.Header = []h{{Name: "Content-Type", Value: "text/plain"}}
	rec.Request.Body = &engine.Body{Text: `{"a":1}`}

	got := Diagnose(rec, nil)

	if got == nil || !strings.Contains(got.Sub, "Looks like") {
		t.Fatalf("got %+v, want an inference worded as one", got)
	}
}

func TestDiagnose_Given_a_certificate_error_When_Go_says_it_is_outside_its_dates_Then_the_date_comes_from_the_error(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		err       string
		wantTitle string
		wantEvid  []string
	}{
		{
			name:      "expired",
			err:       "tls: failed to verify certificate: x509: certificate has expired or is not yet valid: current time 2026-12-03T12:36:00Z is after 2026-11-30T23:59:59Z",
			wantTitle: "The server's certificate has expired",
			wantEvid:  []string{"legacy.example.test presented a certificate that expired on 2026-11-30, 2 days before this send"},
		},
		{
			name:      "not valid yet",
			err:       "tls: failed to verify certificate: x509: certificate has expired or is not yet valid: current time 2026-12-03T12:36:00Z is before 2026-12-05T00:00:00Z",
			wantTitle: "The server's certificate is not valid yet",
			wantEvid:  []string{"starts on 2026-12-05", "this computer's clock is behind"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Diagnose(noAnswer(tc.err), nil)

			if got == nil || got.Kind != DiagTLS {
				t.Fatalf("got %+v, want a tls diagnosis", got)
			}
			if got.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", got.Title, tc.wantTitle)
			}
			for _, e := range tc.wantEvid {
				if !has(got.Evidence, e) {
					t.Errorf("evidence %q lacks %q", got.Evidence, e)
				}
			}
			if len(got.Fixes) != 0 {
				t.Errorf("fixes = %+v, want none: skipping verification is never offered", got.Fixes)
			}
		})
	}
}

func TestDiagnose_Given_a_send_that_timed_out_Then_the_limit_comes_from_the_diagnostic_or_the_attempt(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		diags    diag.List
		err      string
		wantRaw  string
		wantNone bool
	}{
		{"by diagnostic code", diag.List{diag.New(diag.CodeHTTPTimeout, diag.Location{}, map[string]string{"timeout": "30s"})}, "", "60s", false},
		{"by the attempt's error", nil, "timed out after 1m0s", "120s", false},
		{"two minutes goes to five", nil, "timed out after 2m0s", "300s", false},
		{"nothing longer to offer", nil, "timed out after 10m0s", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := noAnswer(tc.err)
			if tc.err == "" {
				rec.Attempts = nil
			}

			got := Diagnose(rec, tc.diags)

			if got == nil || got.Kind != DiagTimeout {
				t.Fatalf("got %+v, want a timeout diagnosis", got)
			}
			if tc.wantNone {
				if len(got.Fixes) != 0 {
					t.Errorf("fixes = %+v, want none", got.Fixes)
				}
				return
			}
			if len(got.Fixes) != 1 || got.Fixes[0].Kind != FixSetTimeout || got.Fixes[0].Value != tc.wantRaw {
				t.Errorf("fixes = %+v, want set-timeout %s", got.Fixes, tc.wantRaw)
			}
		})
	}
}

func TestDiagnose_Given_a_timeout_Then_it_claims_nothing_about_where_the_time_went(t *testing.T) {
	t.Parallel()
	// The record of a send that got no answer holds no phase timings, so "connected, then silence" cannot be said.
	rec := noAnswer("timed out after 30s")
	rec.Attempts = append(rec.Attempts, engine.AttemptRecord{Error: "timed out after 30s"})

	got := Diagnose(rec, nil)

	all := strings.ToLower(got.Title + got.Sub + strings.Join(got.Evidence, " "))
	for _, claim := range []string{"connected", "accepted the request", "is up", "reachable."} {
		if strings.Contains(all, claim) {
			t.Errorf("the diagnosis claims %q: %s", claim, all)
		}
	}
	if !has(got.Evidence, "tried 2 times") {
		t.Errorf("evidence %q lacks the attempts", got.Evidence)
	}
}

func TestDiagnose_Given_a_failure_it_does_not_recognise_Then_there_is_no_diagnosis(t *testing.T) {
	t.Parallel()

	async := failed(401, nil, nil)
	async.Kind = engine.KindAsync
	cases := []struct {
		name string
		rec  engine.Record
	}{
		{"a server error", failed(500, nil, map[string]any{"error": "boom"})},
		{"not found", failed(404, nil, nil)},
		{"422 with a body of no known shape", failed(422, nil, map[string]any{"error": "validation_failed"})},
		{"400 with no fields", failed(400, nil, "bad request")},
		{"422 whose errors are not about fields", failed(422, nil, map[string]any{"errors": []any{"boom", float64(3)}})},
		{"an untrusted certificate", noAnswer("tls: failed to verify certificate: x509: certificate signed by unknown authority")},
		{"no answer, no error text", noAnswer("")},
		{"an async record", async},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Diagnose(tc.rec, nil)

			if got != nil {
				t.Errorf("got %+v, want none: the window shows the response as it always did", got)
			}
		})
	}
}

func TestDiagnose_Given_any_diagnosis_Then_lists_are_never_null_and_the_reason_starts_with_the_title(t *testing.T) {
	t.Parallel()
	// A null list reaches the window as null, and a card reading .length of it throws.
	got := Diagnose(failed(401, nil, nil), nil)

	if got.Fields == nil || got.Evidence == nil || got.Fixes == nil {
		t.Errorf("nil list in %+v", got)
	}
	if len(got.Reason) == 0 || got.Reason[0] != got.Title {
		t.Errorf("reason = %q, want the title first", got.Reason)
	}
}

func TestDiagnose_Given_a_response_that_arrived_between_two_seconds_When_it_says_wait_Then_the_time_is_rounded_up(t *testing.T) {
	t.Parallel()
	// Before: the time was cut to the second, so a retry could go out up to a second before the server was ready.
	rec := failed(429, []h{{Name: "Retry-After", Value: "6"}}, nil)
	rec.At = sentAt().Add(400 * time.Millisecond)

	got := Diagnose(rec, nil)

	if got.RetryAt != "2026-12-03T12:36:07Z" {
		t.Errorf("retryAt = %q, want the next whole second after 12:36:06.4", got.RetryAt)
	}
}

// Before: a refused connection or an unknown host got no diagnosis, only Go's "dial tcp … connection refused".
func TestDiagnose_Given_a_refused_connection_When_diagnosed_Then_it_names_the_address_and_the_base_url(t *testing.T) {
	rec := noAnswer("dial tcp 127.0.0.1:8080: connect: connection refused")
	rec.Request.URL = "http://localhost:8080/orders"

	d := Diagnose(rec, nil)

	if d == nil || d.Kind != DiagRefused || !strings.Contains(d.Title, "localhost:8080") || !has(d.Evidence, "base URL") {
		t.Fatalf("diagnosis %+v", d)
	}
}

func TestDiagnose_Given_an_unknown_host_When_diagnosed_Then_it_says_the_name_was_not_found(t *testing.T) {
	rec := noAnswer("dial tcp: lookup api.exampel.test: no such host")
	rec.Request.URL = "https://api.exampel.test/orders"

	d := Diagnose(rec, nil)

	if d == nil || d.Kind != DiagDNS || !strings.Contains(d.Title, "api.exampel.test") || !has(d.Evidence, "base URL") {
		t.Fatalf("diagnosis %+v", d)
	}
}

func TestPlainError_Given_common_failures_When_worded_Then_no_go_text_is_left(t *testing.T) {
	cases := map[string]string{
		"listen tcp 127.0.0.1:8080: bind: address already in use": "already in use",
		"dial tcp 10.0.0.1:80: connect: connection refused":       "refused",
		"dial tcp: lookup nope.test: no such host":                "host name could not be found",
		"read tcp 1.2.3.4:5: i/o timeout":                         "did not answer in time",
		"open /etc/secret: permission denied":                     "Permission was denied",
		"open /tmp/missing.yaml: no such file or directory":       "not found",
	}
	for raw, want := range cases {
		got, ok := plainError(fmt.Errorf("%s", raw))

		if !ok || !strings.Contains(got, want) || strings.Contains(got, "tcp") {
			t.Errorf("%q -> %q (%v), want a sentence with %q", raw, got, ok, want)
		}
	}
	if _, ok := plainError(fmt.Errorf("something else broke")); ok {
		t.Error("an error nothing recognises must be left as it is")
	}
}

// Before: the code came first ("FLW-WRITE-005: …"), so the sentence started with a string nobody reads.
func TestErrorText_Given_a_diagnostic_When_rendered_Then_the_sentence_comes_first_and_the_code_last(t *testing.T) {
	err := diag.List{diag.New(diag.CodeImportExists, diag.Location{}, map[string]string{"count": "1", "files": "a.req.yaml"})}.Err()

	got := ErrorText(err)

	if strings.HasPrefix(got, "FLW-") || !strings.HasSuffix(got, "[FLW-IMPORT-003]") {
		t.Fatalf("text %q", got)
	}
}

func TestErrorText_Given_an_address_in_use_When_rendered_Then_it_is_a_plain_sentence(t *testing.T) {
	got := ErrorText(fmt.Errorf("start: %w", fmt.Errorf("listen tcp 127.0.0.1:8080: bind: address already in use")))

	if strings.Contains(got, "listen tcp") || !strings.Contains(got, "already in use") {
		t.Fatalf("text %q", got)
	}
}
