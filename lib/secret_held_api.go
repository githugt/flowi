// SPDX-License-Identifier: Apache-2.0

package flowi

import "fmt"

// A held secret is a value the person gave (a password in a pasted command) that is not stored yet. It is kept in
// memory until the workspace is closed or the value is saved or released, is never written to a file, and is used by a
// send as {{secret.name}} when the vault has no value under that name. It is masked as any secret is.

type heldKey struct{ env, name string }

// Hold keeps value for the secret name of environment env ("" when no environment is selected) in memory.
func (fa Secrets) Hold(env, name, value string) { fa.w.held.Store(heldKey{env, name}, value) }

// HeldValue is the value held for the secret name of environment env, for its owner to show on request.
func (fa Secrets) HeldValue(env, name string) (string, bool) { return fa.w.heldSecret(env, name) }

// Release forgets a held value.
func (fa Secrets) Release(env, name string) { fa.w.held.Delete(heldKey{env, name}) }

// SaveHeld stores the value held for the secret name of environment env as the secret as of environment into,
// declaring it there when it is not yet, and forgets the held one.
func (fa Secrets) SaveHeld(env, name, into, as string) error {
	value, ok := fa.w.heldSecret(env, name)
	if !ok {
		return fmt.Errorf("no value is held for the secret %s", name)
	}
	if err := fa.Declare(into, as, value); err != nil {
		return err
	}
	fa.Release(env, name)
	return nil
}

func (w *Workspace) heldSecret(env, name string) (string, bool) {
	v, ok := w.held.Load(heldKey{env, name})
	if !ok {
		return "", false
	}
	value, ok := v.(string)
	return value, ok
}
