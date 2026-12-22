// SPDX-License-Identifier: Apache-2.0

package blueprint

import (
	"slices"

	"github.com/githugt/flowi/lib/model"
)

// BuiltInPrefix starts the id of every built-in add-on and flow template: none of them has a file.
const BuiltInPrefix = "built-in/"

// The groups of built-ins.
const (
	GroupCheck    = "Checks"
	GroupNegative = "Negative tests"
	GroupAuth     = "Sign-in and auth"
	GroupTesting  = "Testing"
	GroupControl  = "Control"
)

// BuiltIn is an add-on or a flow template Flowi ships.
type BuiltIn struct {
	model.Blueprint
	Group string
	// ReplacesSuccess marks a negative test: it expects the request to be refused, so adding it to a request takes the
	// seeded success checks away, which would contradict it.
	ReplacesSuccess bool
}

// AddOns are the post hooks a request can be given on top of its starting ones: more checks, and negative tests.
func AddOns() []BuiltIn {
	check := func(slug, name, description string, nodes ...model.Node) BuiltIn {
		return addOn(GroupCheck, slug, name, description, nodes)
	}
	refused := func(slug, name, description string, nodes ...model.Node) BuiltIn {
		b := addOn(GroupNegative, slug, name, description, nodes)
		b.ReplacesSuccess = true
		return b
	}
	return []BuiltIn{
		check("fast-enough", "Fast enough", "Fails when the response takes two seconds or more.",
			assertNode("fast-enough", `response.time < duration("2s")`, "Expected a response within 2s, took {{response.time}}")),
		check("json-response", "JSON response", "Fails unless the content type is JSON.",
			assertNode("is-json", `(response.headers["content-type"] ?? "") contains "json"`, "Expected a JSON response")),
		check("created", "Created", "Fails unless the status is 201 and a Location header says where.",
			assertNode("is-created", "response.status == 201", "Expected 201, got {{response.status}}"),
			assertNode("has-location", `(response.headers.location ?? "") != ""`, "Expected a Location header")),
		check("has-rows", "Has rows", "Fails unless the query returned at least one row.",
			assertNode("has-rows", "row_count > 0", "Expected at least one row")),
		check("has-messages", "Has messages", "Fails unless at least one message was received.",
			assertNode("has-messages", "received > 0", "Expected at least one message")),
		check("not-truncated", "Not truncated", "Fails when rows were left out of the result.",
			assertNode("not-truncated", "truncated == false", "Rows were left out of the result")),
		refused("bad-credentials", "Bad credentials", "Expects the request to be refused with 401 or 403.",
			assertNode("rejects-credentials", "response.status == 401 || response.status == 403", "Expected 401 or 403, got {{response.status}}")),
		refused("not-found", "Not found", "Expects 404.",
			assertNode("is-not-found", "response.status == 404", "Expected 404, got {{response.status}}")),
		refused("invalid-input", "Invalid input", "Expects 400 or 422.",
			assertNode("rejects-input", "response.status == 400 || response.status == 422", "Expected 400 or 422, got {{response.status}}")),
		refused("grpc-error", "gRPC error", "Expects NOT_FOUND or UNAUTHENTICATED.",
			assertNode("grpc-error", `code == "NOT_FOUND" || code == "UNAUTHENTICATED"`, "Expected NOT_FOUND or UNAUTHENTICATED, got {{code}}")),
		refused("graphql-error", "GraphQL error", "Expects the answer to carry an errors list.",
			assertNode("graphql-error", "len(response.body.errors ?? []) > 0", "Expected the answer to carry errors")),
	}
}

func addOn(group, slug, name, description string, nodes []model.Node) BuiltIn {
	path := "add-ons/" + slug
	return BuiltIn{Group: group, Blueprint: model.Blueprint{
		Meta: model.Meta{ID: model.ID(BuiltInPrefix + path), Name: name, Description: description},
		Path: path, Phase: "post", Body: model.Flow{Nodes: nodes},
	}}
}

// BuiltIns are the add-ons and then the flow templates.
func BuiltIns() []BuiltIn { return append(AddOns(), Templates()...) }

// FindBuiltIn is the built-in a reference names: its id ("built-in/add-ons/not-found").
func FindBuiltIn(ref string) (BuiltIn, bool) {
	all := BuiltIns()
	i := slices.IndexFunc(all, func(b BuiltIn) bool { return string(b.ID) == ref })
	if i < 0 {
		return BuiltIn{}, false
	}
	return all[i], true
}
