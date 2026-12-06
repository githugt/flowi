// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"slices"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/sites"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// The namespaces a template reads a configured value from.
const (
	ReadEnv        = "env"            // {{env.name}}: a variable of the selected environment
	ReadCollection = "collection_var" // {{collection_var.name}}: a variable the collection declares
	ReadSecret     = "secret"         // {{secret.name}}: a secret of the selected environment
)

// VariableRead is a file that reads one configured value: {{env.name}}, {{collection_var.name}} or {{secret.name}}
// written in a request, a flow or a named authentication.
type VariableRead struct {
	Namespace string // ReadEnv, ReadCollection or ReadSecret
	Name      string
	Kind      string // UseRequest, UseFlow or UseAuth
	Owner     string // the request's or flow's path, or the authentication's name
	// Guarded is set when every read in the file is under ?? or ?., so a value that is missing is no error.
	Guarded bool
}

// VariableReads lists what the requests, flows and named authentications of a collection read from the environment,
// from the collection's variables and from the secrets, one entry for each file and name. It reads the templates the
// way the engine does, so text that only looks like a reference (a description that mentions env.base_url) is not
// one. A template that does not parse is skipped: validation reports it.
func (w *Workspace) VariableReads(collection model.ID) ([]VariableRead, error) {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return nil, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	return VariableReadsOf(c), nil
}

// VariableReadsOf is VariableReads for a collection already in hand.
func VariableReadsOf(c model.Collection) []VariableRead {
	owners := map[string]VariableRead{} // a file → who it is
	for _, r := range c.Requests {
		owners[r.File] = VariableRead{Kind: UseRequest, Owner: r.Path}
	}
	for _, f := range c.Flows {
		owners[f.File] = VariableRead{Kind: UseFlow, Owner: f.Path}
	}
	var found []VariableRead
	add := func(src string, expression bool, who VariableRead) {
		refs, err := template.References(src, expression)
		if err != nil {
			return
		}
		for _, ref := range refs {
			if len(ref.Path) < 2 || !slices.Contains([]string{ReadEnv, ReadCollection, ReadSecret}, ref.Path[0]) {
				continue
			}
			found = append(found, VariableRead{Namespace: ref.Path[0], Name: ref.Path[1], Kind: who.Kind, Owner: who.Owner, Guarded: ref.Guarded})
		}
	}
	for _, s := range sites.Templates(c) {
		if who, ok := owners[s.File]; ok {
			add(s.Src, s.Expression, who)
		}
	}
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			if v.Auth != nil {
				for _, kv := range v.Auth.Params {
					add(kv.Value, false, VariableRead{Kind: UseRequest, Owner: r.Path})
				}
			}
		}
	}
	for _, a := range c.Auths {
		for _, kv := range a.Auth.Params {
			add(kv.Value, false, VariableRead{Kind: UseAuth, Owner: a.Name})
		}
	}
	return mergeReads(found)
}

// mergeReads keeps one entry for each file and name: it is guarded only when every read of it is, and the list is in
// a stable order.
func mergeReads(found []VariableRead) []VariableRead {
	var out []VariableRead
	for _, r := range found {
		i := slices.IndexFunc(out, func(x VariableRead) bool {
			return x.Namespace == r.Namespace && x.Name == r.Name && x.Kind == r.Kind && x.Owner == r.Owner
		})
		if i < 0 {
			out = append(out, r)
			continue
		}
		out[i].Guarded = out[i].Guarded && r.Guarded
	}
	slices.SortFunc(out, func(a, b VariableRead) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Owner, b.Owner))
	})
	return out
}
