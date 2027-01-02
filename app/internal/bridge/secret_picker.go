// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// What the secret picker asks of Go: how each environment stands for a name, what a field holds, and storing the
// values it was given. A value only ever travels from the window to the vault.

// SecretPlaceView is one environment's standing for a secret's name.
type SecretPlaceView struct {
	Environment string `json:"environment"`
	Colour      string `json:"colour"`
	// State is stored, overridden, provider, empty, absent, plain, or "unknown" when the vault cannot be read.
	State  string `json:"state"`
	Unused bool   `json:"unused"` // the environment is for collections that do not read it
}

// SecretFieldView is what a field that can hold a credential holds.
type SecretFieldView struct {
	Kind    string            `json:"kind"`    // "", plain or secret
	Prefix  string            `json:"prefix"`  // an authorization scheme in front, such as "Bearer "
	Literal string            `json:"literal"` // the typed text, when plain
	Name    string            `json:"name"`    // the secret's name, when secret
	Places  []SecretPlaceView `json:"places"`  // its standing, when secret
}

// SecretValueView is a value for one environment.
type SecretValueView struct {
	Environment string `json:"environment"`
	Value       string `json:"value"`
}

// Places says, for every environment, whether the secret called name has a value there.
func (s *SecretsService) Places(name string) []SecretPlaceView {
	infos, err := s.app.backend.Secrets()
	out := []SecretPlaceView{}
	var cols []model.Collection
	s.app.actor.Do(func() { cols = s.app.workspace.Collections() })
	for _, p := range vm.SecretPlaces(strings.TrimSpace(name), s.app.backend.Environments(), infos, namesInUse(cols)) {
		if err != nil && p.State == vm.PlaceEmpty {
			p.State = "unknown"
		}
		out = append(out, SecretPlaceView{Environment: p.Environment, Colour: p.Colour, State: p.State, Unused: p.Unused})
	}
	return out
}

// Field reads value for the line under a field: plain text that is saved as typed, or the secret it reads and where
// that has a value. name is the header or parameter holding it: plain text under a name that carries no credential is
// nothing to remark on. It is "" for a field that is there for a credential.
func (s *SecretsService) Field(name, value string) SecretFieldView {
	f := vm.ReadSecretField(value)
	if name != "" && f.Kind == vm.FieldPlain && !importers.SensitiveHeader(name) {
		f = vm.SecretField{}
	}
	v := SecretFieldView{Kind: f.Kind, Prefix: f.Prefix, Literal: f.Literal, Name: f.Name, Places: []SecretPlaceView{}}
	if f.Kind == vm.FieldSecret {
		v.Places = s.Places(f.Name)
	}
	return v
}

// Suggest is the name to offer for a credential typed into field of the thing called context.
func (s *SecretsService) Suggest(context, field string) string {
	return vm.SuggestSecretName(context, field)
}

// Keep stores each value as the secret name of its environment, declaring it there when it is not one. An
// environment that is not listed is left as it is, so a value never reaches one the person did not pick. It answers
// "" when done, or what went wrong and which environments were stored before that.
func (s *SecretsService) Keep(name string, values []SecretValueView) string {
	if !vm.ValidSecretName(name) {
		return "A secret name is letters, digits, _ and -, and starts with a letter or _."
	}
	var stored []string
	defer func() {
		if len(stored) > 0 {
			s.app.actor.Do(s.app.workspace.Load) // nothing watches the environments directory
		}
	}()
	for _, v := range values {
		if v.Value == "" {
			continue
		}
		if problem := s.Declare(v.Environment, name, v.Value); problem != "" {
			if len(stored) > 0 {
				problem = "Stored in " + strings.Join(stored, ", ") + ". Not in " + v.Environment + ": " + problem
			}
			return problem
		}
		stored = append(stored, v.Environment)
	}
	return ""
}

// PlainSecretView is a credential typed into a request that saving would write into its file.
type PlainSecretView struct {
	ID        string `json:"id"`
	Field     string `json:"field"`
	Use       string `json:"use"`
	Prefix    string `json:"prefix"`
	Literal   string `json:"literal"`
	Suggested string `json:"suggested"`
}

// PlainSecrets lists the credentials typed into the request that its file does not hold yet. A try-out request has
// no file of its own, so all of its are listed.
func (s *RequestService) PlainSecrets(node string) []PlainSecretView {
	out := []PlainSecretView{}
	s.with(node, func(o *openRequest) {
		saved := o.req.Saved()
		if s.app.workspace.InScratch(node) {
			saved = model.RequestVersion{}
		}
		for _, p := range vm.PlainSecrets(o.req.Current(), saved) {
			out = append(out, PlainSecretView{ID: p.ID, Field: p.Field, Use: p.Use, Prefix: p.Prefix, Literal: p.Literal, Suggested: vm.SuggestSecretName(o.req.Draft().Name, p.Field)})
		}
	})
	return out
}

// ReplaceCredential writes text where the credential id of PlainSecrets was typed, keeping a scheme in front of it:
// the {{secret.name}} it is kept under, or the plain value as the person changed it.
func (s *RequestService) ReplaceCredential(node, id, text string) error {
	replaced := false
	s.with(node, func(o *openRequest) {
		o.req.Edit(func(v *model.RequestVersion) { replaced = vm.WithSecretRef(v, id, text) })
	})
	if !replaced {
		return errors.New("the value is no longer there: it changed while the question was open")
	}
	return nil
}
