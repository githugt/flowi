// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// The states of a name in a VariableTable.
const (
	NameOK        = "ok"
	NameUndefined = "undefined" // read, but nothing defines it under the selected environment
	NameUnused    = "unused"    // defined, but nothing in this collection reads it
	NameNoEnv     = "no-environment"
)

// VariableUse is a request, flow or authentication that reads a name.
type VariableUse struct {
	Kind string // UseRequest, UseFlow or UseAuth
	Name string
}

// VariableOverride is the value an environment gives a name the collection declares.
type VariableOverride struct {
	Env    string
	Value  string // "" for a secret
	Secret bool
}

// VariableName is one configured value the collection declares or reads, and what it comes to under an environment.
type VariableName struct {
	Name      string
	Namespace string // ReadCollection, ReadEnv or ReadSecret: what the template writes before the name
	Kind      string // the same, in words
	// Value is what a send would read, "" for a secret and for a name nothing defines.
	Value  string
	Source string // where Value comes from: the collection, an environment, or "" when nothing does
	Secret bool
	// Overrides are the environments that set a collection variable again.
	Overrides   []VariableOverride
	Uses        []VariableUse
	State       string
	Note        string // why the state is not ok, in a sentence
	Description string
}

// VariableTable answers "what does each name come to?" for one environment.
type VariableTable struct {
	Environment string // the environment the values are under, "" for none
	Names       []VariableName
}

// VariableTableOf is the table of names. A collection variable is overridden by an environment variable of the same
// name; an environment variable is read from the environment and the ones it extends; a secret is read from the
// environment itself, because a secret's value is kept under the environment that declares it.
func VariableTableOf(c model.Collection, reads []VariableRead, envs []model.Environment, env string) VariableTable {
	out := VariableTable{Environment: env, Names: []VariableName{}}
	// What the selected environment gives is the engine's own layering (engine.EnvironmentLayout): each environment of
	// the chain, base first, sets its plain variables over the ones before it, and a secret counts only for the
	// selected environment itself.
	var layout map[string]engine.EnvGiven
	missing := ""
	if env != "" {
		var err error
		if layout, err = engine.EnvironmentLayout(envs, env); err != nil {
			layout = nil
			missing = fmt.Sprintf("The environment %q is not in the workspace.", env)
		}
	}
	// given finds the plain variable (or, with secret, the secret) of that name the environment gives.
	given := func(name string, secret bool) (engine.EnvGiven, bool) {
		g, ok := layout[name]
		return g, ok && g.Var.Secret == secret
	}
	usesOf := func(ns, name string) (uses []VariableUse, guarded bool) {
		guarded = true
		for _, r := range reads {
			if r.Namespace == ns && r.Name == name {
				uses = append(uses, VariableUse{Kind: r.Kind, Name: r.Owner})
				guarded = guarded && r.Guarded
			}
		}
		return uses, guarded && len(uses) > 0
	}
	// notDefined words why nothing defines a name under the environment.
	notDefined := func(n *VariableName, guarded bool, what string) {
		switch {
		case missing != "":
			n.State, n.Note = NameUndefined, missing
		case env == "":
			n.State, n.Note = NameNoEnv, "No environment is selected, so there is no value to read."
		case guarded:
			n.State, n.Note = NameOK, fmt.Sprintf("%s in %s; every read has a default (??).", what, env)
		default:
			n.State, n.Note = NameUndefined, fmt.Sprintf("%s in %s, so a send that reads it fails.", what, env)
		}
	}

	declared := map[string]bool{}
	for _, v := range c.Manifest.Variables {
		declared[v.Key] = true
		n := VariableName{Name: v.Key, Namespace: ReadCollection, Kind: "Collection variable", Value: v.Value, Source: "the collection", Description: v.Description, Overrides: []VariableOverride{}}
		for _, e := range envs {
			for _, ev := range e.Vars {
				if ev.Name == v.Key {
					val := VariableOverride{Env: e.Name, Value: ev.Value, Secret: ev.Secret}
					if ev.Secret {
						val.Value = ""
					}
					n.Overrides = append(n.Overrides, val)
				}
			}
		}
		if g, ok := given(v.Key, false); ok { // an environment variable of the same name replaces it; a secret does not
			n.Value, n.Source = g.Var.Value, g.From
		}
		n.Uses, _ = usesOf(ReadCollection, v.Key)
		n.State = NameOK
		if len(n.Uses) == 0 {
			n.State, n.Note = NameUnused, "Nothing in this collection reads it."
		}
		out.Names = append(out.Names, n)
	}
	// A collection variable that is read and not declared can never have a value.
	for _, name := range readNames(reads, ReadCollection) {
		if declared[name] {
			continue
		}
		n := VariableName{Name: name, Namespace: ReadCollection, Kind: "Collection variable", Overrides: []VariableOverride{}}
		var guarded bool
		n.Uses, guarded = usesOf(ReadCollection, name)
		n.State, n.Note = NameOK, "The collection does not declare it (variables: in flowi.yaml); every read has a default (??)."
		if !guarded {
			n.State, n.Note = NameUndefined, "The collection does not declare it (variables: in flowi.yaml), so a send that reads it fails."
		}
		out.Names = append(out.Names, n)
	}
	for _, ns := range []struct{ ns, kind string }{{ReadEnv, "Environment variable"}, {ReadSecret, "Secret"}} {
		for _, name := range readNames(reads, ns.ns) {
			n := VariableName{Name: name, Namespace: ns.ns, Kind: ns.kind, Overrides: []VariableOverride{}}
			var guarded bool
			n.Uses, guarded = usesOf(ns.ns, name)
			g, ok := given(name, ns.ns == ReadSecret)
			switch {
			case ok:
				n.State, n.Source, n.Secret = NameOK, g.From, ns.ns == ReadSecret
				if ns.ns != ReadSecret {
					n.Value = g.Var.Value
				}
			case ns.ns == ReadSecret:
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
func readNames(reads []VariableRead, ns string) []string {
	var names []string
	for _, r := range reads {
		if r.Namespace == ns && !slices.Contains(names, r.Name) {
			names = append(names, r.Name)
		}
	}
	slices.SortFunc(names, cmp.Compare[string])
	return names
}
