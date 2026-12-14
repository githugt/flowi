// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.VaultBackend = (*Workspace)(nil)

func (b *Workspace) Secrets() ([]flowi.SecretInfo, error) {
	b.guard.Check("Secrets")
	return b.w().Secrets()
}

func (b *Workspace) VaultState() flowi.VaultState {
	b.guard.Check("VaultState")
	return b.w().VaultState()
}

func (b *Workspace) LockVault() {
	b.guard.Check("LockVault")
	b.w().LockVault()
}

func (b *Workspace) AutoLockVault() bool {
	b.guard.Check("AutoLockVault")
	return b.w().AutoLockVault()
}

func (b *Workspace) DeclareSecret(env, name, value string) error {
	b.guard.Check("DeclareSecret")
	return b.w().DeclareSecret(env, name, value)
}

func (b *Workspace) SetSecret(env, name, value string) error {
	b.guard.Check("SetSecret")
	return b.w().SetSecret(env, name, value)
}

func (b *Workspace) RevealSecret(env, name string) (string, error) {
	b.guard.Check("RevealSecret")
	return b.w().RevealSecret(env, name)
}

func (b *Workspace) DiscardSecret(env, name string) error {
	b.guard.Check("DiscardSecret")
	return b.w().DiscardSecret(env, name)
}

func (b *Workspace) UnsetSecret(env, name string) error {
	b.guard.Check("UnsetSecret")
	return b.w().UnsetSecret(env, name)
}

func (b *Workspace) MoveValueToSecret(m flowi.MoveToSecret) (flowi.SecretMoved, error) {
	b.guard.Check("MoveValueToSecret")
	return b.w().MoveValueToSecret(m)
}

// VariableReads lists what a collection's files read from the environment, its variables and the secrets.
func (b *Workspace) VariableReads(collection model.ID) ([]flowi.VariableRead, error) {
	b.guard.Check("VariableReads")
	return b.w().VariableReads(collection)
}

func (b *Workspace) SecretUses() map[string][]flowi.SecretUse {
	b.guard.Check("SecretUses")
	return b.w().SecretUses()
}
