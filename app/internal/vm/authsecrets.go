// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// AuthLiteral is a credential parameter of an authentication that holds plain text instead of a {{secret.name}}
// template: saved as it is, the credential would be written into the collection's file.
type AuthLiteral struct {
	Field     string // the parameter: value, password, client_secret…
	Suggested string // a secret name to keep it under, made from the authentication's name and the parameter
}

// AuthMissing is a {{secret.name}} an authentication reads that has no value in the environment.
type AuthMissing struct {
	Field    string
	Secret   string
	Declared bool // the environment declares the secret and only the value is missing
}

var repeatedUnderscores = regexp.MustCompile(`_+`)

var secretNameRule = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// ValidSecretName says whether name can be a secret's name: {{secret.name}} reads it back.
func ValidSecretName(name string) bool { return secretNameRule.MatchString(name) }

// SuggestSecretName is the name to offer for a credential: the authentication's name and the parameter, lower case
// with an underscore between the words ("partner key" and "value" give partner_key_value).
func SuggestSecretName(authName, field string) string {
	name := repeatedUnderscores.ReplaceAllString(importers.SecretName(authName+"_"+field), "_")
	if name == "" || !ValidSecretName(name) {
		return "secret_" + importers.SecretName(field) // a name that starts with a digit
	}
	return name
}

// AuthLiterals lists the credential parameters of a scheme that hold text typed in directly, in the order the form
// shows them. Which parameters are credentials is model.AuthSecretParams; an empty value and one that is a template
// (it holds {{…}}) are not literals.
// Before: Save wrote a key typed into the API key's value straight into the file, and never said so.
func AuthLiterals(authName, authType string, values map[string]string) []AuthLiteral {
	secret := model.AuthSecretParams(authType)
	var out []AuthLiteral
	for _, field := range model.AuthParams(authType) {
		v := values[field]
		if slices.Contains(secret, field) && strings.TrimSpace(v) != "" && !strings.Contains(v, "{{") {
			out = append(out, AuthLiteral{Field: field, Suggested: SuggestSecretName(authName, field)})
		}
	}
	return out
}

// MissingAuthSecrets lists the {{secret.name}} the values read that the environment does not hold: not declared in it,
// or declared with no value stored (a value in FLOWI_SECRET_… counts). Each secret is listed once, with the first
// parameter that reads it. The templates are read as the engine reads them.
// Before: the form suggested {{secret.value}} and nothing said that no such secret existed, so the send failed later.
func MissingAuthSecrets(authType string, values map[string]string, env string, infos []flowi.SecretInfo) []AuthMissing {
	if env == "" {
		return nil
	}
	fields := model.AuthParams(authType)
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if !slices.Contains(fields, name) {
			fields = append(fields, name)
		}
	}
	var out []AuthMissing
	seen := map[string]bool{}
	for _, field := range fields {
		refs, err := template.References(values[field], false)
		if err != nil {
			continue // a template that does not parse is a problem validation reports
		}
		for _, ref := range refs {
			if len(ref.Path) < 2 || ref.Path[0] != "secret" || seen[ref.Path[1]] {
				continue
			}
			seen[ref.Path[1]] = true
			declared, stored := secretState(infos, env, ref.Path[1])
			if !stored {
				out = append(out, AuthMissing{Field: field, Secret: ref.Path[1], Declared: declared})
			}
		}
	}
	return out
}

func secretState(infos []flowi.SecretInfo, env, name string) (declared, stored bool) {
	for _, i := range infos {
		if i.Environment == env && i.Name == name {
			return true, i.Set || i.Override
		}
	}
	return false, false
}
