// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.VaultBackend, over the state in Backend.

func (f *Backend) Secrets() ([]flowi.SecretInfo, error) {
	if f.SecretsGate != nil {
		<-f.SecretsGate
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SecretsReads++
	return slices.Clone(f.SecretList), nil
}

func (f *Backend) VaultState() flowi.VaultState {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Vault
}

func (f *Backend) LockVault() {
	f.record("LockVault")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Vault.Unlocked, f.Vault.LocksIn = false, 0
}

// AutoLockVault locks the vault when the test says it has idled out (VaultIdledOut), like the library does.
func (f *Backend) AutoLockVault() bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if !f.Vault.Unlocked || !f.VaultIdledOut {
		return false
	}
	f.Vault.Unlocked, f.Vault.LocksIn = false, 0
	return true
}

func (f *Backend) DeclareSecret(env, name, _ string) error {
	f.record("DeclareSecret " + env + "/" + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SecretErr != nil {
		return f.SecretErr
	}
	for i, s := range f.SecretList {
		if s.Environment == env && s.Name == name {
			f.SecretList[i].Set = true
			return nil
		}
	}
	f.SecretList = append(f.SecretList, flowi.SecretInfo{Environment: env, Name: name, Set: true})
	return nil
}

func (f *Backend) SetSecret(env, name, _ string) error {
	f.record("SetSecret " + env + "/" + name)
	return f.markSecret(env, name, true)
}

func (f *Backend) RevealSecret(env, name string) (string, error) {
	f.record("RevealSecret " + env + "/" + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SecretErr != nil {
		return "", f.SecretErr
	}
	value, ok := f.SecretValues[env+"/"+name]
	if !ok {
		return "", diag.List{diag.New(diag.CodeSecretMissing, diag.Location{}, map[string]string{"name": name, "env": env})}.Err()
	}
	return value, nil
}

func (f *Backend) DiscardSecret(env, name string) error {
	f.record("DiscardSecret " + env + "/" + name)
	return f.markSecret(env, name, false)
}

func (f *Backend) UnsetSecret(env, name string) error {
	f.record("UnsetSecret " + env + "/" + name)
	return f.markSecret(env, name, false)
}

func (f *Backend) MoveValueToSecret(m flowi.MoveToSecret) (flowi.SecretMoved, error) {
	f.record("MoveValueToSecret " + string(m.Request) + " " + m.List + " " + m.Name + " " + m.Secret + " " + m.Environment)
	if f.Check.Err != nil {
		return flowi.SecretMoved{}, f.Check.Err
	}
	return flowi.SecretMoved{Secret: m.Secret, Environment: m.Environment, Reference: "{{secret." + m.Secret + "}}"}, nil
}

// VariableReads answers with Reads.
func (f *Backend) VariableReads(model.ID) ([]flowi.VariableRead, error) {
	f.record("VariableReads")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Reads, nil
}

// SecretUses answers with Uses.
func (f *Backend) SecretUses() map[string][]flowi.SecretUse {
	f.record("SecretUses")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Uses
}

func (f *Backend) HoldSecret(env, name, value string) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Held == nil {
		f.Held = map[string]string{}
	}
	f.Held[env+"/"+name] = value
}

func (f *Backend) HeldSecret(env, name string) (string, bool) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	v, ok := f.Held[env+"/"+name]
	return v, ok
}

func (f *Backend) ReleaseSecret(env, name string) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	delete(f.Held, env+"/"+name)
}

// SaveHeldSecret declares the secret as DeclareSecret does and forgets the held value.
func (f *Backend) SaveHeldSecret(env, name, into, as string) error {
	value, _ := f.HeldSecret(env, name)
	if err := f.DeclareSecret(into, as, value); err != nil {
		return err
	}
	f.ReleaseSecret(env, name)
	return nil
}
