// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// dbgMissing is a value a send or a run could not resolve: the name as the template wrote it ("email", "env.token",
// "secret.password"), where it was used, and for a secret the environment that lacks it.
type dbgMissing struct {
	Name   string
	Field  string
	Env    string
	Secret bool
}

// dbgUndefined says what is missing and where it would come from. It holds names only: never a value.
type dbgUndefined struct {
	Name    string   `json:"name"`
	UsedIn  string   `json:"used_in,omitempty"`
	Kind    string   `json:"kind"` // environment, secret, with, input, node_output or variable
	Defined []string `json:"defined_in,omitempty"`
	From    []string `json:"from"`
	Near    string   `json:"did_you_mean,omitempty"`
}

// dbgMissingIn reads the values a list of diagnostics says are not defined: FLW-TPL-001 and FLW-SEC-001.
func dbgMissingIn(l diag.List) []dbgMissing {
	var out []dbgMissing
	for _, d := range l {
		switch d.Code {
		case diag.CodeTemplateUndefined:
			out = append(out, dbgMissing{Name: d.Args["name"], Field: d.Args["field"]})
		case diag.CodeSecretMissing:
			out = append(out, dbgMissing{Name: "secret." + d.Args["name"], Env: d.Args["env"], Secret: true})
		}
	}
	return out
}

// dbgMissingInReport reads the same from the diagnostics of a saved report, which hold the rendered message only.
func dbgMissingInReport(l []report.Diagnostic) []dbgMissing {
	var out []dbgMissing
	for _, d := range l {
		switch diag.Code(d.Code) {
		case diag.CodeTemplateUndefined:
			if name, rest, ok := dbgQuoted(d.Message, "undefined `", "`"); ok {
				field, _, _ := strings.Cut(strings.TrimPrefix(rest, " in "), " (")
				out = append(out, dbgMissing{Name: name, Field: field})
			}
		case diag.CodeSecretMissing:
			if name, rest, ok := dbgQuoted(d.Message, `secret "`, `"`); ok {
				env, _, _ := dbgQuoted(rest, `environment "`, `"`)
				out = append(out, dbgMissing{Name: "secret." + name, Env: env, Secret: true})
			}
		}
	}
	return out
}

// dbgQuoted returns the text between open and closed in s, and what follows it.
func dbgQuoted(s, open, closed string) (inside, rest string, ok bool) {
	_, after, found := strings.Cut(s, open)
	if !found {
		return "", "", false
	}
	inside, rest, found = strings.Cut(after, closed)
	return inside, rest, found
}

// dbgEnvs are the environments the names of variables are looked up in: the workspace's and the collection's.
func (m *mcpTools) dbgEnvs(c model.Collection) []model.Environment {
	return append(slices.Clone(m.w.Environments().List()), c.Environments...)
}

// dbgDefiners names the environments that set a variable, and those that declare it a secret.
func dbgDefiners(envs []model.Environment, name string) (plain, secret []string) {
	for _, e := range envs {
		for _, v := range e.Vars {
			if v.Name != name {
				continue
			}
			if v.Secret {
				secret = append(secret, e.Name)
			} else {
				plain = append(plain, e.Name)
			}
		}
	}
	slices.Sort(plain)
	slices.Sort(secret)
	return slices.Compact(plain), slices.Compact(secret)
}

func dbgVarNames(envs []model.Environment) []string {
	var names []string
	for _, e := range envs {
		for _, v := range e.Vars {
			names = append(names, v.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// dbgSubject is what the missing values are read by: a request, or a flow with the steps it has.
type dbgSubject struct {
	Request string // the request's path, for the chain that makes its values
	Flow    *model.Flow
}

// explainMissing says, for each value that is not defined, which kind of value it is and where it would come from:
// an environment variable (and the environments that set it), a secret reference (and the environments that declare
// it), a value another request extracts (from the chain Flows.PlanReach works out), a flow input, or the output of
// an earlier step. Names only.
func (m *mcpTools) explainMissing(c model.Collection, sub dbgSubject, refs []dbgMissing) []dbgUndefined {
	envs := m.dbgEnvs(c)
	var plan *ReachPlan
	if sub.Request != "" {
		if p, err := m.w.Flows().PlanReach(c.Manifest.ID, sub.Request); err == nil {
			plan = &p
		}
	}
	var out []dbgUndefined
	seen := map[string]bool{}
	for _, ref := range refs {
		if key := ref.Name + "\x00" + ref.Field; !seen[key] {
			seen[key] = true
			out = append(out, m.explainOne(envs, sub, plan, ref))
		}
	}
	return out
}

func (m *mcpTools) explainOne(envs []model.Environment, sub dbgSubject, plan *ReachPlan, ref dbgMissing) dbgUndefined {
	u := dbgUndefined{Name: ref.Name, UsedIn: ref.Field}
	root, rest, _ := strings.Cut(ref.Name, ".")
	switch {
	case ref.Secret || root == "secret":
		return dbgSecret(u, envs, strings.TrimPrefix(ref.Name, "secret."), ref.Env)
	case root == "env" && rest != "":
		return dbgEnvVar(u, envs, rest)
	case root == "inputs" && rest != "":
		return dbgInput(u, sub, rest)
	case root == "nodes" && rest != "":
		return dbgNodeOutput(u, sub, rest)
	case root == "vars" && rest != "":
		u.Kind = "variable"
		u.From = []string{"a variable the flow sets: a set step or an extract of an earlier step must make vars." + rest + " before this step reads it"}
		return u
	}
	name := strings.TrimPrefix(ref.Name, "with.")
	return m.dbgWith(u, envs, plan, name)
}

func dbgSecret(u dbgUndefined, envs []model.Environment, name, env string) dbgUndefined {
	name, _, _ = strings.Cut(name, ".")
	u.Kind = "secret"
	_, declared := dbgDefiners(envs, name)
	u.Defined = declared
	if len(declared) == 0 {
		u.From = []string{"a secret reference, {{secret." + name + "}}: no environment declares a secret variable " + name + "; declare it in the environment file as `" + name + ": { secret: true }`"}
		u.Near = dbgNear(name, dbgSecretNames(envs))
		return u
	}
	line := "a secret reference, {{secret." + name + "}}: declared as a secret in " + strings.Join(declared, ", ")
	if env != "" {
		line += "; it has no value for " + env + ": the person sets it (`flowi secret set " + env + " " + name + "`) or provides FLOWI_SECRET_ for it. Its value is never shown"
	}
	u.From = []string{line}
	return u
}

func dbgSecretNames(envs []model.Environment) []string {
	var names []string
	for _, e := range envs {
		for _, v := range e.Vars {
			if v.Secret {
				names = append(names, v.Name)
			}
		}
	}
	return names
}

func dbgEnvVar(u dbgUndefined, envs []model.Environment, name string) dbgUndefined {
	name, _, _ = strings.Cut(name, ".")
	u.Kind = "environment"
	plain, secret := dbgDefiners(envs, name)
	u.Defined = plain
	switch {
	case len(plain) > 0:
		u.From = []string{"an environment variable: set in " + strings.Join(plain, ", ") + "; use one of them (env argument), or add " + name + " to the environment in use"}
	case len(secret) > 0:
		u.From = []string{name + " is a secret in " + strings.Join(secret, ", ") + ": read it as {{secret." + name + "}}, not env." + name}
	default:
		u.From = []string{"an environment variable no environment sets: add " + name + " to the environment in use, or check the spelling"}
		u.Near = dbgNear(name, dbgVarNames(envs))
	}
	return u
}

func dbgInput(u dbgUndefined, sub dbgSubject, name string) dbgUndefined {
	name, _, _ = strings.Cut(name, ".")
	u.Kind = "input"
	u.From = []string{"an input of the flow: pass it in `with` when running the flow"}
	if sub.Flow != nil {
		var declared []string
		for _, in := range sub.Flow.Inputs {
			declared = append(declared, in.Name)
		}
		if slices.Contains(declared, name) {
			u.From = []string{"an input of the flow, declared with no default: pass it in `with` when running the flow"}
		} else {
			u.From = []string{"the flow declares no input " + name + "; its inputs are: " + strings.Join(declared, ", ")}
			u.Near = dbgNear(name, declared)
		}
	}
	return u
}

func dbgNodeOutput(u dbgUndefined, sub dbgSubject, rest string) dbgUndefined {
	id, out, _ := strings.Cut(rest, ".")
	u.Kind = "node_output"
	u.From = []string{"the output " + out + " of step " + id + ": that step must run before the one that reads it, and succeed and produce " + out}
	if sub.Flow != nil {
		var ids []string
		for _, n := range sub.Flow.Nodes {
			ids = append(ids, n.ID)
		}
		if !slices.Contains(ids, id) {
			u.From = []string{"the flow has no step " + id}
			u.Near = dbgNear(id, ids)
		}
	}
	return u
}

// dbgWith places a bare name or with.<name>: a value sent along, an environment variable, or one a request of the
// collection extracts (the chain Flows.PlanReach works out).
func (m *mcpTools) dbgWith(u dbgUndefined, envs []model.Environment, plan *ReachPlan, name string) dbgUndefined {
	u.Kind = "with"
	plain, secret := dbgDefiners(envs, name)
	u.Defined = plain
	if len(plain) > 0 {
		u.From = append(u.From, "an environment variable set in "+strings.Join(plain, ", ")+": use one of them")
	}
	if len(secret) > 0 {
		u.From = append(u.From, name+" is a secret in "+strings.Join(secret, ", ")+": write {{secret."+name+"}}")
	}
	if line := dbgChainSource(plan, name); line != "" {
		u.From = append(u.From, line)
	} else {
		u.From = append(u.From, "a value to pass in `with` ("+name+")")
	}
	if len(plain) == 0 && len(secret) == 0 {
		u.Near = dbgNear(name, dbgVarNames(envs))
	}
	return u
}

// dbgChainSource says where the chain of requests that reaches the goal gets name: from a step, or from the person.
func dbgChainSource(plan *ReachPlan, name string) string {
	if plan == nil || len(plan.Steps) == 0 {
		return ""
	}
	goal := plan.Steps[len(plan.Steps)-1]
	for _, in := range goal.Inputs {
		if in.Name != name {
			continue
		}
		if id, ok := strings.CutPrefix(in.From, "step "); ok {
			for _, s := range plan.Steps {
				if s.ID == id {
					return "a value the request " + s.Request + " extracts: send it first and pass the value as with." + name
				}
			}
		}
		return "nothing in the collection makes it: pass it as with." + name
	}
	return ""
}

// dbgInputsNeeded are the values the default version of request r reads that the environment env does not set: what
// a send would complain about, worked out without sending. A value read as vars.x or set by the request's own hooks
// is not asked for.
func (m *mcpTools) dbgInputsNeeded(c model.Collection, r model.Request, env string) []dbgMissing {
	set := map[string]bool{}
	for _, e := range m.dbgEnvChain(c, env) {
		for _, v := range e.Vars {
			set[v.Name] = true
		}
	}
	var out []dbgMissing
	for _, in := range analysis.RequestInputs(r.File, reachVersion(r)) {
		if strings.HasPrefix(in.Expr, "vars.") || set[in.Name] && in.Expr == in.Name {
			continue
		}
		out = append(out, dbgMissing{Name: in.Expr, Field: in.Where})
	}
	return out
}

// dbgEnvChain is the environment named env and the ones it extends, nearest first.
func (m *mcpTools) dbgEnvChain(c model.Collection, env string) []model.Environment {
	all := m.dbgEnvs(c)
	var chain []model.Environment
	for name := env; name != "" && len(chain) < len(all); {
		i := slices.IndexFunc(all, func(e model.Environment) bool { return e.Name == name })
		if i < 0 {
			break
		}
		chain = append(chain, all[i])
		name = all[i].Extends
	}
	return chain
}

// undefinedFailure is the failure of a send that could not be made because values are undefined: it names them and the
// environments that define them, so the model fixes the call instead of reading a diagnostic.
func (m *mcpTools) undefinedFailure(c model.Collection, path, env string, found []dbgUndefined) *mcp.Failure {
	var parts []string
	for i, u := range found {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("and %d more", len(found)-3))
			break
		}
		part := "`" + u.Name + "`"
		if u.UsedIn != "" {
			part += " (" + u.UsedIn + ")"
		}
		if len(u.From) > 0 {
			part += ": " + u.From[0]
		}
		parts = append(parts, part)
	}
	f := mcp.Fail(mcp.CodeInvalidArguments, "%s was not sent, because %d value(s) are undefined in %s: %s", path, len(found), cmpString(env, "this environment"), strings.Join(parts, "; "))
	allowed := m.scope.allowedEnvs(c, m.scope.defaultEnv(c))
	var fits []string
	for _, e := range dbgEnvsDefiningAll(found) {
		if e != env && slices.Contains(allowed, e) {
			fits = append(fits, e)
		}
	}
	return f.Suggesting(fits...).With("undefined", found)
}

// dbgEnvsDefiningAll are the environments that define every one of the values that have a place in an environment.
func dbgEnvsDefiningAll(found []dbgUndefined) []string {
	var out []string
	first := true
	for _, u := range found {
		if len(u.Defined) == 0 {
			continue
		}
		if first {
			out, first = slices.Clone(u.Defined), false
			continue
		}
		out = slices.DeleteFunc(out, func(e string) bool { return !slices.Contains(u.Defined, e) })
	}
	return out
}
