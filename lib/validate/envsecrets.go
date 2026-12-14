// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

// checkEnvironmentSecrets warns about two things in the environments a collection sees that only show when a secret is
// set from the process environment (FLOWI_SECRET_<ENV>_<NAME>): an environment named like the one flowi serve keeps its
// own secrets under (its override variables are ignored, so its secrets can only come from the vault), and two secrets
// whose variable is spelled the same (setting it would set both). Global environments appear in every collection, so
// each file is checked once.
func checkEnvironmentSecrets(ix *index) diag.List {
	var out diag.List
	checked := map[string]bool{}
	for _, c := range ix.collections {
		out = append(out, reservedEnvironmentNames(c.Environments, checked)...)
		out = append(out, overrideClashes(c.Environments, checked)...)
	}
	return out
}

// reservedEnvironmentNames reports each environment whose name vault.CheckEnvName refuses.
func reservedEnvironmentNames(envs []model.Environment, checked map[string]bool) diag.List {
	var out diag.List
	for _, e := range envs {
		key := "reserved\x00" + e.File + "\x00" + e.Name
		if checked[key] || vault.CheckEnvName(e.Name) == nil {
			continue
		}
		checked[key] = true
		loc := diag.Location{File: e.File, Path: "$.name"}
		out = append(out, diag.New(diag.CodeRequestEnvReserved, loc, map[string]string{"env": e.Name}))
	}
	return out
}

// overrideClashes reports each pair of secrets among envs that share an override variable, at the file of the second.
func overrideClashes(envs []model.Environment, checked map[string]bool) diag.List {
	var refs []vault.SecretRef
	fileOf := map[vault.SecretRef]string{}
	for _, e := range envs {
		for _, v := range e.Vars {
			if !v.Secret {
				continue
			}
			ref := vault.SecretRef{Env: e.Name, Name: v.Name}
			if _, dup := fileOf[ref]; !dup {
				refs = append(refs, ref)
				fileOf[ref] = e.File
			}
		}
	}
	var out diag.List
	for _, clash := range vault.OverrideCollisions(refs) {
		key := "clash\x00" + clash.Variable + "\x00" + clash.A.Env + "\x00" + clash.A.Name + "\x00" + clash.B.Env + "\x00" + clash.B.Name
		if checked[key] {
			continue
		}
		checked[key] = true
		loc := diag.Location{File: fileOf[clash.B]}
		out = append(out, diag.New(diag.CodeRequestOverrideClash, loc, map[string]string{
			"a": clash.A.Env + "/" + clash.A.Name, "b": clash.B.Env + "/" + clash.B.Name, "variable": clash.Variable,
		}))
	}
	return out
}
