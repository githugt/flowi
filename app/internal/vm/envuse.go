// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"

	"github.com/githugt/flowi/lib/model"
)

// An environment belongs to the workspace, but is usually made for one API. Which collections it is for is read from
// what it defines, so that it is not judged by names only another API's requests read.
//
// Before: a billing environment was told it lacked the library API's base_url and key, and saving a token for it warned
// that the library's environment would have no value.

// CollectionNames is the env.x and secret.x names one collection's requests and flows use.
type CollectionNames struct {
	Collection string
	Names      []string
}

// ServedBy is the collections an environment defining defined (env.x and secret.x) is for: those whose own names,
// ones no other collection uses, it holds some of. With none, those it holds any name of; with none of that either
// (a new, empty environment), all of them.
func ServedBy(defined []string, uses []CollectionNames) []CollectionNames {
	has := map[string]bool{}
	for _, d := range defined {
		has[d] = true
	}
	users := map[string]int{}
	for _, u := range uses {
		for _, n := range u.Names {
			users[n]++
		}
	}
	pick := func(counts func(name string) bool) []CollectionNames {
		var out []CollectionNames
		for _, u := range uses {
			if slices.ContainsFunc(u.Names, counts) {
				out = append(out, u)
			}
		}
		return out
	}
	if own := pick(func(n string) bool { return has[n] && users[n] == 1 }); len(own) > 0 {
		return own
	}
	if shared := pick(func(n string) bool { return has[n] }); len(shared) > 0 {
		return shared
	}
	return uses
}

// NamesOf is every name of uses, each once, in the order first met.
func NamesOf(uses []CollectionNames) []string {
	var out []string
	for _, u := range uses {
		for _, n := range u.Names {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// DefinedNames is what e and the environments it builds on define, written as requests read them.
func DefinedNames(envs []model.Environment, e model.Environment) []string {
	chain, err := model.EnvironmentChain(envs, e.Name)
	if err != nil {
		chain = []model.Environment{e} // a broken chain is reported on its own
	}
	var out []string
	for _, c := range chain {
		for _, v := range c.Vars {
			if v.Secret {
				out = append(out, "secret."+v.Name)
			} else {
				out = append(out, "env."+v.Name)
			}
		}
	}
	return out
}
