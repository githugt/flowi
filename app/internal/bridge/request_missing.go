// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/app/internal/vm"
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// MissingVar is a variable a request uses that the selected environment
// (and the request's own variables) do not define.
type MissingVar struct {
	Expr   string `json:"expr"`   // as written between the braces: env.base_url
	Name   string `json:"name"`   // as an environment holds it: base_url; "" for an unknown {{$generator}}, which no environment can define
	Secret bool   `json:"secret"` // used as {{secret.name}}: its value belongs in the vault
	// From is the request whose response gives it, nil when none does.
	From *MissingFrom `json:"from,omitempty"`
}

// MissingView is what a send of the request would lack, so the editor can
// say so before sending rather than after.
type MissingView struct {
	Environment string       `json:"environment"` // the selected environment; "" when none is
	Vars        []MissingVar `json:"vars"`
}

// Missing lists the variables the selected version of request node uses
// that nothing defines yet. A secret counts as defined only once it has a
// value (in the vault, or overridden from the process environment): a
// declaration alone still fails the send.
func (s *RequestService) Missing(node string) MissingView {
	v := MissingView{Vars: []MissingVar{}}
	infos, err := s.app.backend.Secrets() // off the actor: it reads the vault
	kept := s.keptOf(node)                // and so does the list of kept names
	held := s.heldOf(node)
	s.with(node, func(o *openRequest) {
		vars, secrets := s.app.workspace.VariableNames()
		env := s.app.workspace.SelectedEnv()
		if err == nil { // without the vault's answer, a declaration is the best hint there is
			secrets = withValues(secrets, s.app.workspace.SelectedChain(), infos)
		}
		cur := o.req.Current()
		secrets = append(secrets, s.app.pasted.Held(cur)...) // a pasted value not saved yet is still a value
		n := s.app.workspace.Node(node)
		c, ok := s.app.workspace.Collection(n.Collection)
		// A kept value another request has yet to take is still missing.
		waiting := func(name string) bool {
			g, found := s.givenTo(node, c, n.Request, name)
			return found && g.shared
		}
		known := knownWithOwn(vm.NewNameChecker(vars, secrets), append(keysOf(cur.Variables), readableNames(waiting, kept, held)...))
		v.Environment = env
		v.Vars = missingVars(templatedTexts(cur), known)
		if ok {
			for i := range v.Vars {
				v.Vars[i].From = s.producerOf(node, c, n.Request, v.Vars[i])
			}
		}
	})
	return v
}

// withValues keeps the secrets that have a value in the selected environment or in one it builds on (chain).
func withValues(declared []string, chain []string, infos []flowi.SecretInfo) []string {
	var out []string
	for _, name := range declared {
		if slices.ContainsFunc(infos, func(i flowi.SecretInfo) bool {
			return slices.Contains(chain, i.Environment) && i.Name == name && (i.Set || i.Override)
		}) {
			out = append(out, name)
		}
	}
	return out
}

// heldOf is what has been kept so far that the request at node can read.
func (s *RequestService) heldOf(node string) []flowi.SavedValue {
	var t flowi.RequestTarget
	open := false
	s.with(node, func(o *openRequest) { t, open = o.req.Target(), true })
	if !open {
		return nil
	}
	return s.app.backend.SavedValues(t)
}

// readableNames is the kept names a send of self would find now. One that another request keeps for others, and has not
// taken yet, is still missing.
// Before: a name counted as defined once a request was told to keep it, so nothing offered to send that request.
func readableNames(waiting func(name string) bool, kept []flowi.KeptName, held []flowi.SavedValue) []string {
	return slices.DeleteFunc(keptNamesOf(kept), func(name string) bool {
		return waiting(name) && !slices.ContainsFunc(held, func(v flowi.SavedValue) bool { return v.Name == name })
	})
}

// keptNamesOf is the names of kept values.
func keptNamesOf(kept []flowi.KeptName) []string {
	out := make([]string, 0, len(kept))
	for _, k := range kept {
		out = append(out, k.Name)
	}
	return out
}

// knownWithOwn also counts the request's own variables and the values other sends keep ({{name}}, {{vars.name}} or
// {{saved.name}}) as defined.
func knownWithOwn(known func(string) bool, own []string) func(string) bool {
	return func(expr string) bool {
		root, rest, _ := strings.Cut(strings.TrimSpace(expr), ".")
		if root == "var" || root == "vars" || root == "saved" {
			root, _, _ = strings.Cut(rest, ".")
		}
		return slices.Contains(own, root) || known(expr)
	}
}

// templatedTexts is every part of a version a send fills in from variables.
func templatedTexts(v model.RequestVersion) []string {
	texts := []string{v.URL, v.Body.JSON, v.Body.Text, v.Body.File}
	for _, rows := range [][]model.KeyValue{v.Query, v.Headers, v.Body.Form} {
		for _, kv := range rows {
			texts = append(texts, kv.Key, kv.Value)
		}
	}
	// The query itself is sent as written; its variables are templated. Before: a {{name}} there got no warning.
	if g := v.Body.GraphQL; g != nil {
		texts = append(texts, g.Variables, g.ConnectionParams)
	}
	if a := v.Async; a != nil {
		texts = append(texts, a.Server, a.Channel)
	}
	if g := v.GRPC; g != nil {
		texts = append(texts, g.Server)
	}
	if d := v.SQL(); d != nil {
		texts = append(texts, d.Server)
		texts = append(texts, d.Params...)
	}
	return texts
}

// missingVars returns the undefined variables in texts, each once, in the
// order they first appear.
func missingVars(texts []string, known func(string) bool) []MissingVar {
	out := []MissingVar{}
	seen := map[string]bool{}
	for _, t := range texts {
		for _, sp := range vm.TemplateSpans(t, known) {
			if sp.Part != vm.PartUnknownVariable {
				continue
			}
			expr := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(sp.Text, "{{"), "}}"))
			if seen[expr] {
				continue
			}
			seen[expr] = true
			out = append(out, missingVarOf(expr))
		}
	}
	return out
}

// missingVarOf names what an environment would need for expr: env.x and a
// bare x are the variable x, secret.x is the secret x, and an unknown $x
// (a misspelt generator) is nothing an environment can hold.
func missingVarOf(expr string) MissingVar {
	if strings.HasPrefix(expr, "$") {
		return MissingVar{Expr: expr}
	}
	root, rest, _ := strings.Cut(expr, ".")
	name, _, _ := strings.Cut(rest, ".")
	switch root {
	case "env":
		return MissingVar{Expr: expr, Name: name}
	case "secret":
		return MissingVar{Expr: expr, Name: name, Secret: true}
	}
	return MissingVar{Expr: expr, Name: root}
}

func keysOf(rows []model.KeyValue) []string {
	out := make([]string, 0, len(rows))
	for _, kv := range rows {
		if kv.Key != "" {
			out = append(out, kv.Key)
		}
	}
	return out
}
