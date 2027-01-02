// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"regexp"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// How an environment stands for a secret's name.
const (
	PlaceStored     = "stored"     // the vault holds a value
	PlaceOverridden = "overridden" // FLOWI_SECRET_<ENV>_<NAME> gives it
	PlaceProvider   = "provider"   // an external provider gives it
	PlaceEmpty      = "empty"      // declared, with no value
	PlaceAbsent     = "absent"     // not declared
	PlacePlain      = "plain"      // a plain variable has the name, so it cannot be a secret there
)

// SecretPlace is one environment's standing for a secret's name.
type SecretPlace struct {
	Environment string
	Colour      string
	State       string
	// Unused says the environment is for collections that do not read the secret, so its lack is nothing to warn about.
	Unused bool
}

// SecretPlaces says, for every environment, whether the secret called name has a value there.
func SecretPlaces(name string, envs []model.Environment, infos []flowi.SecretInfo, used []CollectionNames) []SecretPlace {
	out := make([]SecretPlace, 0, len(envs))
	for _, e := range envs {
		p := SecretPlace{Environment: e.Name, Colour: e.Colour, State: PlaceAbsent}
		if names := NamesOf(used); slices.Contains(names, "secret."+name) {
			p.Unused = !slices.Contains(NamesOf(ServedBy(DefinedNames(envs, e), used)), "secret."+name)
		}
		if i := slices.IndexFunc(e.Vars, func(v model.EnvVar) bool { return v.Name == name }); i >= 0 {
			switch v := e.Vars[i]; {
			case !v.Secret:
				p.State = PlacePlain
			case v.Provider != "":
				p.State = PlaceProvider
			default:
				p.State = PlaceEmpty
			}
		}
		for _, s := range infos {
			if s.Environment != e.Name || s.Name != name {
				continue
			}
			switch {
			case s.Override:
				p.State = PlaceOverridden
			case s.Set && p.State != PlaceProvider:
				p.State = PlaceStored
			}
		}
		out = append(out, p)
	}
	return out
}

// What a field that can hold a credential holds.
const (
	FieldNone   = ""       // nothing, or a template that reads something other than a secret
	FieldPlain  = "plain"  // text typed in, saved in the file as it is
	FieldSecret = "secret" // a {{secret.name}}
)

// SecretField is a field's value, read for the secret picker. Prefix is an authorization scheme in front
// ("Bearer "), which is not part of the secret.
type SecretField struct {
	Kind    string
	Prefix  string
	Literal string // the text to keep, when Kind is FieldPlain
	Name    string // the secret's name, when Kind is FieldSecret
}

var secretRef = regexp.MustCompile(`\{\{\s*secret\.([A-Za-z0-9_.-]+)\s*\}\}`)

var schemeInFront = regexp.MustCompile(`(?i)^(bearer|basic|token|digest|apikey|geniekey)\s+`)

// ReadSecretField says what value holds.
func ReadSecretField(value string) SecretField {
	f := SecretField{Prefix: schemeInFront.FindString(value)}
	rest := value[len(f.Prefix):]
	if m := secretRef.FindStringSubmatch(rest); m != nil {
		f.Kind, f.Name = FieldSecret, m[1]
		return f
	}
	switch strings.ToLower(strings.TrimSpace(rest)) {
	case "", "bearer", "basic", "digest", "token", "true", "false":
		return SecretField{}
	}
	if strings.Contains(rest, "{{") {
		return SecretField{}
	}
	f.Kind, f.Literal = FieldPlain, rest
	return f
}

// PlainSecret is a credential typed into a request, which saving would write into its file.
type PlainSecret struct {
	// ID says where it is, for WithSecretRef.
	ID string
	// Field is the header, parameter or option that holds it, and Use says so in words.
	Field   string
	Use     string
	Prefix  string
	Literal string
}

// urlPassword finds the password of a connection URL's user:password@.
var urlPassword = regexp.MustCompile(`(?s)^(\s*[a-zA-Z][a-zA-Z0-9+.-]*://[^/@\s:]*:)([^@\s/]+)(@.*)$`)

// requestField is one place of a request version that can hold a credential.
type requestField struct {
	id, field, use string
	value          *string
	isURL          bool
}

// requestFields lists v's places for a credential, pointing into v.
func requestFields(v *model.RequestVersion) []requestField {
	var out []requestField
	rows := func(list, word string, kvs []model.KeyValue, named func(string) bool) {
		for i := range kvs {
			if key := kvs[i].Key; named(key) {
				out = append(out, requestField{id: list + ":" + key, field: key, use: word + " " + key, value: &kvs[i].Value})
			}
		}
	}
	address := func(id, use string, value *string) {
		out = append(out, requestField{id: id, field: "password", use: use, value: value, isURL: true})
	}
	address("url", "Password in the address", &v.URL)
	rows("header", "Header", v.Headers, importers.SensitiveHeader)
	rows("query", "Query parameter", v.Query, importers.SensitiveHeader)
	rows("form", "Form field", v.Body.Form, importers.SensitiveHeader)
	rows("variable", "Variable", v.Variables, importers.SensitiveHeader)
	if v.Auth != nil {
		secret := model.AuthSecretParams(v.Auth.Type)
		rows("auth", "Authentication", v.Auth.Params, func(name string) bool { return slices.Contains(secret, name) })
	}
	if a := v.Async; a != nil {
		address("async-server", "Password in the server address", &a.Server)
		names := model.AsyncCredentials(a.Protocol)
		rows("credential", "Credential", a.Binding, func(name string) bool { return slices.Contains(names, name) && importers.SensitiveHeader(name) })
		if a.Send != nil {
			rows("message-header", "Message header", a.Send.Headers, importers.SensitiveHeader)
		}
	}
	if v.GRPC != nil {
		address("grpc-server", "Password in the server address", &v.GRPC.Server)
	}
	if v.Dataset != nil {
		address("dataset-server", "Password in the connection string", &v.Dataset.Server)
	}
	return out
}

// read is the credential typed into the field, if one is.
func (f requestField) read() (SecretField, bool) {
	if f.isURL {
		m := urlPassword.FindStringSubmatch(*f.value)
		if m == nil || strings.Contains(m[2], "{{") {
			return SecretField{}, false
		}
		return SecretField{Kind: FieldPlain, Literal: m[2]}, true
	}
	read := ReadSecretField(*f.value)
	return read, read.Kind == FieldPlain
}

// PlainSecrets lists the credentials typed into draft that saved does not hold already: what this save would write
// into the file for the first time, or changed. One already in the file was kept as it is before, and is not asked
// about again.
func PlainSecrets(draft, saved model.RequestVersion) []PlainSecret {
	before := map[string]bool{}
	for _, f := range requestFields(&saved) {
		if read, ok := f.read(); ok {
			before[f.id+"\x00"+read.Literal] = true
		}
	}
	var out []PlainSecret
	for _, f := range requestFields(&draft) {
		read, ok := f.read()
		if !ok || before[f.id+"\x00"+read.Literal] {
			continue
		}
		out = append(out, PlainSecret{ID: f.id, Field: f.field, Use: f.use, Prefix: read.Prefix, Literal: read.Literal})
	}
	return out
}

// WithSecretRef writes reference ({{secret.name}}) in the place of the credential typed at id, keeping a scheme in
// front of it. It changes a copy of v's rows, never the ones v shares, and says whether the credential was there.
func WithSecretRef(v *model.RequestVersion, id, reference string) bool {
	v.Headers, v.Query, v.Variables = slices.Clone(v.Headers), slices.Clone(v.Query), slices.Clone(v.Variables)
	v.Body.Form = slices.Clone(v.Body.Form)
	if v.Auth != nil {
		a := *v.Auth
		a.Params = slices.Clone(a.Params)
		v.Auth = &a
	}
	if v.Async != nil {
		a := *v.Async
		a.Binding = slices.Clone(a.Binding)
		if a.Send != nil {
			s := *a.Send
			s.Headers = slices.Clone(s.Headers)
			a.Send = &s
		}
		v.Async = &a
	}
	if v.GRPC != nil {
		g := *v.GRPC
		v.GRPC = &g
	}
	if v.Dataset != nil {
		d := *v.Dataset
		v.Dataset = &d
	}
	for _, f := range requestFields(v) {
		if f.id != id {
			continue
		}
		read, ok := f.read()
		if !ok {
			continue // a second row of the same name may hold it
		}
		if f.isURL {
			m := urlPassword.FindStringSubmatch(*f.value)
			*f.value = m[1] + reference + m[3]
		} else {
			*f.value = read.Prefix + reference
		}
		return true
	}
	return false
}
