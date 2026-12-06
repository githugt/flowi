// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// SendPieceView is one part of the "Sends to" line.
type SendPieceView struct {
	Text   string `json:"text"`   // what is sent for it; the mask for a secret, "" for a missing value
	Expr   string `json:"expr"`   // the placeholder between the braces; "" for literal text
	Source string `json:"source"` // text, env, secret, generator, value or missing
}

// SendsToView is the address a send of the request would go to, with each variable filled in for the selected
// environment, so the editor can say what is about to be sent and not only how it is written.
type SendsToView struct {
	Environment string          `json:"environment"` // the selected environment; "" when none is
	Pieces      []SendPieceView `json:"pieces"`
	Text        string          `json:"text"`  // the pieces as one line, for copying: a secret is the mask, a missing value is ⟨name⟩
	Error       string          `json:"error"` // why there is no line, "" otherwise
}

// SendsTo renders the URL (with its query) of request node for the selected environment, the way a send would, but
// piece by piece and without sending or reading the vault: a secret is the mask, a value nothing gives is marked
// missing and the rest is still filled in. The engine does the rendering (the one resolver a send uses); this only
// says where each part came from.
func (s *RequestService) SendsTo(node string) SendsToView {
	v := SendsToView{Pieces: []SendPieceView{}}
	var target flowi.RequestTarget
	var version model.RequestVersion
	var envNames, own []string
	found := false
	s.with(node, func(o *openRequest) {
		found = true
		target, version = o.req.Target(), o.req.Current()
		v.Environment = s.app.workspace.SelectedEnv()
		envNames, _ = s.app.workspace.VariableNames()
		own = keysOf(version.Variables)
	})
	if !found || version.URL == "" {
		return v
	}
	missing := s.Missing(node)
	preview, err := s.app.backend.PreviewRequest(target, version, flowi.SendOptions{Env: v.Environment, Version: version.Label}, false) // off the actor: it reads the collection
	if err != nil {
		v.Error = vm.ErrorText(err)
		return v
	}
	if len(preview.URL) == 0 && preview.Diags.HasErrors() {
		v.Error = vm.ErrorText(&diag.ListError{List: preview.Diags}) // the request cannot be built, so there is no address to show
		return v
	}
	lacking := map[string]bool{}
	for _, m := range missing.Vars {
		lacking[m.Expr] = true
	}
	// A bare {{x}} reads the request's own variable before the environment's, so it counts as the environment's only when the request has no such variable.
	isEnv := func(name string) bool { return slices.Contains(envNames, name) && !slices.Contains(own, name) }
	pieces := vm.SendPieces(preview.URL, isEnv, func(expr string) bool { return lacking[expr] })
	for _, p := range pieces {
		v.Pieces = append(v.Pieces, SendPieceView{Text: p.Text, Expr: p.Expr, Source: p.Source})
	}
	v.Text = vm.SendsToText(pieces)
	return v
}

// VarRowView is the variable in one environment.
type VarRowView struct {
	Environment string `json:"environment"`
	State       string `json:"state"`  // set, inherited, missing, secret or secret-unset
	Value       string `json:"value"`  // a plain value's text; the mask for a secret that holds a value
	Source      string `json:"source"` // for an inherited value: the environment it comes from
	Current     bool   `json:"current"`
}

// VarCardView is what the popover on a variable shows.
type VarCardView struct {
	Expr        string       `json:"expr"`
	Name        string       `json:"name"` // as an environment holds it; "" for a generator or an expression
	Kind        string       `json:"kind"` // env, secret, generator, runtime or expression
	Environment string       `json:"environment"`
	Text        string       `json:"text"`
	Secret      bool         `json:"secret"` // a secret in the selected environment: hide it, set it through the vault
	Value       string       `json:"value"`  // in the selected environment: the mask for a secret, "" when not set
	Set         bool         `json:"set"`
	Rows        []VarRowView `json:"rows"`
	CanSet      bool         `json:"canSet"`
	Error       string       `json:"error"`
}

// VariableCard says what the placeholder expr (as written between the braces) is: its value in the selected
// environment and in every other one, and whether the popover may offer to set it. A secret's value is never read:
// its rows say only whether the vault holds one.
func (s *RequestService) VariableCard(expr string) VarCardView {
	var hint vm.VariableHint
	var selected string
	s.app.actor.Do(func() {
		hint = s.app.workspace.DescribeVariable(expr)
		selected = s.app.workspace.SelectedEnv()
	})
	envs := s.app.backend.Environments()
	infos, err := s.app.backend.Secrets() // off the actor: it reads the vault's names
	card := vm.CardOf(expr, selected, hint, vm.CompareEnvironments(envs, infos))
	out := VarCardView{Expr: card.Expr, Name: card.Name, Kind: card.Kind, Environment: card.Environment, Text: card.Text, Secret: card.Secret, Value: card.Value, Set: card.Set, CanSet: card.CanSet, Rows: make([]VarRowView, 0, len(card.Rows))}
	if err != nil {
		out.Error = "Whether secrets hold a value could not be read: " + vm.ErrorText(err)
	}
	for _, r := range card.Rows {
		out.Rows = append(out.Rows, VarRowView{Environment: r.Environment, State: r.State, Value: r.Value, Source: r.Source, Current: r.Current})
	}
	return out
}

// SetVariable sets the plain variable name of the environment to value and saves the environment's file. It answers
// "" when done, or what went wrong. A secret goes through SecretsService.Declare instead: its value goes to the vault.
func (s *RequestService) SetVariable(environment, name, value string) string {
	envs := s.app.backend.Environments()
	i := slices.IndexFunc(envs, func(e model.Environment) bool { return e.Name == environment })
	if i < 0 {
		return "The environment " + environment + " is not there any more."
	}
	changed, problem := vm.WithVariable(envs[i], strings.TrimSpace(name), value)
	if problem != "" {
		return problem
	}
	if err := s.app.backend.SaveEnvironment(changed, false); err != nil { // off the actor: it writes the file
		if vm.IsDropsComments(err) {
			return "The environment file has comments that saving would remove. Open the environment to set the value there."
		}
		return vm.ErrorText(err)
	}
	s.app.actor.Do(s.app.workspace.Load) // nothing watches the environments directory
	return ""
}
