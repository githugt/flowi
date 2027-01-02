// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
)

// specSetUp plans the environment and the authentications an OpenAPI document gives, and says what they are. One the
// workspace or the collection already has is left as it is.
func (w *Workspace) specSetUp(c model.Collection, r openapi.Result, source string, files map[string][]byte) ([]ImportSetUp, error) {
	env := model.Environment{Meta: model.Meta{Name: cmp.Or(importers.FileName(strings.ToLower(r.Title)), importers.FileName(source), "api")}}
	var out []ImportSetUp
	if r.Server != "" {
		env.Vars = append(env.Vars, model.EnvVar{Name: "base_url", Value: r.Server})
	}
	for _, name := range r.Secrets {
		if !slices.ContainsFunc(env.Vars, func(v model.EnvVar) bool { return v.Name == name }) {
			env.Vars = append(env.Vars, model.EnvVar{Name: name, Secret: true})
		}
	}
	exists := slices.ContainsFunc(w.Environments().List(), func(e model.Environment) bool { return e.Name == env.Name })
	if len(env.Vars) > 0 && !exists {
		if err := w.planEnvironment(env, files); err != nil {
			return nil, err
		}
		if r.Server != "" {
			out = append(out, ImportSetUp{Label: "Environment", Name: env.Name, Text: "base_url = " + r.Server})
		}
	}
	var auths []model.NamedAuth
	for i, a := range r.Auths {
		if slices.ContainsFunc(c.Auths, func(have model.NamedAuth) bool { return have.Name == a.Name }) {
			continue
		}
		auths = append(auths, a)
		item := ImportSetUp{Label: "Auth", Name: a.Name, Text: authText(a.Auth)}
		if !exists {
			item.Secret, item.Environment = r.Secrets[i], env.Name
		}
		out = append(out, item)
	}
	if _, err := w.planAuths(c, auths, files); err != nil {
		return nil, err
	}
	return out, nil
}

// authText says in words what an authentication an import wrote sends.
func authText(a model.Auth) string {
	param := func(key string) string {
		i := slices.IndexFunc(a.Params, func(kv model.KeyValue) bool { return kv.Key == key })
		if i < 0 {
			return ""
		}
		return a.Params[i].Value
	}
	secret := func(value string) string {
		_, rest, _ := strings.Cut(value, "{{secret.")
		name, _, _ := strings.Cut(rest, "}}")
		return name
	}
	switch a.Type {
	case model.AuthBasic:
		return "a user name and the secret " + secret(param("password"))
	case model.AuthAPIKey:
		if param("name") == "Authorization" {
			return "a bearer token from the secret " + secret(param("value"))
		}
		return param("in") + " " + param("name") + " from the secret " + secret(param("value"))
	}
	return a.Type
}

// resultSetUp says what another tool's document sets up besides its requests: its environments, and the values its
// requests pass on to each other.
func resultSetUp(r importers.Result) []ImportSetUp {
	var out []ImportSetUp
	for _, env := range r.Environments {
		var names []string
		for _, v := range env.Vars {
			if v.Secret {
				names = append(names, "secret "+v.Name)
			} else {
				names = append(names, v.Name)
			}
		}
		out = append(out, ImportSetUp{Label: "Environment", Name: importers.FileName(env.Name), Text: strings.Join(names, ", ")})
	}
	// Each version as text, to find who reads a name: {{name}} in any of its fields.
	texts := make([]string, len(r.Requests))
	for i, req := range r.Requests {
		data, err := json.Marshal(req.Versions)
		if err == nil {
			texts[i] = string(data)
		}
	}
	said := map[string]bool{}
	for i, req := range r.Requests {
		for _, v := range req.Versions {
			for _, e := range v.Extract {
				if e.Keep == "" || e.Keep == model.KeepRequest || said[e.Name] {
					continue
				}
				var readers []string
				for j, other := range r.Requests {
					if j != i && strings.Contains(texts[j], "{{"+e.Name+"}}") {
						readers = append(readers, cmp.Or(other.Name, other.Path))
					}
				}
				if len(readers) == 0 {
					continue
				}
				said[e.Name] = true
				out = append(out, ImportSetUp{Name: e.Name, Text: "taken by " + cmp.Or(req.Name, req.Path) + ", kept for the collection, read by " + joinSome(readers)})
			}
		}
	}
	return out
}

// joinSome names up to three of a list and counts the rest.
func joinSome(names []string) string {
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + " and " + strconv.Itoa(len(names)-3) + " more"
	}
	if len(names) > 1 {
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	return strings.Join(names, "")
}
