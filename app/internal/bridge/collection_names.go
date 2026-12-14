// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// PageUse is a request, flow or authentication that reads a name.
type PageUse struct {
	Kind string `json:"kind"` // request, flow or auth
	Name string `json:"name"`
}

// PageName is one configured value the collection declares or reads, and what it comes to under the selected
// environment.
type PageName struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"` // collection_var, env or secret: what the template writes before the name
	Kind      string `json:"kind"`      // the same, in words
	// Value is what a send would read, "" for a secret and for a name nothing defines.
	Value  string `json:"value"`
	Source string `json:"source"` // where Value comes from: the collection, an environment, or "" when nothing does
	Secret bool   `json:"secret"`
	// Overrides are the environments that set a collection variable again.
	Overrides   []PageEnvValue `json:"overrides"`
	Uses        []PageUse      `json:"uses"`
	State       string         `json:"state"`
	Note        string         `json:"note"` // why the state is not ok, in a sentence
	Description string         `json:"description"`
}

// PageVariables answers "what does each name come to?" for one environment.
type PageVariables struct {
	Environment string     `json:"environment"` // the environment the values are under, "" for none
	Names       []PageName `json:"names"`
}

// VariableTable lists every configured value the collection declares or reads, with the value each has under the
// environment (""  for none), where it comes from, and what reads it.
func (s *CollectionService) VariableTable(collection, env string) (PageVariables, error) {
	id := model.ID(collection)
	for _, c := range s.app.backend.Collections() {
		if c.Manifest.ID != id {
			continue
		}
		reads, err := s.app.backend.VariableReads(id)
		if err != nil {
			return PageVariables{}, fmt.Errorf("reading what %s uses: %w", c.Manifest.Name, err)
		}
		return variableTableOf(c, reads, s.app.backend.Environments(), env), nil
	}
	return PageVariables{}, fmt.Errorf("collection %q is not in the workspace", collection)
}

// variableTableOf is the table of names (flowi.VariableTableOf, worked out in the library) as the view.
func variableTableOf(c model.Collection, reads []flowi.VariableRead, envs []model.Environment, env string) PageVariables {
	t := flowi.VariableTableOf(c, reads, envs, env)
	out := PageVariables{Environment: t.Environment, Names: make([]PageName, 0, len(t.Names))}
	for _, n := range t.Names {
		v := PageName{Name: n.Name, Namespace: n.Namespace, Kind: n.Kind, Value: n.Value, Source: n.Source, Secret: n.Secret,
			Overrides: make([]PageEnvValue, 0, len(n.Overrides)), Uses: nil, State: n.State, Note: n.Note, Description: n.Description}
		for _, o := range n.Overrides {
			v.Overrides = append(v.Overrides, PageEnvValue{Env: o.Env, Value: o.Value, Secret: o.Secret})
		}
		for _, u := range n.Uses {
			v.Uses = append(v.Uses, PageUse{Kind: u.Kind, Name: u.Name})
		}
		out.Names = append(out.Names, v)
	}
	return out
}
