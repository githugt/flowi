// SPDX-License-Identifier: Apache-2.0

package authx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNew_Given_a_scheme_without_a_parameter_it_needs_Then_the_error_names_the_scheme_and_the_parameter(t *testing.T) {
	cases := []struct {
		name string
		auth []string // type, then key/value pairs
		want string
	}{
		{"sigv4 without a region", []string{"aws_sigv4", "access_key_id", "AKIDEXAMPLE", "secret_access_key", "sk-1234567", "service", "s3"}, "region"},
		{"digest without a password", []string{"digest", "username", "u"}, "password"},
		{"oauth1 without a consumer secret", []string{"oauth1", "consumer_key", "ck"}, "consumer_secret"},
		{"hawk without a key", []string{"hawk", "id", "abc"}, "key"},
		{"ntlm without a user", []string{"ntlm", "password", "pw-1234567"}, "username"},
		{"dpop without a private key", []string{"dpop"}, "private_key"},
		{"http signature without a key id", []string{"httpsig", "secret", "sk-1234567"}, "key_id"},
		{"jwt hmac without a secret", []string{"jwt"}, "secret"},
		{"jwt rsa without a private key", []string{"jwt", "algorithm", "RS256"}, "private_key"},
		{"oauth2 client credentials without a client secret", []string{"oauth2", "grant", "client_credentials", "token_url", "http://t", "client_id", "c"}, "client_secret"},
		{"oauth2 password grant without a user", []string{"oauth2", "grant", "password", "token_url", "http://t", "client_id", "c"}, "username"},
		{"oauth2 refresh grant without a refresh token", []string{"oauth2", "grant", "refresh_token", "token_url", "http://t", "client_id", "c"}, "refresh_token"},
		{"oauth2 without a token url", []string{"oauth2", "client_id", "c", "client_secret", "sk-1234567"}, "token_url"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := auth(tc.auth[0], tc.auth[1:]...)

			_, err := New(a, Env{})

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error that names %q", err, tc.want)
			}
		})
	}
}

func TestNew_Given_a_credential_that_cannot_be_used_Then_the_error_never_contains_the_secret(t *testing.T) {
	const secret = "sk-1234567"
	cases := map[string][]string{
		"jwt with a private key that is not PEM":            {"jwt", "algorithm", "RS256", "private_key", secret},
		"jwt with claims that are not an object":            {"jwt", "secret", secret, "claims", `["` + secret + `"]`},
		"jwt with an expiry that is negative":               {"jwt", "secret", secret, "expires_in", "-5m"},
		"dpop with a private key that is not PEM":           {"dpop", "private_key", secret},
		"http signature with a private key that is not PEM": {"httpsig", "key_id", "k", "algorithm", "rsa-v1_5-sha256", "private_key", secret},
		"a parameter the scheme does not have":              {"hawk", "id", "a", "key", secret, "colour", "red"},
	}
	for name, spec := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := New(auth(spec[0], spec[1:]...), Env{})

			if err == nil {
				t.Fatal("expected an error")
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("the error shows the secret: %v", err)
			}
		})
	}
}

func TestOAuth2_Given_a_refresh_token_the_server_no_longer_accepts_Then_a_fresh_grant_is_asked_for(t *testing.T) {
	var grants []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		grant := r.Form.Get("grant_type")
		grants = append(grants, grant)
		if grant == "refresh_token" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok-" + string(rune('0'+len(grants))), "refresh_token": "r-old", "expires_in": 60})
	}))
	defer srv.Close()
	now := time.Unix(0, 0)
	env := Env{Now: func() time.Time { return now }, Tokens: NewTokenCache()}
	a := auth("oauth2", "token_url", srv.URL, "client_id", "c", "client_secret", "sk-1234567")
	mustApply(t, a, env, request("GET", "http://api/"))
	now = now.Add(2 * time.Minute)
	r := request("GET", "http://api/")

	mustApply(t, a, env, r)

	if got := strings.Join(grants, ","); got != "client_credentials,refresh_token,client_credentials" {
		t.Errorf("grants %s", got)
	}
	if r.Header.Get("Authorization") != "Bearer tok-3" {
		t.Errorf("authorization %q", r.Header.Get("Authorization"))
	}
}

func TestOAuth2_Given_a_token_endpoint_that_answers_badly_or_not_at_all_Then_the_request_is_not_signed_and_the_secret_is_not_shown(t *testing.T) {
	const secret = "sk-1234567"
	var asked atomic.Int32
	answers := map[string]http.HandlerFunc{
		"200 with no token": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"token_type":"bearer"}`)) },
		"200 with a web page": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html>maintenance ` + secret + `</html>`))
		},
		"500 with the secret": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":"server_error","error_description":"`+secret+`"}`, 500)
		},
		"a server that hangs up": func(_ http.ResponseWriter, _ *http.Request) { panic(http.ErrAbortHandler) },
	}
	for name, h := range answers {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked.Add(1); h(w, r) }))
			defer srv.Close()
			env := Env{Tokens: NewTokenCache()}
			s, err := New(auth("oauth2", "token_url", srv.URL, "client_id", "c", "client_secret", secret), env)
			if err != nil {
				t.Fatal(err)
			}
			r := request("GET", "http://api/")

			_, err = s.Apply(context.Background(), r)

			if err == nil {
				t.Fatal("a token endpoint that gave no token must fail the request")
			}
			if strings.Contains(err.Error(), secret) || r.Header.Get("Authorization") != "" {
				t.Fatalf("error %q, authorization %q", err, r.Header.Get("Authorization"))
			}
			before := asked.Load()
			_, _ = s.Apply(context.Background(), request("GET", "http://api/"))
			if asked.Load() != before+1 {
				t.Errorf("a failed token was cached: the endpoint was asked %d times for the second request", asked.Load()-before)
			}
		})
	}
}

func TestOAuth2_Given_the_endpoint_cannot_be_reached_or_the_run_is_cancelled_Then_it_fails_with_the_cause_and_not_the_secret(t *testing.T) {
	const secret = "sk-1234567"
	closed := httptest.NewServer(http.NotFoundHandler())
	url := closed.URL
	closed.Close()
	s, _ := New(auth("oauth2", "token_url", url, "client_id", "c", "client_secret", secret), Env{})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	_, unreachable := s.Apply(context.Background(), request("GET", "http://api/"))
	_, stopped := s.Apply(cancelled, request("GET", "http://api/"))

	for name, err := range map[string]error{"unreachable": unreachable, "cancelled": stopped} {
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
