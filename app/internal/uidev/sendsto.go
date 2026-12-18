// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"errors"
	"strings"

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
	// What the Code section writes its snippet from: the rendered address, the enabled headers and the body as written.
	var url strings.Builder
	for _, p := range pieces {
		url.WriteString(p.Text)
	}
	masked := engine.PreviewRequest{Method: v.Method, URL: url.String()}
	for _, h := range v.Headers {
		if !h.Disabled {
			masked.Headers = append(masked.Headers, engine.Header{Name: h.Key, Value: h.Value})
		}
	}
	switch {
	case v.Dataset != nil:
		masked.Method, masked.URL, masked.BodyKind, masked.Body = "SQL", v.Dataset.Server, "text", v.Dataset.Query
	case v.Body.JSON != "":
		masked.BodyKind, masked.Body = "text", v.Body.JSON
	case v.Body.Text != "":
		masked.BodyKind, masked.Body = "text", v.Body.Text
	}
	return engine.Preview{URL: pieces, Masked: masked}, nil
}
