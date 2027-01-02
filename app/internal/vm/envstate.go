// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// EnvIssue is something an environment cannot do yet: a value it lacks or a base it cannot find.
type EnvIssue struct {
	Brief string
	Hint  string
}

// EnvState is what the sidebar shows beside an environment: whether requests are sent with it now, and what is
// unresolved in it.
type EnvState struct {
	File   string
	Name   string
	Active bool
	Issues []EnvIssue
	// Count is how many things are unresolved: each missing name counts, so it matches the list in the environment's tab.
	Count int
	// For are the collections the environment is for (see ServedBy), "" collections left out.
	For []string
}

// EnvironmentStates says, for each environment, whether it is the selected one and what is unresolved: a secret that
// holds no value (neither in the vault nor from the process environment) and a base it builds on that does not exist
// or that loops back. infos says which secrets hold a value; pass nil when that could not be read, and secrets are
// then not judged. used is the env.x and secret.x names each collection's requests and flows use; the ones of the
// collections an environment is for, which it (with the ones it builds on) does not define, are listed in one more
// issue.
//
// Before: the sidebar listed environments by name only; a secret nobody had filled in showed up when a request using
// it was sent, and a variable that requests use but no environment defined was not counted at all.
func EnvironmentStates(envs []model.Environment, infos []flowi.SecretInfo, selected string, secretsKnown bool, used []CollectionNames) []EnvState {
	out := make([]EnvState, 0, len(envs))
	for _, e := range envs {
		st := EnvState{File: e.File, Name: e.Name, Active: e.Name == selected}
		if secretsKnown {
			for _, v := range e.Vars {
				if v.Secret && !slices.ContainsFunc(infos, func(s flowi.SecretInfo) bool {
					return s.Environment == e.Name && s.Name == v.Name && (s.Set || s.Override)
				}) {
					st.Issues = append(st.Issues, EnvIssue{Brief: fmt.Sprintf("The secret %s has no value.", v.Name), Hint: "Give it one on the Secrets screen, or set FLOWI_SECRET_<ENV>_<NAME>."})
				}
			}
		}
		if e.Extends != "" {
			if _, err := model.EnvironmentChain(envs, e.Name); err != nil {
				st.Issues = append(st.Issues, baseIssue(e, err))
			}
		}
		st.Count = len(st.Issues)
		served := ServedBy(DefinedNames(envs, e), used)
		for _, c := range served {
			st.For = append(st.For, c.Collection)
		}
		if lost := undefinedIn(envs, e, NamesOf(served)); len(lost) > 0 {
			st.Count += len(lost)
			st.Issues = append(st.Issues, EnvIssue{
				Brief: undefinedBrief(lost),
				Hint:  "Open the environment and use \"Fill in the missing\" to add them, or fix the names where they are used.",
			})
		}
		out = append(out, st)
	}
	return out
}

// undefinedIn is the names of used that neither e nor the environments it builds on define.
func undefinedIn(envs []model.Environment, e model.Environment, used []string) []string {
	if len(used) == 0 {
		return nil
	}
	chain, err := model.EnvironmentChain(envs, e.Name)
	if err != nil {
		chain = []model.Environment{e} // a broken chain is reported on its own
	}
	var vars, secrets []string
	for _, c := range chain {
		for _, v := range c.Vars {
			if v.Secret {
				secrets = append(secrets, v.Name)
			} else {
				vars = append(vars, v.Name)
			}
		}
	}
	known := NewNameChecker(vars, secrets)
	var out []string
	for _, u := range used {
		if !known(u) {
			out = append(out, u)
		}
	}
	return out
}

// undefinedBrief names the first few missing names and counts the rest.
func undefinedBrief(lost []string) string {
	const shown = 4
	if len(lost) <= shown {
		return fmt.Sprintf("Requests and flows use %s, which it does not define.", strings.Join(lost, ", "))
	}
	return fmt.Sprintf("Requests and flows use %d names it does not define: %s and %d more.", len(lost), strings.Join(lost[:shown], ", "), len(lost)-shown)
}

func baseIssue(e model.Environment, err error) EnvIssue {
	if errors.Is(err, model.ErrEnvironmentLoop) {
		return EnvIssue{Brief: "It builds on environments that build on it in turn.", Hint: "Change 'extends' in one of them so the chain ends."}
	}
	return EnvIssue{Brief: fmt.Sprintf("It builds on %q, which does not exist.", e.Extends), Hint: "Fix 'extends' in the environment's file, or add that environment."}
}
