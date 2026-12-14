// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.AuthBackend, over the state in Backend.

// TryFlowAuth records the call and returns FlowTrial.
func (f *Backend) TryFlowAuth(_ context.Context, _ model.ID, _, _ string) (engine.FlowAuthTrial, error) {
	f.record("TryFlowAuth")
	return f.FlowTrial, nil
}

// AuthTokens answers with Tokens.
func (f *Backend) AuthTokens() []flowi.AuthToken {
	f.record("AuthTokens")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Tokens
}

// ForgetAuthToken records the id and drops the token from Tokens.
func (f *Backend) ForgetAuthToken(id string) error {
	f.record("ForgetAuthToken")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.ForgetTokenErr != nil {
		return f.ForgetTokenErr
	}
	f.ForgottenTokens = append(f.ForgottenTokens, id)
	f.Tokens = slices.DeleteFunc(slices.Clone(f.Tokens), func(t flowi.AuthToken) bool { return strings.HasPrefix(t.ID, id) })
	return nil
}

// NewNamedAuth adds the authentication to the fake's collection, so the
// screens that list them see it after the reload.
func (f *Backend) NewNamedAuth(collection model.ID, name, description string, auth model.Auth) (flowi.AuthTarget, error) {
	f.record("NewNamedAuth " + name + " " + auth.Type)
	if f.NewErr != nil {
		return flowi.AuthTarget{}, f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	id := model.ID("AUTH-" + name)
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == collection {
			f.Cols[i].Auths = append(slices.Clone(f.Cols[i].Auths), model.NamedAuth{Meta: model.Meta{ID: id, Name: name, Description: description}, Auth: auth})
		}
	}
	return flowi.AuthTarget{Collection: collection, Auth: id}, nil
}

func (f *Backend) SaveNamedAuth(t flowi.AuthTarget, a model.NamedAuth) error {
	f.record("SaveNamedAuth " + string(t.Auth) + " " + a.Auth.Type)
	if f.NewErr != nil {
		return f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i := range f.Cols {
		auths := slices.Clone(f.Cols[i].Auths)
		for j := range auths {
			if f.Cols[i].Manifest.ID == t.Collection && auths[j].ID == t.Auth {
				auths[j].Description, auths[j].Auth = a.Description, a.Auth
			}
		}
		f.Cols[i].Auths = auths
	}
	return nil
}

func (f *Backend) RenameNamedAuth(t flowi.AuthTarget, name string) error {
	f.record("RenameNamedAuth " + string(t.Auth) + " " + name)
	if f.NewErr != nil {
		return f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i := range f.Cols {
		auths := slices.Clone(f.Cols[i].Auths)
		for j := range auths {
			if f.Cols[i].Manifest.ID == t.Collection && auths[j].ID == t.Auth {
				auths[j].Name = name
			}
		}
		f.Cols[i].Auths = auths
	}
	return nil
}

func (f *Backend) DeleteNamedAuth(t flowi.AuthTarget) error {
	f.record("DeleteNamedAuth " + string(t.Auth))
	if f.NewErr != nil {
		return f.NewErr
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == t.Collection {
			f.Cols[i].Auths = slices.DeleteFunc(slices.Clone(f.Cols[i].Auths), func(a model.NamedAuth) bool { return a.ID == t.Auth })
		}
	}
	return nil
}
