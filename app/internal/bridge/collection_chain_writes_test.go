// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

func signInRequest(name, path, method, url string) model.Request {
	return model.Request{Meta: model.Meta{Name: name}, Path: path, Versions: []model.RequestVersion{{Label: "1", Method: method, URL: url}}}
}

func graphqlRequest(operation, document string) model.Request {
	return model.Request{Meta: model.Meta{Name: "Call"}, Path: "api/call", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/graphql", Body: model.Body{GraphQL: &model.GraphQL{Query: document, Operation: operation}}}}}
}

func TestWritesOf_Given_a_request_that_signs_in_When_asked_Then_it_is_not_a_write_of_data(t *testing.T) {
	// Before: every POST was a write, so a login was warned about as "changes data" in every chain that started with one.
	cases := []struct {
		name string
		r    model.Request
	}{
		{"a login path", signInRequest("Login", "auth/login", "POST", "{{env.base}}/v1/login")},
		{"a login at the end of a longer path", signInRequest("Get access", "access", "POST", "{{env.base}}/api/v2/auth/login/")},
		{"an oauth token endpoint", signInRequest("Get a token", "identity/get-a-token", "POST", "{{env.base}}/oauth/token?grant_type=client_credentials")},
		{"a request named Sign in", signInRequest("Sign in", "session/start", "POST", "{{env.base}}/sessions")},
		{"a request whose path ends in signin", signInRequest("Start", "auth/sign-in", "POST", "{{env.base}}/sessions")},
		{"authenticate", signInRequest("Who", "who", "POST", "{{env.base}}/authenticate")},
		{"a mutation named like a login", graphqlRequest("SignIn", "mutation SignIn($e: String!) { signIn(email: $e) { token } }")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := writesOf(tc.r, nil)

			if got != "" {
				t.Fatalf("writesOf = %q, want a read", got)
			}
		})
	}
}

func TestWritesOf_Given_a_request_that_changes_data_When_asked_Then_it_still_is_a_write_even_when_it_returns_a_token_or_sits_near_auth(t *testing.T) {
	// Arrange
	cases := []struct {
		name string
		r    model.Request
		want string
	}{
		{"a create", signInRequest("Create an order", "orders/create", "POST", "{{env.base}}/orders"), "POST"},
		{"a sign-up, which returns a token and makes a user", signInRequest("Sign up", "auth/signup", "POST", "{{env.base}}/auth/signup"), "POST"},
		{"a register under auth", signInRequest("Register", "auth/register", "POST", "{{env.base}}/auth/register"), "POST"},
		{"a create of a user under an auth folder", signInRequest("Create user", "auth/users", "POST", "{{env.base}}/auth/users"), "POST"},
		{"a record of tokens, in the plural", signInRequest("Create API token", "tokens/create", "POST", "{{env.base}}/api/tokens"), "POST"},
		{"the history of logins, which merely contains the word", signInRequest("Log a login", "audit/login-history", "POST", "{{env.base}}/audit/login-history"), "POST"},
		{"a login that is not a POST", signInRequest("Login", "auth/login", "PUT", "{{env.base}}/login"), "PUT"},
		{"an update", signInRequest("Update an order", "orders/update", "PUT", "{{env.base}}/orders/{{order_id}}"), "PUT"},
		{"a patch under a login-looking name", signInRequest("Login", "auth/login", "PATCH", "{{env.base}}/login"), "PATCH"},
		{"a delete of a session", signInRequest("Delete session", "auth/session", "DELETE", "{{env.base}}/session"), "DELETE"},
		{"a post to an id, the last part a template", signInRequest("Pay", "orders/pay", "POST", "{{env.base}}/orders/{{order_id}}"), "POST"},
		{"a mutation that creates", graphqlRequest("CreateOrder", "mutation CreateOrder { createOrder { id } }"), "GraphQL mutation"},
		{"a mutation with no name", graphqlRequest("", "mutation { createOrder { id } }"), "GraphQL mutation"},
		{"a read", signInRequest("List orders", "orders/list", "GET", "{{env.base}}/orders"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := writesOf(tc.r, nil)

			// Assert
			if got != tc.want {
				t.Fatalf("writesOf = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWritesOf_Given_the_token_address_of_an_oauth_authentication_When_a_request_is_sent_there_Then_it_is_a_token_source_and_not_a_write(t *testing.T) {
	// Arrange
	named := model.NamedAuth{Meta: model.Meta{Name: "shop"}, Auth: model.Auth{Type: model.AuthOAuth2, Params: []model.KeyValue{{Key: "token_url", Value: "{{env.base}}/identity/connect/"}}}}
	own := signInRequest("Own", "own", "GET", "{{env.base}}/own")
	own.Versions[0].Auth = &model.Auth{Type: model.AuthOAuth2, Params: []model.KeyValue{{Key: "token_url", Value: "https://idp.example.test/o2"}}}
	notOAuth := signInRequest("Basic", "basic", "GET", "{{env.base}}/basic")
	notOAuth.Versions[0].Auth = &model.Auth{Type: model.AuthBasic, Params: []model.KeyValue{{Key: "token_url", Value: "{{env.base}}/not-a-token-source"}}}
	c := model.Collection{Auths: []model.NamedAuth{named}, Requests: []model.Request{own, notOAuth}}
	urls := analysis.OAuthTokenURLs(c)
	cases := []struct {
		name string
		r    model.Request
		want string
	}{
		{"the named authentication's token address, written with a slash and a query", signInRequest("Connect", "idp/connect", "POST", "{{env.base}}/identity/connect?x=1"), ""},
		{"the address in a request's own auth block", signInRequest("Idp", "idp/o2", "POST", "https://idp.example.test/o2"), ""},
		{"another address", signInRequest("Other", "idp/other", "POST", "{{env.base}}/identity/other"), "POST"},
		{"an address of an authentication that is not OAuth 2.0", signInRequest("NotToken", "x/not", "POST", "{{env.base}}/not-a-token-source"), "POST"},
		{"the token address, sent with a method that is not a POST", signInRequest("Connect", "idp/connect", "PUT", "{{env.base}}/identity/connect"), "PUT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := writesOf(tc.r, urls)

			// Assert
			if got != tc.want {
				t.Fatalf("writesOf = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWalkChain_Given_a_chain_that_signs_in_and_creates_When_walked_Then_only_the_create_is_a_write_and_only_it_is_offered_a_cleanup(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Goal = "orders/create"

	// Act
	c := walkChain(in)

	// Assert
	byID := map[string]ChainStep{}
	for _, s := range c.Steps {
		byID[s.ID] = s
	}
	if byID["login"].Writes != "" || byID["create"].Writes != "POST" || len(c.Writes) != 1 || c.Writes[0] != "create" {
		t.Fatalf("login %+v create %+v writes %v", byID["login"], byID["create"], c.Writes)
	}
	for _, cl := range c.Cleanups {
		if cl.Undoes == "auth/login" {
			t.Fatalf("a cleanup was offered for the sign-in: %+v", cl)
		}
	}
}
