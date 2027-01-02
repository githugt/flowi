// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// collectionEnvSource reads the environment files a collection ships in its
// own folder. The workspace's environments are global, so these are only
// offered for copying in; the flowi-lib backend has it.
type collectionEnvSource interface {
	CollectionEnvironments(collection model.ID) ([]model.Environment, diag.List, error)
}

// EnvOffer is the environments a mounted collection ships that the
// workspace does not have yet.
type EnvOffer struct {
	Collection   string   `json:"collection"` // the collection's id
	Name         string   `json:"name"`       // the collection's name
	Environments []string `json:"environments"`
}

// EnvironmentOffers lists, per collection, the environments it ships that
// the workspace lacks. A collection whose files cannot be read offers none.
func (s *WorkspaceService) EnvironmentOffers() []EnvOffer {
	out := []EnvOffer{}
	src, ok := s.app.backend.(collectionEnvSource)
	if !ok {
		return out
	}
	cols, have := s.collectionsAndEnvNames()
	for _, c := range cols {
		envs, _, err := src.CollectionEnvironments(c.Manifest.ID)
		if err != nil {
			continue // an unreadable folder is reported by the Problems panel, not offered
		}
		if names := newEnvNames(envs, have); len(names) > 0 {
			out = append(out, EnvOffer{Collection: string(c.Manifest.ID), Name: c.Manifest.Name, Environments: names})
		}
	}
	return out
}

// ImportEnvironments copies the environments collection ships that the
// workspace lacks into the workspace, and returns their names. Secret
// variables come over as declarations: their values are set in the
// environment's tab, into the vault.
func (s *WorkspaceService) ImportEnvironments(collection string) ([]string, error) {
	src, ok := s.app.backend.(collectionEnvSource)
	if !ok {
		return nil, fmt.Errorf("this window cannot read a collection's environments")
	}
	envs, _, err := src.CollectionEnvironments(model.ID(collection))
	if err != nil {
		return nil, fmt.Errorf("reading the collection's environments: %w", err)
	}
	_, have := s.collectionsAndEnvNames()
	added := []string{}
	// A child comes after its base, so its "builds on" can be written when it is created.
	for _, e := range inBaseOrder(envs, have) {
		if slices.Contains(have, e.Name) {
			continue
		}
		if err := s.copyEnvironment(e, have); err != nil {
			s.app.actor.Do(s.app.workspace.Load)
			return added, fmt.Errorf("adding environment %q: %w", e.Name, err)
		}
		have = append(have, e.Name)
		added = append(added, e.Name)
	}
	s.app.actor.Do(s.app.workspace.Load) // nothing watches the environments directory
	return added, nil
}

// inBaseOrder puts every environment after the one it builds on, when both are in envs. Environments that build on
// nothing, or on one the workspace already has, keep their order. A loop stays as it is: the engine reports it.
func inBaseOrder(envs []model.Environment, have []string) []model.Environment {
	out := make([]model.Environment, 0, len(envs))
	placed := map[string]bool{}
	for _, n := range have {
		placed[n] = true
	}
	pending := slices.Clone(envs)
	for len(pending) > 0 {
		progress := false
		rest := pending[:0:0]
		for _, e := range pending {
			waits := e.Extends != "" && !placed[e.Extends] && slices.ContainsFunc(pending, func(x model.Environment) bool { return x.Name == e.Extends })
			if waits {
				rest = append(rest, e)
				continue
			}
			out, placed[e.Name], progress = append(out, e), true, true
		}
		if !progress {
			return append(out, rest...)
		}
		pending = rest
	}
	return out
}

// copyEnvironment creates e in the workspace with its colour, its base and its variables with their kinds. have
// is what the workspace holds: a base it lacks is left out, because the file would name an environment that does
// not exist. It calls the backend, so it runs off the actor.
func (s *WorkspaceService) copyEnvironment(e model.Environment, have []string) error {
	file, err := s.app.backend.NewEnvironment(e.Name)
	if err != nil {
		return err
	}
	created := model.Environment{Meta: model.Meta{Name: e.Name}, File: file}
	if i := slices.IndexFunc(s.app.backend.Environments(), func(x model.Environment) bool { return x.File == file }); i >= 0 {
		created = s.app.backend.Environments()[i] // keeps the fresh id NewEnvironment gave it
	}
	// Before: colour, "builds on" and kinds were dropped, so a shipped prod lost its colour and numbers became text.
	created.Colour = e.Colour
	if slices.Contains(have, e.Extends) {
		created.Extends = e.Extends
	}
	created.Vars = make([]model.EnvVar, len(e.Vars))
	for i, v := range e.Vars {
		created.Vars[i] = model.EnvVar{Name: v.Name, Value: v.Value, Secret: v.Secret, Kind: v.Kind}
	}
	return s.app.backend.SaveEnvironment(created, false)
}

// collectionsAndEnvNames is the mounted collections (not the drafts) and the
// workspace's environment names, read on the actor.
func (s *WorkspaceService) collectionsAndEnvNames() ([]model.Collection, []string) {
	var cols []model.Collection
	var names []string
	s.app.actor.Do(func() {
		ws := s.app.workspace
		for _, c := range ws.Collections() {
			if !ws.IsDraftCollection(c.Manifest.ID) {
				cols = append(cols, c)
			}
		}
		names = slices.Clone(ws.Environments())
	})
	return cols, names
}

func newEnvNames(envs []model.Environment, have []string) []string {
	var out []string
	for _, e := range envs {
		if !slices.Contains(have, e.Name) {
			out = append(out, e.Name)
		}
	}
	return out
}

// Unset lists the env.* and secret.* variables the workspace's requests and
// flows use that environment node (with its unsaved edits) does not define,
// so its tab can offer them as rows to fill in.
func (s *EnvironmentService) Unset(node string) []MissingVar {
	out := []MissingVar{}
	s.with(node, func(e *vm.Environment) {
		var vars, secrets []string
		for _, r := range e.Rows() {
			if r.Secret {
				secrets = append(secrets, r.Name)
			} else {
				vars = append(vars, r.Name)
			}
		}
		// Before: a value had from the environment this one builds on was asked for again.
		for _, v := range e.Inherited() {
			if v.Secret {
				secrets = append(secrets, v.Name)
			} else {
				vars = append(vars, v.Name)
			}
		}
		var defined []string
		for _, n := range vars {
			defined = append(defined, "env."+n)
		}
		for _, n := range secrets {
			defined = append(defined, "secret."+n)
		}
		served := vm.ServedBy(defined, namesInUse(s.app.workspace.Collections()))
		checked := vm.NewNameChecker(vars, secrets)
		for _, m := range missingVars(workspaceTexts(collectionsNamed(s.app.workspace.Collections(), served)), checked) {
			if strings.HasPrefix(m.Expr, "env.") || strings.HasPrefix(m.Expr, "secret.") {
				out = append(out, m) // a bare name is mostly a request's or flow's input, not the environment's
			}
		}
	})
	return out
}

// namesInUse is the env.x and secret.x names each collection's requests and flows use. A bare name is left out: it is
// mostly a request's or flow's input, not the environment's.
func namesInUse(cols []model.Collection) []vm.CollectionNames {
	var out []vm.CollectionNames
	for _, c := range cols {
		u := vm.CollectionNames{Collection: c.Manifest.Name}
		for _, m := range missingVars(workspaceTexts([]model.Collection{c}), func(string) bool { return false }) {
			if strings.HasPrefix(m.Expr, "env.") || strings.HasPrefix(m.Expr, "secret.") {
				u.Names = append(u.Names, m.Expr)
			}
		}
		if len(u.Names) > 0 {
			out = append(out, u)
		}
	}
	return out
}

// collectionsNamed are the collections of cols that served speaks of.
func collectionsNamed(cols []model.Collection, served []vm.CollectionNames) []model.Collection {
	var out []model.Collection
	for _, c := range cols {
		if slices.ContainsFunc(served, func(u vm.CollectionNames) bool { return u.Collection == c.Manifest.Name }) {
			out = append(out, c)
		}
	}
	return out
}

// workspaceTexts is every templated text of every request version and flow step.
func workspaceTexts(cols []model.Collection) []string {
	var texts []string
	for _, c := range cols {
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				texts = append(texts, templatedTexts(v)...)
			}
		}
		for _, f := range c.Flows {
			texts = appendNodeTexts(texts, f.Nodes)
		}
	}
	return texts
}

func appendNodeTexts(texts []string, nodes []model.Node) []string {
	for n := range model.Walk(nodes) {
		texts = appendFieldTexts(texts, n.Params)
		if n.Request != nil {
			for _, kv := range n.Request.With {
				texts = append(texts, kv.Value)
			}
		}
	}
	return texts
}

// appendFieldTexts adds the strings anywhere in a step's free-form options.
func appendFieldTexts(texts []string, fields []model.Field) []string {
	for _, f := range fields {
		texts = appendValueTexts(texts, f.Value)
	}
	return texts
}

func appendValueTexts(texts []string, v any) []string {
	switch x := v.(type) {
	case string:
		return append(texts, x)
	case []any:
		for _, e := range x {
			texts = appendValueTexts(texts, e)
		}
	case []model.Field:
		return appendFieldTexts(texts, x)
	}
	return texts
}

// EnvShareView is how sharing an environment with a collection ended.
type EnvShareView struct {
	File   string   `json:"file"`
	Exists bool     `json:"exists"` // a file of that name is already there and was not touched: ask, then share with overwrite
	Notes  []string `json:"notes"`
}

// ShareTargets are the mounted collections an environment can be shared with: not the drafts, which have no folder to
// commit.
func (s *EnvironmentService) ShareTargets() []Choice {
	cols, _ := (&WorkspaceService{app: s.app}).collectionsAndEnvNames()
	out := []Choice{}
	for _, c := range cols {
		out = append(out, Choice{ID: string(c.Manifest.ID), Label: c.Manifest.Name, Path: c.Manifest.Name})
	}
	return out
}

// Share writes the open environment into the collection's own environments folder, so it travels with the collection.
// Secrets go as declarations with no values. The environment must be saved: what is shared is the file's content, not
// the edits on the screen. A file already there is kept unless overwrite is set.
//
// Before: environments could be imported from a collection but never exported to one.
func (s *EnvironmentService) Share(node, collection string, overwrite bool) (EnvShareView, error) {
	var name string
	var dirty, found bool
	s.with(node, func(e *vm.Environment) { name, dirty, found = e.Name(), e.Dirty(), true })
	switch {
	case !found:
		return EnvShareView{}, fmt.Errorf("%q is not open", node)
	case dirty:
		return EnvShareView{}, fmt.Errorf("save %s first: sharing writes what is saved, not the edits on the screen", name)
	}
	file, exists, notes, err := s.app.backend.ShareEnvironment(model.ID(collection), name, overwrite)
	if err != nil {
		return EnvShareView{}, err
	}
	return EnvShareView{File: file, Exists: exists, Notes: nonNil(notes)}, nil
}
