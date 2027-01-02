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
	return b.w().Secrets().List()
}

func (b *Workspace) VaultState() flowi.VaultState {
	b.guard.Check("VaultState")
	return b.w().Secrets().VaultState()
}

func (b *Workspace) LockVault() {
	b.guard.Check("LockVault")
	b.w().Secrets().LockVault()
}

func (b *Workspace) AutoLockVault() bool {
	b.guard.Check("AutoLockVault")
	return b.w().Secrets().AutoLockVault()
}

func (b *Workspace) DeclareSecret(env, name, value string) error {
	b.guard.Check("DeclareSecret")
	return b.w().Secrets().Declare(env, name, value)
}

func (b *Workspace) SetSecret(env, name, value string) error {
	b.guard.Check("SetSecret")
	return b.w().Secrets().Set(env, name, value)
}

func (b *Workspace) RevealSecret(env, name string) (string, error) {
	b.guard.Check("RevealSecret")
	return b.w().Secrets().Reveal(env, name)
}

// The three methods on held values only touch memory, so they are not checked against the UI goroutine.

func (b *Workspace) HoldSecret(env, name, value string) { b.w().Secrets().Hold(env, name, value) }

func (b *Workspace) HeldSecret(env, name string) (string, bool) {
	return b.w().Secrets().HeldValue(env, name)
}

func (b *Workspace) ReleaseSecret(env, name string) { b.w().Secrets().Release(env, name) }

func (b *Workspace) SaveHeldSecret(env, name, into, as string) error {
	b.guard.Check("SaveHeldSecret")
	return b.w().Secrets().SaveHeld(env, name, into, as)
}

func (b *Workspace) DiscardSecret(env, name string) error {
	b.guard.Check("DiscardSecret")
	return b.w().Secrets().Discard(env, name)
}

func (b *Workspace) UnsetSecret(env, name string) error {
	b.guard.Check("UnsetSecret")
	return b.w().Secrets().Unset(env, name)
}

func (b *Workspace) MoveValueToSecret(m flowi.MoveToSecret) (flowi.SecretMoved, error) {
	b.guard.Check("MoveValueToSecret")
	return b.w().Secrets().MoveValueToSecret(m)
}

// VariableReads lists what a collection's files read from the environment, its variables and the secrets.
func (b *Workspace) VariableReads(collection model.ID) ([]flowi.VariableRead, error) {
	b.guard.Check("VariableReads")
	return b.w().Saved().Reads(collection)
}

func (b *Workspace) SecretUses() map[string][]flowi.SecretUse {
	b.guard.Check("SecretUses")
	return b.w().Secrets().Uses()
}
