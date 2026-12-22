// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func addOnNodes(t *testing.T, slug string) []model.Node {
	t.Helper()
	b, ok := blueprint.FindBuiltIn("built-in/add-ons/" + slug)
	if !ok {
		t.Fatalf("no add-on %q", slug)
	}
	return b.Body.Nodes
}

// An errors list fails a GraphQL request, unless the request expects one: the negative add-on says it does.
func TestSend_Given_the_graphql_error_add_on_Then_an_errors_list_passes(t *testing.T) {
	v := nativeGraphQL(model.GraphQL{Query: "{ broken }"}, func(v *model.RequestVersion) {
		v.Hooks.Post = []model.HookStep{{Inline: addOnNodes(t, "graphql-error")}}
	})

	res := sendGraphQL(t, v)

	if res.Status != StatusPassed || hasCode(res.Diags, diag.CodeRunGraphQLError) {
		t.Fatalf("status %v diags %v", res.Status, res.Diags)
	}
}

// A request that expects another status runs without the seeded checks that only hold for a success.
func TestWithoutStatusHook_Given_the_graphql_defaults_Then_only_the_log_line_stays(t *testing.T) {
	v := model.RequestVersion{Body: model.Body{GraphQL: &model.GraphQL{Query: "{ ok }"}}}
	chain := HookChain{Post: []HookRef{{Step: model.HookStep{Inline: blueprint.DefaultPost(v).Body.Nodes}}}}

	got := chain.withoutStatusHook()

	if len(got.Post) != 1 || len(got.Post[0].Step.Inline) != 1 || got.Post[0].Step.Inline[0].ID != "response" {
		t.Errorf("hooks %+v", got.Post)
	}
}
