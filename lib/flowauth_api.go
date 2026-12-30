// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// TryAuth runs the flow of the named authentication of a collection (one of type flow, see model.AuthFlow) in
// environment env ("" for the default) and says what it would put on a request, with the values masked. Nothing is sent and
// the result is not kept, so the next send signs in as it would have. The flow runs for real: it makes the calls it makes.
// Problems are *diag.ListError: FLW-WS-… for an unknown collection, FLW-AUTH-002 for an unknown authentication.
func (fa Flows) TryAuth(ctx context.Context, collection model.ID, name, env string) (engine.FlowAuthTrial, error) {
	w := fa.w

	if err := w.refuseInReplay(collection); err != nil {
		return engine.FlowAuthTrial{}, err
	}
	c, ok := w.loadedCollection(collection)
	if !ok {
		return engine.FlowAuthTrial{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	a, ok := c.NamedAuth(name)
	if !ok {
		return engine.FlowAuthTrial{}, diagErr(diag.CodeAuthUnknown, map[string]string{"name": name})
	}
	if a.Auth.Type != model.AuthFlow {
		return engine.FlowAuthTrial{Detail: "this authentication does not run a flow"}, nil
	}
	if err := w.unlockFor(c, env); err != nil {
		return engine.FlowAuthTrial{}, err
	}
	return engine.TryFlowAuth(ctx, w.engineDeps(), c, a.Auth, env), nil
}
