// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"slices"

	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/model"
)

// MoveToSecret is what "Move to secrets" asks for: one value a review flagged in a request, and where to keep it.
type MoveToSecret struct {
	Collection model.ID
	Request    model.ID
	// Version is the request version the value is in (its label), List the list of that version that holds it ("Headers",
	// "Query", "Form" or "Variables": changes.MovableLists) and Name the row's name. They are the fields of changes.Finding.
	Version string
	List    string
	Name    string
	// Secret is the name the secret gets; "" is changes.SecretName(Name).
	Secret string
	// Environment is the environment whose vault entry holds the value.
	Environment string
}

// SecretMoved says what MoveToSecret did.
type SecretMoved struct {
	Secret      string
	Environment string
	// Reference is what the file says now in place of the value.
	Reference string
}

// MoveValueToSecret takes the value of a flagged row out of a request's file and keeps it in the vault: the secret is
// declared in the environment (its file gains the declaration, never the value), the value is stored in the vault, and the
// row says {{secret.name}} instead ("Bearer {{secret.name}}" when the value had a scheme in front). It reads the value from
// the request as it is now, and refuses when it no longer looks like a credential (it was edited since the review), when the
// request's file changed since it was read, when a secret of that name already holds a value, or when the vault is locked:
// in each case nothing is changed in the file.
//
// This writes the request's file and the vault, and nothing else: it never stages, commits or reverts, and the review stays a
// read of what differs from the last commit.
//
// Before: a flagged credential came with the advice to move it to the vault by hand: find the file, make the secret,
// type the value again, replace the text.
func (fa Secrets) MoveValueToSecret(m MoveToSecret) (SecretMoved, error) {
	w := fa.w

	if !slices.Contains(changes.MovableLists(), m.List) {
		return SecretMoved{}, fmt.Errorf("this value is not in a header, a query parameter, a form field or a variable of the request, so it has to be moved by hand")
	}
	secret := m.Secret
	if secret == "" {
		secret = changes.SecretName(m.Name)
	}
	t := RequestTarget{Collection: m.Collection, Request: m.Request}
	_, req, err := w.requestFor(t)
	if err != nil {
		return SecretMoved{}, err
	}
	req.Versions = slices.Clone(req.Versions) // the copy is edited: the workspace's own rows must stay as they are
	rows, ok := rowsOf(&req, m.Version, m.List)
	if !ok {
		return SecretMoved{}, fmt.Errorf("the request has no version %q, so the value cannot be found: review the changes again", m.Version)
	}
	at := slices.IndexFunc(*rows, func(kv model.KeyValue) bool { return kv.Key == m.Name && changes.StillFlagged(kv.Key, kv.Value) })
	if at < 0 {
		return SecretMoved{}, fmt.Errorf("%s is no longer a value that looks like a credential in this request: it changed since the review, so review the changes again", m.Name)
	}
	scheme, value := changes.AuthScheme((*rows)[at].Value)
	if err := w.checkSecretFree(m.Environment, secret); err != nil {
		return SecretMoved{}, err
	}
	sum, err := w.sumOf(req.File)
	if err != nil {
		return SecretMoved{}, err
	}
	ref := "{{secret." + secret + "}}"
	// The vault first, the file after: a failure between them leaves the value stored and the file as it was, and never a
	// file that no longer holds the value with the value nowhere.
	if err := w.Secrets().Declare(m.Environment, secret, value); err != nil {
		return SecretMoved{}, fmt.Errorf("storing the value as the secret %s: %w", secret, err)
	}
	(*rows)[at].Value = scheme + ref
	if err := w.Requests().Save(t, req, SaveOptions{Expect: sum}); err != nil {
		return SecretMoved{}, fmt.Errorf("the value is stored as the secret %s in %s, but the request could not be changed to read it: %w", secret, m.Environment, err)
	}
	return SecretMoved{Secret: secret, Environment: m.Environment, Reference: scheme + ref}, nil
}

// checkSecretFree says the secret can be made in env: the environment exists, and no secret or variable of that name is
// there with a value that this would replace.
func (w *Workspace) checkSecretFree(env, secret string) error {
	envs := w.Environments().List()
	i := slices.IndexFunc(envs, func(e model.Environment) bool { return e.Name == env })
	if i < 0 {
		return w.envNotInWorkspace(env)
	}
	if j := slices.IndexFunc(envs[i].Vars, func(v model.EnvVar) bool { return v.Name == secret }); j >= 0 && !envs[i].Vars[j].Secret {
		return fmt.Errorf("%q is a plain variable of the environment %q: pick another name for the secret", secret, env)
	}
	infos, err := w.Secrets().List()
	if err != nil {
		return err // a locked vault: nothing can be stored, and nothing has been changed
	}
	if slices.ContainsFunc(infos, func(s SecretInfo) bool { return s.Environment == env && s.Name == secret && (s.Set || s.Override) }) {
		return fmt.Errorf("a secret called %q already has a value in %q: pick another name, so that value is not replaced", secret, env)
	}
	return nil
}

// rowsOf is the rows of a list of a request version, by the label of the version ("" is the first).
func rowsOf(r *model.Request, version, list string) (*[]model.KeyValue, bool) {
	i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return version == "" || v.Label == version })
	if i < 0 {
		return nil, false
	}
	v := &r.Versions[i]
	var rows *[]model.KeyValue
	switch list {
	case "Headers":
		rows = &v.Headers
	case "Query":
		rows = &v.Query
	case "Form":
		rows = &v.Body.Form
	case "Variables":
		rows = &v.Variables
	default:
		return nil, false
	}
	*rows = slices.Clone(*rows)
	return rows, true
}
