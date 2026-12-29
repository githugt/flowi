// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

// Notebooks in the UI-development server are the library's own, over the example collection (the user-creation API, with
// its demo server in this process) in a workspace of their own in a temporary folder: a block really runs, a check
// really passes or fails, and a form really rewrites the page. The made-up "Demo shop" stands for that collection, so
// the sidebar and the collection page show them. Nothing is kept: the folder goes when the server stops.
//
// Before: the notebook screens could not be seen working without a real workspace and a server to send to.
type notebookBox struct {
	once sync.Once
	dir  string
	ws   *flowi.Workspace
	id   model.ID
	env  string
	err  error
}

// open makes the workspace, opens the example and writes two notebooks into it, on first use.
func (s *notebookBox) open() (*flowi.Workspace, model.ID, error) {
	s.once.Do(func() {
		dir, err := os.MkdirTemp("", sandboxPrefix+"notebooks-")
		if err != nil {
			s.err = fmt.Errorf("making the notebook sandbox: %w", err)
			return
		}
		s.dir = dir
		ws, _, err := flowi.OpenWorkspace(context.Background(), flowi.WorkspaceOptions{Paths: settings.Paths{ConfigDir: filepath.Join(dir, "config")}, Home: dir})
		if err != nil {
			s.err = fmt.Errorf("opening the notebook sandbox: %w", err)
			return
		}
		ex, err := ws.Examples().Open()
		if err != nil {
			s.err = fmt.Errorf("opening the example for the notebooks: %w", err)
			return
		}
		s.ws, s.id, s.env = ws, ex.Collection, ex.Env
		nb := ws.Notebooks()
		if _, err := nb.New(s.id, "sign-in", "Sign in", flowi.NotebookSteps, []flowi.NotebookStep{{Kind: "request", Target: "auth/login"}, {Kind: "request", Target: "auth/verify"}}); err != nil {
			s.err = fmt.Errorf("making the first notebook: %w", err)
			return
		}
		if _, err := nb.New(s.id, "guides/call-login", "Call login", flowi.NotebookHowTo, []flowi.NotebookStep{{Kind: "request", Target: "auth/login"}}); err != nil {
			s.err = fmt.Errorf("making the second notebook: %w", err)
		}
	})
	return s.ws, s.id, s.err
}

// realID is the example's collection id for the made-up collection's, and "" for any other collection (it has no notebooks).
func (s *notebookBox) realID(id model.ID) (*flowi.Workspace, model.ID, error) {
	if id != "C-demo" {
		return nil, "", nil
	}
	return s.open()
}

// NotebookTargets lists what the example collection has to run.
func (b *Backend) NotebookTargets(id model.ID) ([]flowi.NotebookTarget, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return nil, err
	}
	return ws.Notebooks().Targets(coll)
}

// NotebookList lists the notebooks of the example collection.
func (b *Backend) NotebookList(id model.ID) ([]flowi.NotebookInfo, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return nil, err
	}
	return ws.Notebooks().List(coll)
}

// NotebookRead reads a notebook of the example collection.
func (b *Backend) NotebookRead(id model.ID, name string) (flowi.NotebookPage, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return flowi.NotebookPage{}, fmt.Errorf("%q: %w", name, flowi.ErrNoNotebook)
	}
	if err != nil {
		return flowi.NotebookPage{}, err
	}
	return ws.Notebooks().Read(coll, name)
}

// NotebookSave writes a notebook of the example collection.
func (b *Backend) NotebookSave(id model.ID, name, text string, create bool) error {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return fmt.Errorf("this collection has no notebooks in the UI-development server: %w", flowi.ErrNoNotebook)
	}
	if err != nil {
		return err
	}
	return ws.Notebooks().Save(coll, name, text, create)
}

// NotebookMove renames a notebook of the example collection.
func (b *Backend) NotebookMove(id model.ID, from, to string) error {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return fmt.Errorf("this collection has no notebooks in the UI-development server: %w", flowi.ErrNoNotebook)
	}
	if err != nil {
		return err
	}
	return ws.Notebooks().Move(coll, from, to)
}

// NotebookDuplicate copies a notebook of the example collection.
func (b *Backend) NotebookDuplicate(id model.ID, name string) (string, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return "", fmt.Errorf("this collection has no notebooks in the UI-development server: %w", flowi.ErrNoNotebook)
	}
	if err != nil {
		return "", err
	}
	return ws.Notebooks().Duplicate(coll, name)
}

// NotebookDelete moves a notebook of the example collection to the trash.
func (b *Backend) NotebookDelete(id model.ID, name string) error {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return fmt.Errorf("this collection has no notebooks in the UI-development server: %w", flowi.ErrNoNotebook)
	}
	if err != nil {
		return err
	}
	_, err = ws.Trash().DeleteNotebook(coll, name)
	return err
}

// NotebookRun runs blocks against the example's demo server; the environment is always the example's, whatever the
// window has selected, because the made-up environments point nowhere.
func (b *Backend) NotebookRun(ctx context.Context, id model.ID, name, text string, o flowi.NotebookRunOptions) (flowi.NotebookRun, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return flowi.NotebookRun{}, fmt.Errorf("%q: %w", name, flowi.ErrNoNotebook)
	}
	if err != nil {
		return flowi.NotebookRun{}, err
	}
	o.Env = b.notebooks.env
	return ws.Notebooks().RunIn(ctx, coll, name, text, o)
}

// NotebookHTML is the library's page.
func (b *Backend) NotebookHTML(name, text string) string {
	ws, _, err := b.notebooks.open()
	if err != nil {
		return ""
	}
	return ws.Notebooks().HTML(name, text)
}

// NotebookPreview is the library's reading of the page text.
func (b *Backend) NotebookPreview(name, text string) flowi.NotebookPage {
	ws, _, err := b.notebooks.open()
	if err != nil {
		return flowi.NotebookPage{Name: name, Text: text}
	}
	return ws.Notebooks().Preview(name, text)
}

// NotebookNeeds reads what a request or flow of the example needs.
func (b *Backend) NotebookNeeds(id model.ID, text, kind, target string, before int) ([]flowi.NotebookNeed, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return nil, err
	}
	return ws.Notebooks().NeedsIn(coll, text, kind, target, before)
}

// NotebookSetBlock rewrites a block of a page text.
func (b *Backend) NotebookSetBlock(text string, index int, e flowi.NotebookBlockEdit) (string, error) {
	ws, _, err := b.notebooks.open()
	if err != nil {
		return "", err
	}
	return ws.Notebooks().SetBlockIn(text, index, e)
}

// NotebookRemoveBlock removes a block of a page text.
func (b *Backend) NotebookRemoveBlock(text string, index int) (string, error) {
	ws, _, err := b.notebooks.open()
	if err != nil {
		return "", err
	}
	return ws.Notebooks().RemoveBlockIn(text, index)
}

// NotebookAddStep adds a block for a request or flow of the example to a page text.
func (b *Backend) NotebookAddStep(id model.ID, text string, after int, step flowi.NotebookStep) (string, int, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return "", 0, flowi.ErrNoNotebook
	}
	if err != nil {
		return "", 0, err
	}
	return ws.Notebooks().AddStepIn(coll, text, after, step)
}

// NotebookNew makes a notebook in the example collection.
func (b *Backend) NotebookNew(id model.ID, name, title string, style flowi.NotebookStyle, steps []flowi.NotebookStep) (flowi.NotebookPage, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		return flowi.NotebookPage{}, flowi.ErrNoNotebook
	}
	if err != nil {
		return flowi.NotebookPage{}, err
	}
	return ws.Notebooks().New(coll, name, title, style, steps)
}

// DocsSite is the library's documentation site of the example collection; the made-up collections have none to publish.
func (b *Backend) DocsSite(id model.ID, o flowi.DocsOptions) (flowi.DocSite, error) {
	ws, coll, err := b.notebooks.realID(id)
	if ws == nil {
		if err == nil {
			err = fmt.Errorf("the made-up collection %q has no pages to publish: open the example", id)
		}
		return flowi.DocSite{}, err
	}
	return ws.Exports().DocsOf(coll, o)
}
