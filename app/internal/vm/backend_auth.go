// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// AuthBackend is authentications and the OAuth tokens. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type AuthBackend interface {
	// AuthTokens lists the OAuth tokens the workspace holds, never the tokens themselves.
	AuthTokens() []flowi.AuthToken
	// TryFlowAuth runs the flow of a flow authentication of the collection (model.AuthFlow) and says what it would put on a
	// request, masked, sending nothing and keeping nothing. It makes the calls the flow makes, so call it off the UI goroutine.
	TryFlowAuth(ctx context.Context, collection model.ID, name, env string) (engine.FlowAuthTrial, error)
	// ForgetAuthToken drops the token with that id (or the start of it), so the next send signs in again.
	ForgetAuthToken(id string) error
	NewNamedAuth(collection model.ID, name, description string, auth model.Auth) (flowi.AuthTarget, error)
	SaveNamedAuth(t flowi.AuthTarget, a model.NamedAuth) error
	RenameNamedAuth(t flowi.AuthTarget, name string) error
	DeleteNamedAuth(t flowi.AuthTarget) error
}
