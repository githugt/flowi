// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"errors"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// locked stands for the vault, which a preview never opens: a secret reads as not there.
type locked struct{}

func (locked) Lookup(string) (any, bool) { return nil, false }

// PreviewRequest renders the URL of the version as pieces, with the real template code over the made-up environments,
// so the "Sends to" line shows what it would in the application: the selected environment's values, a secret as the
// mask, and a name nothing gives as missing. Nothing else of the request is rendered here.
func (b *Backend) PreviewRequest(_ flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, _ bool) (engine.Preview, error) {
	tpl, err := template.Parse(v.URL)
	if err != nil {
		return engine.Preview{}, errors.New("the address is not a valid template")
	}
	env := map[string]any{}
	if chain, err := model.EnvironmentChain(b.Environments(), o.Env); err == nil {
		for _, e := range chain {
			for _, x := range e.Vars {
				if !x.Secret {
					env[x.Name] = x.Value
				}
			}
		}
	}
	vars := map[string]any{}
	for _, kv := range v.Variables {
		vars[kv.Key] = kv.Value
	}
	scope := template.Scope{
		Values: map[string]any{"env": env, "secret": locked{}, "vars": vars, "var": vars},
		Bare:   []string{"vars", "env"},
		Gen:    func(name string, _ []any) (any, error) { return "sample-" + name, nil },
	}
	pieces := tpl.Pieces(scope)
	return engine.Preview{URL: pieces, Masked: engine.PreviewRequest{Method: v.Method}}, nil
}
