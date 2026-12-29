// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"

	"github.com/githugt/flowi/app/internal/vm"
)

// ExamplesService is the Examples tab of a request and the replayer feed. The rules live in vm.Examples; this turns a
// tab's node into the request it is for and hands the answers to the screen. It keeps no view of its own: each call
// reads the files and answers, so there is nothing to publish.
type ExamplesService struct {
	app *App
	vm  *vm.Examples
}

func newExamplesService(a *App) *ExamplesService {
	return &ExamplesService{app: a, vm: vm.NewExamples(a.backend)}
}

var errNotOpen = errors.New("that request is not open any more")

// target says which request a tab's node is, and the version it shows. The files are read after this, off the actor.
func (s *ExamplesService) target(node string) (vm.ExamplesTarget, error) {
	var tg vm.ExamplesTarget
	found := false
	s.app.requests.with(node, func(o *openRequest) {
		tg, found = vm.ExamplesTarget{Target: o.req.Target(), Version: o.req.Current()}, true
	})
	if !found {
		return tg, errNotOpen
	}
	return tg, nil
}

// List is the Examples tab: the examples with their outcomes, and the responses its sends saved. advanced adds how
// each stands with its schema.
func (s *ExamplesService) List(node string, advanced bool) (vm.ExamplesList, error) {
	tg, err := s.target(node)
	if err != nil {
		return vm.ExamplesList{}, err
	}
	return s.vm.List(tg, advanced)
}

// Open reads an example for the editor.
func (s *ExamplesService) Open(node, name string) (vm.ExampleEdit, error) {
	tg, err := s.target(node)
	if err != nil {
		return vm.ExampleEdit{}, err
	}
	return s.vm.Open(tg, name)
}

// Save writes an example and returns the name it was saved under.
func (s *ExamplesService) Save(node string, doc vm.ExampleDoc) (string, error) {
	tg, err := s.target(node)
	if err != nil {
		return "", err
	}
	return s.vm.Save(tg, doc)
}

// Delete removes an example from the collection's files; if the collection is in git it can be restored from there.
func (s *ExamplesService) Delete(node, name string) error {
	tg, err := s.target(node)
	if err != nil {
		return err
	}
	return s.vm.Delete(tg, name)
}

// Duplicate copies an example and returns the copy's name.
func (s *ExamplesService) Duplicate(node, name string) (string, error) {
	tg, err := s.target(node)
	if err != nil {
		return "", err
	}
	return s.vm.Duplicate(tg, name)
}

// SetDefault marks an example as the default (on) or clears the mark.
func (s *ExamplesService) SetDefault(node, name string, on bool) error {
	tg, err := s.target(node)
	if err != nil {
		return err
	}
	return s.vm.SetDefault(tg, name, on)
}

// New makes an example: how is "hand", "saved" (with the version and name of a saved response) or "schema". It
// returns the new example's name.
func (s *ExamplesService) New(node, how, version, saved string) (string, error) {
	tg, err := s.target(node)
	if err != nil {
		return "", err
	}
	return s.vm.New(tg, how, version, saved)
}

// Schema is the Schema panel for the outcome of doc; draft says doc is an edit not saved yet, so the impact of saving
// it is worked out.
func (s *ExamplesService) Schema(node string, doc vm.ExampleDoc, draft bool) (vm.SchemaView, error) {
	tg, err := s.target(node)
	if err != nil {
		return vm.SchemaView{}, err
	}
	return s.vm.Schema(tg, doc, draft), nil
}

// Beautify indents a JSON body. A body that is not JSON comes back unchanged with the reason as the error.
func (s *ExamplesService) Beautify(body string) (string, error) { return vm.BeautifyBody(body) }

// Specify keeps the inferred schema of doc's outcome as the person's own.
func (s *ExamplesService) Specify(node string, doc vm.ExampleDoc) error {
	tg, err := s.target(node)
	if err != nil {
		return err
	}
	return s.vm.Specify(tg, doc)
}

// SetSchemaRow changes the type or the "required" of a field of the specified schema.
func (s *ExamplesService) SetSchemaRow(node string, doc vm.ExampleDoc, path, typ string, required bool) error {
	tg, err := s.target(node)
	if err != nil {
		return err
	}
	return s.vm.SetSchemaRow(tg, doc, path, typ, required)
}

// AddNewFields adds the fields the examples have and the specified schema lacks, as optional ones.
func (s *ExamplesService) AddNewFields(node string, doc vm.ExampleDoc) error {
	tg, err := s.target(node)
	if err != nil {
		return err
	}
	return s.vm.AddNewFields(tg, doc)
}

// DropSpecified removes the person's schema; it is learned again from the examples.
func (s *ExamplesService) DropSpecified(node string, doc vm.ExampleDoc) error {
	tg, err := s.target(node)
	if err != nil {
		return err
	}
	return s.vm.DropSpecified(tg, doc)
}

// Try says which example the replayer would answer a sample call with, and why. example and status are what the
// X-Flowi-Example and X-Flowi-Status headers would ask for (empty and 0 for none).
func (s *ExamplesService) Try(node, body, query, example string, status int, sequence bool) (vm.ExampleTryView, error) {
	tg, err := s.target(node)
	if err != nil {
		return vm.ExampleTryView{}, err
	}
	return s.vm.Try(tg, body, query, example, status, sequence)
}

// Feed lists every request with its examples: what the replayer can serve and what it is missing.
func (s *ExamplesService) Feed() vm.FeedView { return s.vm.Feed() }

// GenerateMissing makes an example from its schema for each HTTP request that has none, and says how many.
func (s *ExamplesService) GenerateMissing() (int, error) { return s.vm.GenerateMissing() }

// PlanDocumented says what one example per documented response would make: how many, for which responses. Nothing is
// written.
func (s *ExamplesService) PlanDocumented() vm.DocumentedPlan { return s.vm.PlanDocumented() }

// GenerateDocumented makes an example for each response the kept API descriptions document that has none yet, and says
// what it made.
func (s *ExamplesService) GenerateDocumented() (vm.DocumentedPlan, error) {
	return s.vm.GenerateDocumented()
}
