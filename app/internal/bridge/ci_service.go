// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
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
	return vm.PlanCI(in, vm.CISecrets(infos, env)), nil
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
