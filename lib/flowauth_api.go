// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// TryAuth says what the named authentication of a collection would put on a request in environment env ("" for the
// default), with the values masked (see engine.TryAuth). The request itself is not sent. An OAuth 2.0 authentication asks
// its token endpoint, and a flow authentication (model.AuthFlow) runs its flow for real: it makes the calls it makes.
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
	if err := w.unlockFor(c, env); err != nil {
		return engine.FlowAuthTrial{}, err
	}
	return engine.TryAuth(ctx, w.engineDeps(), c, a.Auth, env), nil
}
