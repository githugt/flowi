// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"os"
	"path/filepath"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/bridge"
)

// Workspaces is a made-up set of workspaces in a temporary config folder, so that the window's list, switch and remove
// can be tried in the browser. "Switch" there only records the choice: nothing restarts.
type Workspaces struct {
	List bridge.WorkspaceList
	File bridge.WorkspaceFile
	dir  string
}

// NewWorkspaces makes the folder with the open workspace, "UI development", and two others.
func NewWorkspaces() (*Workspaces, error) {
	dir, err := os.MkdirTemp("", "flowi-uidev-workspaces-")
	if err != nil {
		return nil, err
	}
	cat := flowi.NewWorkspaces(settings.Paths{ConfigDir: dir})
	open, err := cat.Create("UI development")
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"Client work", "Scratchpad"} {
		if _, err := cat.Create(name); err != nil {
			return nil, err
		}
	}
	if _, err := cat.Use(open.Name); err != nil {
		return nil, err
	}
	return &Workspaces{List: bridge.WorkspaceList{Catalog: cat}, File: &fileOf{cat: cat, open: open}, dir: dir}, nil
}

// Close removes the folder.
func (w *Workspaces) Close() error { return os.RemoveAll(w.dir) }

// fileOf stands for workspace.yaml of the open workspace.
type fileOf struct {
	cat  *flowi.Workspaces
	open flowi.WorkspaceInfo
}

func (f *fileOf) Rename(name string) error {
	_, err := f.cat.Rename(f.open.Name, name)
	return err
}

func (f *fileOf) SetAvatar(avatar string) error {
	_, err := f.cat.SetAvatar(f.open.Name, avatar)
	return err
}

func (f *fileOf) Folder() string { return filepath.Clean(f.open.Path) }
