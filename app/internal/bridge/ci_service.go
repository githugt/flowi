// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// CIService backs the "Run in CI…" dialog: the command line, the JUnit report, the job files and the secret variables a CI
// job needs for what is chosen in the window. It reads names, never a secret's value.
type CIService struct{ app *App }

// Plan is the CI plan for the rows named (the marked ones, else the tab in front) in the environment env ("" for none).
// A row that is a flow runs that flow; any other row of a collection runs the collection's flows; rows that belong to no
// collection (a screen, a draft) leave the plan at every flow of the workspace.
func (s *CIService) Plan(nodes []string, env string) (vm.CIPlan, error) {
	in := s.choice(nodes, env)
	infos, err := s.app.backend.Secrets() // off the actor: it reads the vault's names
	if err != nil {
		// The secrets are a help in the dialog, not what it is for: the commands still show.
		infos = nil
	}
	plan := vm.PlanCI(in, vm.CISecrets(infos, env))
	// Before: a job was handed out for a collection with no flow, which checks nothing.
	if len(in.Flows) == 0 && !s.hasFlow(in.Collection) {
		plan.Empty = "There is no flow here yet, so the job would run no request and no check. A check on a request runs in CI once a flow sends that request."
	}
	// Before: the command named an environment that only this computer had, and the job failed on a clean checkout.
	if env != "" && !s.shipped(in, env) {
		plan.Unshipped = env + " is not in the collection's folder, so the job will not find it. Open the environment, use \"Share with…\" and commit the file."
	}
	return plan, nil
}

// hasFlow says whether the collection named, or with no name any saved collection, has a flow.
func (s *CIService) hasFlow(collection string) bool {
	found := false
	s.app.actor.Do(func() {
		ws := s.app.workspace
		for _, c := range ws.Collections() {
			if len(c.Flows) > 0 && !ws.IsDraftCollection(c.Manifest.ID) && (collection == "" || c.Manifest.Name == collection) {
				found = true
			}
		}
	})
	return found
}

// shipped says whether a collection the plan runs carries env in its own folder, which is what a clean checkout reads.
// With no saved collection to ask, there is nothing to warn about.
func (s *CIService) shipped(in vm.CIInput, env string) bool {
	names := []string{in.Collection}
	for _, f := range in.Flows {
		names = append(names, f.Collection)
	}
	var ids []model.ID
	s.app.actor.Do(func() {
		ws := s.app.workspace
		for _, c := range ws.Collections() {
			all := in.Collection == "" && len(in.Flows) == 0
			if !ws.IsDraftCollection(c.Manifest.ID) && (all || slices.Contains(names, c.Manifest.Name)) {
				ids = append(ids, c.Manifest.ID)
			}
		}
	})
	for _, id := range ids {
		envs, _, err := s.app.backend.CollectionEnvironments(id)
		if err != nil || slices.ContainsFunc(envs, func(e model.Environment) bool { return e.Name == env }) {
			return true
		}
	}
	return len(ids) == 0
}

// choice turns the rows into what the plan is about.
func (s *CIService) choice(nodes []string, env string) vm.CIInput {
	in := vm.CIInput{Env: env}
	s.app.actor.Do(func() {
		ws := s.app.workspace
		for _, id := range nodes {
			n := ws.Node(id)
			c, ok := ws.Collection(n.Collection)
			if !ok || ws.IsDraftCollection(c.Manifest.ID) {
				continue
			}
			if n.Kind == vm.NodeFlow {
				if path := flowPathOf(c, n.Flow); path != "" && !hasCIFlow(in.Flows, c.Manifest.Name, path) {
					in.Flows = append(in.Flows, vm.CIFlow{Collection: c.Manifest.Name, Path: path})
				}
				continue
			}
			if in.Collection == "" {
				in.Collection = c.Manifest.Name
			}
		}
	})
	if len(in.Flows) > 0 {
		in.Collection = ""
	}
	return in
}

func flowPathOf(c model.Collection, id model.ID) string {
	for _, f := range c.Flows {
		if f.ID == id {
			return f.Path
		}
	}
	return ""
}

func hasCIFlow(list []vm.CIFlow, collection, path string) bool {
	for _, f := range list {
		if f.Collection == collection && f.Path == path {
			return true
		}
	}
	return false
}

// PlanTest is the `flowi test` plan for the environment env and the options chosen in the dialog.
func (s *CIService) PlanTest(env string, opts vm.CITestOptions) (vm.CITestPlan, error) {
	infos, err := s.app.backend.Secrets()
	if err != nil {
		infos = nil
	}
	return vm.PlanCITest(env, opts, vm.CISecrets(infos, env)), nil
}
