// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"fmt"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// The states of a name on the Variables tab.
const (
	nameOK        = "ok"
	nameUndefined = "undefined" // read, but nothing defines it under the selected environment
	nameUnused    = "unused"    // defined, but nothing in this collection reads it
	nameNoEnv     = "no-environment"
)

// PageUse is a request, flow or authentication that reads a name.
type PageUse struct {
	Kind string `json:"kind"` // request, flow or auth
	Name string `json:"name"`
}

// PageName is one configured value the collection declares or reads, and what it comes to under the selected
// environment.
type PageName struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"` // collection_var, env or secret: what the template writes before the name
	Kind      string `json:"kind"`      // the same, in words
	// Value is what a send would read, "" for a secret and for a name nothing defines.
	Value  string `json:"value"`
	Source string `json:"source"` // where Value comes from: the collection, an environment, or "" when nothing does
	Secret bool   `json:"secret"`
	// Overrides are the environments that set a collection variable again.
	Overrides   []PageEnvValue `json:"overrides"`
	Uses        []PageUse      `json:"uses"`
	State       string         `json:"state"`
	Note        string         `json:"note"` // why the state is not ok, in a sentence
	Description string         `json:"description"`
}

// PageVariables answers "what does each name come to?" for one environment.
type PageVariables struct {
	Environment string     `json:"environment"` // the environment the values are under, "" for none
	Names       []PageName `json:"names"`
}

// VariableTable lists every configured value the collection declares or reads, with the value each has under the
// environment (""  for none), where it comes from, and what reads it.
func (s *CollectionService) VariableTable(collection, env string) (PageVariables, error) {
	id := model.ID(collection)
	for _, c := range s.app.backend.Collections() {
		if c.Manifest.ID != id {
			continue
		}
		reads, err := s.app.backend.VariableReads(id)
		if err != nil {
			return PageVariables{}, fmt.Errorf("reading what %s uses: %w", c.Manifest.Name, err)
		}
		return variableTableOf(c, reads, s.app.backend.Environments(), env), nil
	}
	return PageVariables{}, fmt.Errorf("collection %q is not in the workspace", collection)
}

// variableTableOf is the table of names. A collection variable is overridden by an environment variable of the same
// name; an environment variable is read from the environment and the ones it extends; a secret is read from the
// environment itself, because a secret's value is kept under the environment that declares it.
func variableTableOf(c model.Collection, reads []flowi.VariableRead, envs []model.Environment, env string) PageVariables {
	out := PageVariables{Environment: env, Names: []PageName{}}
	var chain []model.Environment // the environment and the ones it extends, base first
	missing := ""
	if env != "" {
		var err error
		if chain, err = model.EnvironmentChain(envs, env); err != nil {
			chain, missing = nil, fmt.Sprintf("The environment %q is not in the workspace.", env)
		}
	}
	// What the selected environment gives, as the engine lays it out: each environment of the chain, base first, sets
	// its plain variables over the ones before it; a secret counts only for the selected environment itself.
	type given struct {
		v    model.EnvVar
		from string
	}
	values, secrets := map[string]given{}, map[string]given{}
	for _, e := range chain {
		for _, v := range e.Vars {
			if v.Secret {
				if e.Name == env {
					secrets[v.Name] = given{v, e.Name}
					delete(values, v.Name)
				}
				continue
			}
			values[v.Name] = given{v, e.Name}
			delete(secrets, v.Name)
		}
	}
	usesOf := func(ns, name string) (uses []PageUse, guarded bool) {
		guarded = true
		for _, r := range reads {
			if r.Namespace == ns && r.Name == name {
				uses = append(uses, PageUse{Kind: r.Kind, Name: r.Owner})
				guarded = guarded && r.Guarded
			}
		}
		return uses, guarded && len(uses) > 0
	}
	// notDefined words why nothing defines a name under the environment.
	notDefined := func(n *PageName, guarded bool, what string) {
		switch {
		case missing != "":
			n.State, n.Note = nameUndefined, missing
		case env == "":
			n.State, n.Note = nameNoEnv, "No environment is selected, so there is no value to read."
		case guarded:
			n.State, n.Note = nameOK, fmt.Sprintf("%s in %s; every read has a default (??).", what, env)
		default:
			n.State, n.Note = nameUndefined, fmt.Sprintf("%s in %s, so a send that reads it fails.", what, env)
		}
	}

	declared := map[string]bool{}
	for _, v := range c.Manifest.Variables {
		declared[v.Key] = true
		n := PageName{Name: v.Key, Namespace: flowi.ReadCollection, Kind: "Collection variable", Value: v.Value, Source: "the collection", Description: v.Description, Overrides: []PageEnvValue{}}
		for _, e := range envs {
			for _, ev := range e.Vars {
				if ev.Name == v.Key {
					val := PageEnvValue{Env: e.Name, Value: ev.Value, Secret: ev.Secret}
					if ev.Secret {
						val.Value = ""
					}
					n.Overrides = append(n.Overrides, val)
				}
			}
		}
		if g, ok := values[v.Key]; ok { // an environment variable of the same name replaces it; a secret does not
			n.Value, n.Source = g.v.Value, g.from
		}
		n.Uses, _ = usesOf(flowi.ReadCollection, v.Key)
		n.State = nameOK
		if len(n.Uses) == 0 {
			n.State, n.Note = nameUnused, "Nothing in this collection reads it."
		}
		out.Names = append(out.Names, n)
	}
	// A collection variable that is read and not declared can never have a value.
	for _, name := range readNames(reads, flowi.ReadCollection) {
		if declared[name] {
			continue
		}
		n := PageName{Name: name, Namespace: flowi.ReadCollection, Kind: "Collection variable", Overrides: []PageEnvValue{}}
		var guarded bool
		n.Uses, guarded = usesOf(flowi.ReadCollection, name)
		n.State, n.Note = nameOK, "The collection does not declare it (variables: in flowi.yaml); every read has a default (??)."
		if !guarded {
			n.State, n.Note = nameUndefined, "The collection does not declare it (variables: in flowi.yaml), so a send that reads it fails."
		}
		out.Names = append(out.Names, n)
	}
	for _, ns := range []struct{ ns, kind string }{{flowi.ReadEnv, "Environment variable"}, {flowi.ReadSecret, "Secret"}} {
		for _, name := range readNames(reads, ns.ns) {
			n := PageName{Name: name, Namespace: ns.ns, Kind: ns.kind, Overrides: []PageEnvValue{}}
			var guarded bool
			n.Uses, guarded = usesOf(ns.ns, name)
			var g given
			var ok bool
			if ns.ns == flowi.ReadSecret {
				g, ok = secrets[name]
			} else {
				g, ok = values[name]
			}
			switch {
			case ok:
				n.State, n.Source, n.Secret = nameOK, g.from, ns.ns == flowi.ReadSecret
				if ns.ns != flowi.ReadSecret {
					n.Value = g.v.Value
				}
			case ns.ns == flowi.ReadSecret:
				notDefined(&n, guarded, "Not declared")
			default:
				notDefined(&n, guarded, "Not set")
			}
			out.Names = append(out.Names, n)
		}
	}
	return out
}

// readNames are the names read in a namespace, sorted and without repeats.
func readNames(reads []flowi.VariableRead, ns string) []string {
	var names []string
	for _, r := range reads {
		if r.Namespace == ns && !slices.Contains(names, r.Name) {
			names = append(names, r.Name)
		}
	}
	slices.SortFunc(names, cmp.Compare[string])
	return names
}
