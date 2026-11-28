// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/graphqlx"
)

// IntrospectGraphQL asks the server of the GraphQL request in in for its schema. The request goes out as a send
// would send it (rendered, signed in with the credentials it names, through its proxy and certificates), but with the
// introspection query in place of its own document, as a POST: nothing is recorded, saved or run as a hook, and the
// request's own query, variables and assertions are not touched. A request that is not a GraphQL one is refused.
func IntrospectGraphQL(ctx context.Context, d Deps, in SendInput) (graphqlx.Schema, error) {
	r := newRunState(d, in.Seed, nil)
	r.closed = true // an introspection is not a send: nothing listens to its events
	r.in, r.kind, r.env, r.prefer = in, "send", in.Env, in.PreferVersion
	x, diags := r.prepare(sendCall(in))
	if diags.HasErrors() {
		return graphqlx.Schema{}, &diag.ListError{List: diags}
	}
	if x.version.Body.GraphQL == nil {
		return graphqlx.Schema{}, errors.New("only a GraphQL request has a schema to ask for")
	}
	b, diags := x.render(false)
	diags = append(diags, x.r.secrets.problems(x.env, b.missingSecrets)...)
	if diags.HasErrors() {
		return graphqlx.Schema{}, &diag.ListError{List: diags}
	}
	ctx, cancel := x.bounded(ctx)
	defer cancel()
	resp, ok := x.send(ctx, b)
	if !ok {
		if out := x.outcome(); len(out.diags) > 0 {
			return graphqlx.Schema{}, &diag.ListError{List: out.diags}
		}
		return graphqlx.Schema{}, errors.New("no answer in time")
	}
	var body any
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		return graphqlx.Schema{}, fmt.Errorf("the server answered %d %s, and not with JSON", resp.Status, http.StatusText(resp.Status))
	}
	schema, err := graphqlx.ParseIntrospection(body)
	if err != nil && (resp.Status < 200 || resp.Status >= 300) {
		return graphqlx.Schema{}, fmt.Errorf("the server answered %d %s: %w", resp.Status, http.StatusText(resp.Status), err)
	}
	return schema, err
}
