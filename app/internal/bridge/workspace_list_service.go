// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	flowi "github.com/githugt/flowi/lib"
)

// WorkspaceList is what the window needs to list, make, rename, switch and remove workspaces. It is the set of workspaces
// under the config folder (flowi.Workspaces), the name of the one that is open, and what to do to open another: the app
// quits and starts itself again (see SetRelaunch).
//
// Before: the window had one workspace, default-workspace, and could rename it and nothing else.
type WorkspaceList struct {
	Catalog *flowi.Workspaces
	Environ []string // the process environment: FLOWI_WORKSPACE there pins the workspace a run opens
}

// WithWorkspaces lets the window manage workspaces. Without it (tests) the service says it is not available.
func WithWorkspaces(w WorkspaceList) Option {
	return func(o *appOptions) { o.workspaces = &w }
}

var errNoWorkspaceList = errors.New("the list of workspaces is not available here")

// WorkspaceItem is one line of the window's list of workspaces.
type WorkspaceItem struct {
	Name        string `json:"name"`    // the folder: what never changes
	Display     string `json:"display"` // what the person called it
	Collections int    `json:"collections"`
	Open        bool   `json:"open"`   // the one this window shows now
	Next        bool   `json:"next"`   // the one that opens at the next start
	Hidden      bool   `json:"hidden"` // removed from the list, folder kept
	Path        string `json:"path"`
	Avatar      string `json:"avatar"` // the character the person chose; empty: the window picks one from the folder's name
}

// WorkspaceRemoved says what Remove did, for the toast.
type WorkspaceRemoved struct {
	Display string `json:"display"`
	Path    string `json:"path"`
	Files   bool   `json:"files"`   // the folder was removed as well
	Trashed bool   `json:"trashed"` // to the system's trash; false with files means it was erased
}

// WorkspaceListService is the window's way to the set of workspaces.
type WorkspaceListService struct {
	app      *App
	relaunch atomic.Bool
}

// Relaunching says whether the app is quitting in order to start again, with another workspace.
func (a *App) Relaunching() bool { return a.workspaceList.relaunch.Load() }

// WorkspaceList is the service that lists, makes, switches and removes workspaces.
func (a *App) WorkspaceList() *WorkspaceListService { return a.workspaceList }

func (s *WorkspaceListService) catalog() (*flowi.Workspaces, error) {
	if s.app.workspaces == nil || s.app.workspaces.Catalog == nil {
		return nil, errNoWorkspaceList
	}
	return s.app.workspaces.Catalog, nil
}

// openName is the folder name of the workspace this window shows.
func (s *WorkspaceListService) openName() string {
	if s.app.wsFile == nil {
		return ""
	}
	return filepath.Base(s.app.wsFile.Folder())
}

func (s *WorkspaceListService) itemOf(w flowi.WorkspaceInfo) WorkspaceItem {
	return WorkspaceItem{Name: w.Name, Display: w.Display, Collections: w.Collections, Open: w.Name == s.openName(), Next: w.Active, Hidden: w.Hidden, Path: w.Path, Avatar: w.Avatar}
}

// List returns every workspace, those that were removed from the list last and marked so.
func (s *WorkspaceListService) List() ([]WorkspaceItem, error) {
	cat, err := s.catalog()
	if err != nil {
		return nil, err
	}
	all, err := cat.List(true)
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceItem, 0, len(all))
	for _, w := range all {
		out = append(out, s.itemOf(w))
	}
	// The open one first, then the visible ones by name, then those that were removed from the list.
	stable := func(a, b WorkspaceItem) int {
		rank := func(i WorkspaceItem) int {
			switch {
			case i.Hidden:
				return 2
			case i.Open:
				return 0
			}
			return 1
		}
		return rank(a) - rank(b)
	}
	slices.SortStableFunc(out, stable)
	return out, nil
}

// Create makes a workspace; it does not switch to it.
func (s *WorkspaceListService) Create(display string) (WorkspaceItem, error) {
	cat, err := s.catalog()
	if err != nil {
		return WorkspaceItem{}, err
	}
	w, err := cat.Create(display)
	if err != nil {
		return WorkspaceItem{}, err
	}
	return s.itemOf(w), nil
}

// Rename gives a workspace another name. The open one is renamed through the workspace itself, which holds its file.
func (s *WorkspaceListService) Rename(ref, display string) error {
	cat, err := s.catalog()
	if err != nil {
		return err
	}
	w, err := cat.Resolve(ref, false)
	if err != nil {
		return err
	}
	if w.Name == s.openName() && s.app.wsFile != nil {
		if _, err := cat.Resolve(display, false); err == nil && !strings.EqualFold(display, w.Display) {
			return fmt.Errorf("%w: %q", flowi.ErrWorkspaceNameTaken, display)
		}
		return s.app.wsFile.Rename(display)
	}
	_, err = cat.Rename(ref, display)
	return err
}

// SetAvatar chooses the character that stands for a workspace; an empty id goes back to the automatic one. The open one is
// changed through the workspace itself, which holds its file: writing the file under it would be undone by its next save.
func (s *WorkspaceListService) SetAvatar(ref, avatar string) error {
	cat, err := s.catalog()
	if err != nil {
		return err
	}
	w, err := cat.Resolve(ref, false)
	if err != nil {
		return err
	}
	if w.Name == s.openName() && s.app.wsFile != nil {
		return s.app.wsFile.SetAvatar(avatar)
	}
	_, err = cat.SetAvatar(ref, avatar)
	return err
}

// Switch chooses another workspace and restarts the app into it. Flow edits that are not saved are kept as drafts, as a
// quit keeps them; environment edits cannot be kept, so they stop the switch.
func (s *WorkspaceListService) Switch(ref string) error {
	cat, err := s.catalog()
	if err != nil {
		return err
	}
	if pinned := envValue(s.app.workspaces.Environ, flowi.WorkspaceEnvironmentName); pinned != "" {
		return fmt.Errorf("%s is set to %q, so every start opens that workspace: unset it to switch", flowi.WorkspaceEnvironmentName, pinned)
	}
	w, err := cat.Resolve(ref, false)
	if err != nil {
		return err
	}
	if w.Name == s.openName() {
		return nil
	}
	if n := s.app.DirtyEnvironments(); n > 0 {
		return errors.New("an environment has changes that cannot be kept: save or discard them first")
	}
	s.app.KeepEdits()
	if err := s.app.KeepFlowEdits(); err != nil {
		return fmt.Errorf("keeping the unsaved changes: %w", err)
	}
	if _, err := cat.Use(w.Name); err != nil {
		return err
	}
	s.relaunch.Store(true)
	if s.app.quit != nil {
		s.app.quit()
	}
	return nil
}

// Remove takes a workspace out of the list. With files its folder goes too: to the system's trash, or erased where there
// is none. The open workspace cannot be removed.
func (s *WorkspaceListService) Remove(ref string, files bool) (WorkspaceRemoved, error) {
	cat, err := s.catalog()
	if err != nil {
		return WorkspaceRemoved{}, err
	}
	w, err := cat.Resolve(ref, true)
	if err != nil {
		return WorkspaceRemoved{}, err
	}
	if w.Name == s.openName() {
		return WorkspaceRemoved{}, fmt.Errorf("%w: switch to another one first", flowi.ErrWorkspaceInUse)
	}
	r, err := cat.Remove(ref, files)
	if err != nil {
		return WorkspaceRemoved{}, err
	}
	return WorkspaceRemoved{Display: r.Info.Display, Path: r.Info.Path, Files: r.Files, Trashed: r.Trashed}, nil
}

// Restore lists a workspace that was removed without its files again.
func (s *WorkspaceListService) Restore(ref string) error {
	cat, err := s.catalog()
	if err != nil {
		return err
	}
	_, err = cat.Restore(ref)
	return err
}

func envValue(environ []string, key string) string {
	for i := len(environ) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(environ[i], key+"="); ok {
			return v
		}
	}
	return ""
}
