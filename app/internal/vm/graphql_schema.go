// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/graphqlx"
)

// Introspect asks the server of the GraphQL request req (the selected version, as edited, in the selected
// environment) for its schema, in the background; done gets the schema or what went wrong. The schema completes the
// names in the query box.
func (s *Send) Introspect(req *Request, done func(graphqlx.Schema, error)) {
	version, target, env := req.Current(), req.Target(), s.ws.SelectedEnv()
	type outcome struct {
		schema graphqlx.Schema
		err    error
	}
	Run(s.w, func() outcome {
		schema, err := s.b.GraphQLSchema(context.Background(), target, version, flowi.SendOptions{Env: env, Version: version.Label})
		return outcome{schema, err}
	}, func(o outcome) { done(o.schema, o.err) })
}
