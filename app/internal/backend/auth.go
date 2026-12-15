// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.AuthBackend = (*Workspace)(nil)

func (b *Workspace) NewNamedAuth(collection model.ID, name, description string, auth model.Auth) (flowi.AuthTarget, error) {
	b.guard.Check("NewNamedAuth")
	return b.w().Auth().NewNamed(collection, name, description, auth)
}

// SaveNamedAuth writes a named authentication. The app's form holds every
// field of the file, so comments in it are dropped rather than asked about.
func (b *Workspace) SaveNamedAuth(t flowi.AuthTarget, a model.NamedAuth) error {
	b.guard.Check("SaveNamedAuth")
	return b.w().Auth().SaveNamed(t, a, flowi.SaveOptions{DropComments: true})
}

// RenameNamedAuth gives a named authentication another name; the requests that use it follow. The app's screen has
// said so, so a request file with comments is rewritten.
func (b *Workspace) RenameNamedAuth(t flowi.AuthTarget, name string) error {
	b.guard.Check("RenameNamedAuth")
	return b.w().Auth().RenameNamed(t, name, flowi.SaveOptions{DropComments: true})
}

func (b *Workspace) DeleteNamedAuth(t flowi.AuthTarget) error {
	b.guard.Check("DeleteNamedAuth")
	return b.w().Auth().DeleteNamed(t)
}

func (b *Workspace) AuthTokens() []flowi.AuthToken {
	b.guard.Check("AuthTokens")
	return b.w().Auth().Tokens()
}

// TryFlowAuth runs a flow authentication's flow to show what it would send.
func (b *Workspace) TryFlowAuth(ctx context.Context, collection model.ID, name, env string) (engine.FlowAuthTrial, error) {
	b.guard.Check("TryFlowAuth")
	return b.w().Flows().TryAuth(ctx, collection, name, env)
}

func (b *Workspace) ForgetAuthToken(id string) error {
	b.guard.Check("ForgetAuthToken")
	return b.w().Auth().ForgetToken(id)
}
