// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Docs is the library's documentation site: a collection as a folder of plain HTML pages. It is the backend that serves
// the notebooks, which the window already has; an app built without one cannot publish.
type Docs interface {
	DocsSite(collection model.ID, o flowi.DocsOptions) (flowi.DocSite, error)
}

var errNoDocs = errors.New("publishing documentation is not available here")

// docs is the backend of the documentation site, nil when the app was built without one (tests).
func (a *App) docs() Docs {
	d, _ := a.notebooks.(Docs)
	return d
}

// DocsAskView is what the Publish docs dialog needs to open: the collection and how much of each kind it has.
type DocsAskView struct {
	Collection string `json:"collection"`
	Name       string `json:"name"`
	Requests   int    `json:"requests"`
	Flows      int    `json:"flows"`
	Notebooks  int    `json:"notebooks"`
	// Folder is the folder offered, written relative to the collection's folder.
	Folder string `json:"folder"`
}

// DocsChoiceForm is the kinds of page the person ticked.
type DocsChoiceForm struct {
	Requests  bool `json:"requests"`
	Flows     bool `json:"flows"`
	Notebooks bool `json:"notebooks"`
}

// DocsPreviewView is what would be written, before anything is.
type DocsPreviewView struct {
	// Folder is the whole path the site would be written to.
	Folder string `json:"folder"`
	// Problem says why it cannot be written, "" when it can.
	Problem string         `json:"problem"`
	Listing vm.DocsListing `json:"listing"`
}

// DocsPublishedView is what was written.
type DocsPublishedView struct {
	Folder  string `json:"folder"`
	Files   int    `json:"files"`
	Message string `json:"message"`
	// CanReveal says the system can show the folder in its file manager.
	CanReveal bool `json:"canReveal"`
}

// DocsService publishes a collection as a documentation site.
type DocsService struct {
	app *App

	mu        sync.Mutex
	published string // the folder last written to: the only one Reveal shows
}

func newDocsService(a *App) *DocsService { return &DocsService{app: a} }

// collection finds the open collection with the id: its folder (Root), its name and what it holds.
func (s *DocsService) collection(id string) (model.Collection, bool) {
	var found model.Collection
	var ok bool
	s.app.actor.Do(func() {
		for _, c := range s.app.workspace.Collections() {
			if string(c.Manifest.ID) == id {
				found, ok = c, true
				return
			}
		}
	})
	return found, ok
}

// Ask says what the collection has to publish and the folder to offer.
func (s *DocsService) Ask(collection string) (DocsAskView, error) {
	if s.app.docs() == nil {
		return DocsAskView{}, errNoDocs
	}
	c, ok := s.collection(collection)
	if !ok {
		return DocsAskView{}, errors.New("that collection is not open")
	}
	v := DocsAskView{Collection: collection, Name: c.Manifest.Name, Requests: len(c.Requests), Flows: len(c.Flows), Folder: vm.DocsFolderDefault}
	if s.app.notebooks != nil {
		list, _ := s.app.notebooks.NotebookList(c.Manifest.ID) // a collection whose notebooks cannot be read has none to publish
		v.Notebooks = len(list)
	}
	return v, nil
}

// docsPlan is a site and where it would go.
type docsPlan struct {
	site    flowi.DocSite
	dir     string
	problem string
	listing vm.DocsListing
}

// plan makes the site of what is ticked and checks the folder it would go to. It writes nothing.
func (s *DocsService) plan(collection string, choice DocsChoiceForm, folder string) (docsPlan, error) {
	d := s.app.docs()
	if d == nil {
		return docsPlan{}, errNoDocs
	}
	c, ok := s.collection(collection)
	if !ok {
		return docsPlan{}, errors.New("that collection is not open")
	}
	p := docsPlan{listing: vm.DocsList(nil, vm.DocsTarget{})}
	place, err := vm.DocsPlaceOf(c.Root, folder)
	if err != nil {
		p.problem = err.Error()
		return p, nil
	}
	p.dir = place.Dir
	if !choice.Requests && !choice.Flows && !choice.Notebooks {
		p.problem = vm.DocsNothing
		return p, nil
	}
	site, err := d.DocsSite(c.Manifest.ID, flowi.DocsOptions{Requests: choice.Requests, Flows: choice.Flows, Notebooks: choice.Notebooks})
	if err != nil {
		return docsPlan{}, errors.New(vm.ErrorText(err))
	}
	p.site = site
	paths := make([]string, 0, len(site.Files))
	for _, f := range site.Files {
		paths = append(paths, f.Path)
	}
	target := docsTarget(place.Dir, paths)
	p.problem = vm.DocsRefusal(place, target)
	p.listing = vm.DocsList(paths, target)
	return p, nil
}

// docsTarget reads what is on disk where the pages would go: nothing is changed.
func docsTarget(dir string, paths []string) vm.DocsTarget {
	t := vm.DocsTarget{Has: map[string]bool{}}
	info, err := os.Stat(dir)
	if err != nil {
		return t
	}
	t.Exists, t.IsDir = true, info.IsDir()
	if !t.IsDir {
		return t
	}
	if entries, err := os.ReadDir(dir); err == nil {
		t.Entries = len(entries)
	}
	for _, p := range paths {
		if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); err == nil && !st.IsDir() {
			t.Has[p] = true
		}
	}
	return t
}

// Preview lists the pages that would be written for the kinds ticked, to the folder typed (relative to the
// collection's folder, or whole), and says whether the folder is refused and why. It writes nothing.
func (s *DocsService) Preview(collection string, choice DocsChoiceForm, folder string) (DocsPreviewView, error) {
	p, err := s.plan(collection, choice, folder)
	if err != nil {
		return DocsPreviewView{}, err
	}
	return DocsPreviewView{Folder: p.dir, Problem: p.problem, Listing: p.listing}, nil
}

// Publish writes the pages Preview lists. A folder Preview refuses is refused here, and a failure part-way writes
// nothing (the library writes the pages together). Credential-named values are redacted in the pages by the library.
func (s *DocsService) Publish(collection string, choice DocsChoiceForm, folder string) (DocsPublishedView, error) {
	p, err := s.plan(collection, choice, folder)
	if err != nil {
		return DocsPublishedView{}, err
	}
	if p.problem != "" {
		return DocsPublishedView{}, errors.New(p.problem)
	}
	if err := p.site.WriteTo(p.dir); err != nil {
		return DocsPublishedView{}, fmt.Errorf("publishing the documentation: %s", vm.ErrorText(err))
	}
	s.mu.Lock()
	s.published = p.dir
	s.mu.Unlock()
	return DocsPublishedView{Folder: p.dir, Files: len(p.site.Files), Message: vm.DocsDone(len(p.site.Files), p.dir), CanReveal: s.app.pickers.Reveal != nil}, nil
}

// Reveal shows the folder that was just written in the system's file manager. It shows no other folder.
func (s *DocsService) Reveal() error {
	s.mu.Lock()
	dir := s.published
	s.mu.Unlock()
	if dir == "" {
		return errors.New("nothing has been published yet")
	}
	if s.app.pickers.Reveal == nil {
		return errNoReveal
	}
	if err := s.app.pickers.Reveal(dir); err != nil {
		return fmt.Errorf("showing the folder: %w", err)
	}
	return nil
}
