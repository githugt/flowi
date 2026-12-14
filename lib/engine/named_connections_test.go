// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: a connection was read out of the address at send time ({{conn.shop}}), so a file that named one meant nothing
// to a workspace without it. The address is written out now, and the send uses it as it is.
func TestSend_Given_a_request_notes_a_connection_When_sent_Then_it_goes_to_the_address_the_file_says(t *testing.T) {
	f := newFixture(t)
	f.update(func(c *model.Collection) {
		c.Manifest.Connections = []model.Connection{{Name: "shop", URL: "http://127.0.0.1:1"}} // not where the request goes
	})
	r := f.addRequest("users", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/echo/users", Connection: "shop"})

	res, _ := f.send(f.input(r))

	if res.Status != StatusPassed {
		t.Fatalf("status %v diags %v", res.Status, res.Diags)
	}
}

// Before: n/a. The authentication a connection names is the one its requests sign in with, unless they have their own,
// and a request whose address was typed over is not tied to the connection any more.
func TestSend_Given_the_connection_names_an_authentication_Then_requests_that_use_it_and_have_no_own_sign_in_with_it(t *testing.T) {
	f := newFixture(t)
	key := func(v string) *model.Auth {
		return &model.Auth{Type: model.AuthAPIKey, Params: []model.KeyValue{{Key: "name", Value: "X-Api-Key"}, {Key: "value", Value: v}, {Key: "in", Value: "header"}}}
	}
	f.update(func(c *model.Collection) {
		c.Auths = []model.NamedAuth{{Meta: model.Meta{Name: "shop-key"}, Auth: *key("from-connection")}}
		c.Manifest.Connections = []model.Connection{{Name: "shop", URL: "{{env.base_url}}", Auth: "shop-key"}}
	})
	plain := f.addRequest("plain", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/echo/a", Connection: "shop"})
	own := f.addRequest("own", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/echo/b", Connection: "shop", Auth: key("its-own")})
	typed := f.addRequest("typed", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/echo/c", Connection: "other"})

	f.send(f.input(plain))
	inherited := f.lastEcho()["X-Api-Key"]
	f.send(f.input(own))
	explicit := f.lastEcho()["X-Api-Key"]
	f.send(f.input(typed))
	unlinked := f.lastEcho()["X-Api-Key"]

	if inherited != "from-connection" || explicit != "its-own" || unlinked != "" {
		t.Fatalf("inherited %q, own %q, a name that is no connection %q", inherited, explicit, unlinked)
	}
}

// Before: n/a. The workspace's connections serve every collection; the collection's own wins by name.
func TestConnectionAuth_Given_a_workspace_and_a_collection_connection_of_one_name_Then_the_collections_wins(t *testing.T) {
	v := model.RequestVersion{URL: "https://x/a", Connection: "shop"}
	conns := []model.Connection{{Name: "shop", URL: "https://x", Auth: "own"}, {Name: "shop", URL: "https://x", Auth: "shared"}}

	if got := connectionAuth(conns, v); got != "own" {
		t.Fatalf("authentication %q", got)
	}
}
