// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: a value missing from a GraphQL request's variables got no warning before sending.
func TestTemplatedTexts_Given_a_graphql_request_Then_its_variables_are_scanned_and_its_query_is_not(t *testing.T) {
	v := model.RequestVersion{Body: model.Body{GraphQL: &model.GraphQL{Query: "{ a(x: \"{{no}}\") }", Variables: `{"name": "{{name}}"}`}}}

	got := missingVars(templatedTexts(v), func(string) bool { return false })

	if !slices.ContainsFunc(got, func(m MissingVar) bool { return m.Name == "name" }) || slices.ContainsFunc(got, func(m MissingVar) bool { return m.Name == "no" }) {
		t.Fatalf("got %+v", got)
	}
}
