// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

// Every scheme that signs or encodes a secret sends its header, and neither the secret nor what is derived from it
// (a Basic header, a signed token) reaches the result a person reads.
func TestSend_Auth_Given_a_scheme_that_derives_a_header_from_a_secret_Then_the_server_gets_it_and_the_result_hides_it(t *testing.T) {
	cases := []struct {
		name   string
		typ    string
		params []string
		header string // the header the server must see
		prefix string // what that header starts with
	}{
		{"basic", "basic", []string{"username", "ann", "password", "{{secret.password}}"}, "Authorization", "Basic "},
		{"jwt", "jwt", []string{"secret", "{{secret.password}}", "claims", `{"sub":"ann"}`, "expires_in", "5m"}, "Authorization", "Bearer "},
		{"hawk", "hawk", []string{"id", "dh37fgj492je", "key", "{{secret.password}}"}, "Authorization", "Hawk "},
		{"oauth1", "oauth1", []string{"consumer_key", "ck", "consumer_secret", "{{secret.password}}"}, "Authorization", "OAuth "},
		{"aws signature v4", "aws_sigv4", []string{"access_key_id", "AKIDEXAMPLE", "secret_access_key", "{{secret.password}}", "region", "eu-west-1", "service", "execute-api"}, "Authorization", "AWS4-HMAC-SHA256 "},
		{"http message signature", "httpsig", []string{"key_id", "k1", "secret", "{{secret.password}}"}, "Signature", "sig1="},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			r := f.addRequest("echo", withAuth(get("/echo/auth"), tc.typ, tc.params...))

			res, _ := f.send(f.input(r))

			if res.Status != StatusPassed || res.Record == nil {
				t.Fatalf("status %v diags %v", res.Status, res.Diags)
			}
			if got := f.lastEcho()[tc.header]; !strings.HasPrefix(got, tc.prefix) {
				t.Fatalf("the server saw %s: %q, want it to start with %q", tc.header, got, tc.prefix)
			}
			data, _ := json.Marshal(res)
			if strings.Contains(string(data), secretV) {
				t.Errorf("the secret is in the result: %s", data)
			}
			if sent := f.lastEcho()[tc.header]; strings.Contains(string(data), sent) {
				t.Errorf("the derived header %q is in the result", sent)
			}
		})
	}
}

func TestSend_Auth_Given_a_secret_that_is_not_declared_Then_the_send_fails_before_anything_is_sent(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("echo", withAuth(get("/echo/auth"), "basic", "username", "ann", "password", "{{secret.nope}}"))

	res, _ := f.send(f.input(r))

	if res.Status == StatusPassed || f.hits.Load() != 0 {
		t.Fatalf("status %v hits %d: a request must not go out with a credential that is not there", res.Status, f.hits.Load())
	}
}
