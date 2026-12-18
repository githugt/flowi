// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"crypto/rand"
	"time"

	yamlcodec "github.com/githugt/flowi/lib/internal/codec/yaml"
	"github.com/githugt/flowi/lib/internal/ids"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/workspace"
)

// WorkspaceInfo is one workspace as the list shows it: its folder name (what the command line takes), the name the
// person gave it, and whether it is the one the next start opens.
type WorkspaceInfo = workspace.Info

// RemoveWorkspaceResult says what removing a workspace did.
type RemoveWorkspaceResult = workspace.RemoveResult

// Errors of the workspace list, for errors.Is.
var (
	ErrNoSuchWorkspace     = workspace.ErrUnknown
	ErrWorkspaceInUse      = workspace.ErrActive
	ErrWorkspaceNameTaken  = workspace.ErrNameTaken
	ErrWorkspaceNeedsAName = workspace.ErrNoName
)

// WorkspaceEnvironmentName is the environment variable that names the workspace to open for one run.
const WorkspaceEnvironmentName = workspace.EnvWorkspace

// Workspaces manages the set of workspaces under a config folder: list, make, rename, choose the one that opens, put
// one away and remove one. It opens none of them; OpenWorkspace does, by the name Selected gives.
//
// Before: there was one workspace, `default-workspace`, and nothing could make, choose or remove another.
type Workspaces struct{ cat *workspace.Catalog }

// NewWorkspaces returns the workspace list of the config folder in paths.
func NewWorkspaces(paths settings.Paths) *Workspaces {
	return &Workspaces{cat: workspace.NewCatalog(paths, yamlcodec.New(settings.Schema()), ids.NewSource(time.Now, rand.Reader))}
}

// List returns the workspaces, the active one first. Those that were put away are listed only when hidden is true.
func (w *Workspaces) List(hidden bool) ([]WorkspaceInfo, error) { return w.cat.List(hidden) }

// Resolve finds a workspace by its folder name or its display name.
func (w *Workspaces) Resolve(ref string, hidden bool) (WorkspaceInfo, error) {
	return w.cat.Resolve(ref, hidden)
}

// Selected is the folder name of the workspace to open: ref if given (a flag), else FLOWI_WORKSPACE in environ, else
// the one chosen with Use, else the default. An unknown ref is an error.
func (w *Workspaces) Selected(ref string, environ []string) (string, error) {
	return w.cat.Selected(ref, environ)
}

// Create makes a workspace named display.
func (w *Workspaces) Create(display string) (WorkspaceInfo, error) { return w.cat.Create(display) }

// Rename gives a workspace a new display name; its folder does not move.
func (w *Workspaces) Rename(ref, display string) (WorkspaceInfo, error) {
	return w.cat.Rename(ref, display)
}

// SetAvatar chooses the character that stands for a workspace (empty: the automatic one); its folder does not move.
func (w *Workspaces) SetAvatar(ref, avatar string) (WorkspaceInfo, error) {
	return w.cat.SetAvatar(ref, avatar)
}

// Use chooses the workspace that the next start opens.
func (w *Workspaces) Use(ref string) (WorkspaceInfo, error) { return w.cat.Use(ref) }

// Remove takes a workspace out of the list and leaves its folder on the disk; with files it removes the folder too, to
// the system's trash or, where there is none, for good. The workspace in use cannot be removed.
func (w *Workspaces) Remove(ref string, files bool) (RemoveWorkspaceResult, error) {
	return w.cat.Remove(ref, files)
}

// Restore lists a workspace that was put away again.
func (w *Workspaces) Restore(ref string) (WorkspaceInfo, error) { return w.cat.Restore(ref) }
