// SPDX-License-Identifier: Apache-2.0

package model

import (
	"regexp"
	"strings"
)

// Connection is a service a collection (flowi.yaml) or the workspace (workspace.yaml) names once, so the address of the
// shop is written in one place and not in every request.
//
// A request that uses a connection still holds the address itself, as text (https://shop.example/users/1, or
// {{env.base_url}}/users/1): the file says where it sends without Flowi's help, and it works in a workspace that has
// never heard of the connection. The connection's name is only a note on the request version (RequestVersion.Connection)
// that says "the start of this address is the connection's". Changing a connection rewrites that start in the requests
// that carry its name (see Rebased); a request whose address no longer starts with the connection's is not tied to it.
//
// A connection stands for the start of an address: a base URL, a message server, a gRPC target or a database
// connection string. It is a template, so it can read the environment ({{env.base_url}}). It cannot read a secret: the
// credentials of a service are the named authentication's (Auth) or the environment's secrets, never part of an address
// that is shown and logged.
type Connection struct {
	Name        string
	Description string
	// URL is the address, as a template ({{env.…}} and {{collection_var.…}} are read).
	URL string
	// Auth names the authentication (of the collection the request is in) a request that uses this connection and has
	// none of its own signs in with. "" for none.
	Auth string
}

// Problem says why c cannot be used, in words; "" when it can. A name is letters, digits, spaces, ".", "-" and "_"
// and does not start or end with a space (it is written into the files of requests), an address is needed, and it may
// not read a secret.
func (c Connection) Problem() string {
	switch {
	case !connectionName.MatchString(c.Name):
		return "a connection's name is letters, digits, spaces and . - _, starting with a letter or digit"
	case strings.TrimSpace(c.URL) == "":
		return "a connection needs an address"
	case strings.Contains(c.URL, "{{secret.") || strings.Contains(c.URL, "{{ secret."):
		return "the address cannot read a secret: put the credentials in an authentication, or in the environment's secrets"
	}
	return ""
}

// Before: "webhook.site" and "Shop API" were refused, though nothing needs a name to be one word.
var connectionName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9 ._-]*[A-Za-z0-9._-])?$`)

// Address is where v sends to, as written: the server of a message request, of a gRPC call or of a database query, or
// the URL of an HTTP request.
func (v RequestVersion) Address() string {
	switch {
	case v.Async != nil:
		return v.Async.Server
	case v.GRPC != nil:
		return v.GRPC.Server
	case v.Dataset != nil:
		return v.Dataset.Server
	}
	return v.URL
}

// WithAddress is v with its address (see Address) replaced. v is not changed: the block that holds the address is copied.
func (v RequestVersion) WithAddress(s string) RequestVersion {
	switch {
	case v.Async != nil:
		a := *v.Async
		a.Server, v.Async = s, &a
	case v.GRPC != nil:
		g := *v.GRPC
		g.Server, v.GRPC = s, &g
	case v.Dataset != nil:
		d := *v.Dataset
		d.Server, v.Dataset = s, &d
	default:
		v.URL = s
	}
	return v
}

// LinkedTo says whether v uses connection c: it carries c's name and its address still starts with c's. An address typed
// over, or changed to another service, is not linked, whatever name is noted on it.
func (v RequestVersion) LinkedTo(c Connection) bool {
	return v.Connection != "" && v.Connection == c.Name && startsWithAddress(v.Address(), c.URL)
}

func startsWithAddress(addr, base string) bool {
	base = strings.TrimSpace(base)
	return base != "" && strings.HasPrefix(strings.TrimSpace(addr), base)
}

// Rebased is v after its connection changed from old to now: the start of its address, which was old's, is now's. A
// version that does not carry old's name is returned as it is. One that carries it but is no longer linked (its address
// was typed over), or whose connection is gone (now == nil), keeps its address as written and loses only the name.
// changed says whether v differs.
func (v RequestVersion) Rebased(old Connection, now *Connection) (out RequestVersion, changed bool) {
	if v.Connection != old.Name {
		return v, false
	}
	if now == nil || !v.LinkedTo(old) {
		v.Connection = ""
		return v, true
	}
	rest := strings.TrimPrefix(strings.TrimSpace(v.Address()), strings.TrimSpace(old.URL))
	if strings.TrimSpace(now.URL) != strings.TrimSpace(old.URL) {
		v = v.WithAddress(strings.TrimSpace(now.URL) + rest)
		changed = true
	}
	return v, changed
}
