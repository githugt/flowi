// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// VaultBackend is the secrets vault and where secrets are used. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type VaultBackend interface {
	Secrets() ([]flowi.SecretInfo, error)
	// VaultState says whether the secrets vault is open and when it locks; it opens nothing and asks nothing.
	VaultState() flowi.VaultState
	// LockVault forgets the vault's key now.
	LockVault()
	// AutoLockVault locks the vault when vault.auto_lock says it was idle long enough, and says whether it did.
	AutoLockVault() bool
	SetSecret(env, name, value string) error
	// DeclareSecret adds name as a secret of the environment when it is not one, and stores its value.
	DeclareSecret(env, name, value string) error
	RevealSecret(env, name string) (string, error)
	// HoldSecret, HeldSecret and ReleaseSecret keep a pasted value in memory until it is saved; they do not block.
	HoldSecret(env, name, value string)
	HeldSecret(env, name string) (string, bool)
	ReleaseSecret(env, name string)
	// SaveHeldSecret stores the value held for (env, name) as the secret as of environment into.
	SaveHeldSecret(env, name, into, as string) error
	DiscardSecret(env, name string) error
	UnsetSecret(env, name string) error
	// MoveValueToSecret moves one flagged value of a request into the vault and makes the request read it as {{secret.name}}.
	// It writes the request's file and the vault, and never stages or commits anything.
	MoveValueToSecret(m flowi.MoveToSecret) (flowi.SecretMoved, error)
	// SecretUses says which requests, flows and authentications write {{secret.name}}, by secret name. It reads the
	// collections' text, so call it off the UI goroutine.
	SecretUses() map[string][]flowi.SecretUse
	VariableReads(collection model.ID) ([]flowi.VariableRead, error)
}
