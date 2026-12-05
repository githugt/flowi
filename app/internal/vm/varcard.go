// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

// What a {{placeholder}} names, as the variable card says it.
const (
	CardEnv        = "env"        // a variable of an environment
	CardSecret     = "secret"     // a secret of an environment
	CardGenerator  = "generator"  // a $generator
	CardRuntime    = "runtime"    // a value only a run knows: a step's output, a response
	CardExpression = "expression" // a call or an operator: worked out when the request runs
)

// VarCardRow is the variable in one environment.
type VarCardRow struct {
	Environment string
	State       string // an EnvCell state: set, inherited, missing, secret or secret-unset
	Value       string // a plain value's text; the mask for a secret that holds a value; "" when there is none
	Source      string // for an inherited value: the environment it comes from
	Current     bool   // the selected environment
}

// VarCard is what the popover on a variable shows: what it is, its value now, and its value in every environment.
type VarCard struct {
	Expr string // as written between the braces
	// Name is the variable as an environment holds it; "" when no environment can hold it (a generator, an expression).
	Name string
	Kind string // a Card constant
	// Environment is the selected environment; "" when none is chosen.
	Environment string
	// Text says what the variable is now, in a sentence; it never holds a secret's value.
	Text string
	// Secret says the value is a secret in the selected environment (or is read as one): the card hides it and sets it
	// through the vault. A name read as env.x can be a secret there; then Write {{secret.x}} is what reads it.
	Secret bool
	// Value is the value in the selected environment: the mask for a secret, "" when it is not set there.
	Value string
	// Set says the selected environment gives it a value.
	Set  bool
	Rows []VarCardRow
	// CanSet says the popover may offer to set it: an environment is chosen and the name is one an environment holds.
	CanSet bool
}

// CardOf builds the card of the placeholder expr. hint is what DescribeVariable says of it (used for what has no rows:
// a generator, an expression, a run value), and matrix the variables of every environment side by side
// (CompareEnvironments): the card reads the rows of the one name from it, so the popover and the Variables screens
// agree. A secret's value is never read: its cell says only whether it holds one.
//
// Before: the value of a variable in another environment meant opening that environment and finding the row.
func CardOf(expr, selected string, hint VariableHint, matrix EnvMatrix) VarCard {
	expr = strings.TrimSpace(expr)
	name, kind := cardKind(expr)
	card := VarCard{Expr: expr, Name: name, Kind: kind, Environment: selected, Text: hint.Text, Secret: kind == CardSecret}
	if kind != CardEnv && kind != CardSecret {
		return card
	}
	var current VarCardRow
	i := slices.IndexFunc(matrix.Rows, func(r EnvCompareRow) bool { return r.Name == name })
	for j, env := range matrix.Envs {
		row := VarCardRow{Environment: env, State: CellMissing, Current: env == selected}
		if i >= 0 {
			c := matrix.Rows[i].Cells[j]
			row.State, row.Value, row.Source = c.State, c.Value, c.Source
			if c.State == CellSecret {
				row.Value = vault.Mask
			}
		}
		if row.Current {
			current = row
			card.Value = row.Value
			card.Set = row.State == CellSet || row.State == CellInherited || row.State == CellSecret
			card.Secret = card.Secret || row.State == CellSecret || row.State == CellSecretUnset
		}
		card.Rows = append(card.Rows, row)
	}
	card.CanSet = selected != "" && name != ""
	card.Text = cardSentence(card, current)
	return card
}

// cardSentence says what the variable is in the selected environment.
func cardSentence(card VarCard, current VarCardRow) string {
	env, name := card.Environment, card.Name
	switch {
	case env == "":
		return "No environment is selected, so there is no value to show."
	case card.Kind == CardEnv && card.Secret:
		return fmt.Sprintf("%s is a secret in %s. Write {{secret.%s}} to read it.", name, env, name)
	case !card.Set && card.Secret:
		return fmt.Sprintf("%s is a secret in %s that holds no value yet.", name, env)
	case !card.Set:
		return fmt.Sprintf("%s has no value in %s.", name, env)
	case card.Secret:
		return "Kept in the vault, never in a file."
	case current.State == CellInherited:
		return fmt.Sprintf("From %s, which %s builds on.", current.Source, env)
	}
	return fmt.Sprintf("From the %s environment.", env)
}

// cardKind says which variable a placeholder names and what kind of thing it is.
func cardKind(expr string) (name, kind string) {
	switch {
	case strings.HasPrefix(expr, "$"):
		return "", CardGenerator
	case !isPlainName(expr):
		return "", CardExpression
	}
	root, rest := splitRoot(expr)
	switch {
	case slices.Contains(runtimeNamespaces(), root):
		return "", CardRuntime
	case root == "secret":
		return firstSegment(rest), CardSecret
	case root == "env":
		return firstSegment(rest), CardEnv
	}
	return root, CardEnv
}

// WithVariable returns env with the variable name set to value, added at the end when it has none, and "" for the
// problem. A secret is never set here (its value goes to the vault); an existing plain variable keeps the type it is
// read as when the new value still fits it, and is read as text otherwise. The result is checked as saving an
// environment checks it, so it never holds a name or a value the file could not.
//
// Before: setting a value meant opening the environment, adding a row and saving.
func WithVariable(env model.Environment, name, value string) (out model.Environment, problem string) {
	if checkEnvNames([]EnvVarRow{{Name: name}}) != nil {
		return env, "A variable name is letters, digits and _, and starts with a letter or _."
	}
	out = env
	out.Vars = slices.Clone(env.Vars)
	i := slices.IndexFunc(out.Vars, func(v model.EnvVar) bool { return v.Name == name })
	switch {
	case i < 0:
		out.Vars = append(out.Vars, model.EnvVar{Name: name, Value: value})
	case out.Vars[i].Secret:
		return env, fmt.Sprintf("%s is a secret in %s: its value goes to the vault.", name, env.Name)
	default:
		out.Vars[i].Value = value
		if _, err := out.Vars[i].Typed(); err != nil {
			out.Vars[i].Kind = model.VarString
		}
	}
	if err := checkKinds(out.Vars); err != nil {
		return env, ErrorText(err)
	}
	return out, ""
}
