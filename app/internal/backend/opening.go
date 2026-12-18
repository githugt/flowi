// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"errors"
	"path/filepath"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/workspace"
)

// Opening is a workspace that is being opened on a goroutine of its own, so the window can show first. Calls that need
// the workspace wait for it; they run on workers, never on the UI goroutine (see uithread), so the window stays alive.
//
// Before: the app read every collection before it created its window, so a big workspace meant a blank screen.
//
// It also stands in for the workspace where the bridge takes its optional parts (the workspace file, spec overlays, the
// collection variables).
type Opening struct {
	sessionDir string // known before the workspace is: where the session files live; "" asks the workspace
	done       chan struct{}
	once       sync.Once
	ws         *flowi.Workspace
	problems   diag.List
	err        error
}

// SessionDirOf is the folder of the session files for the named workspace under paths: what the workspace's
// SessionDir says, worked out without opening it.
// Before: it was the default workspace's, whichever workspace was opened.
func SessionDirOf(paths settings.Paths, name string) string {
	return filepath.Join(workspace.UserDir(paths, name, workspace.DefaultUser), "session")
}

// NewOpening returns an Opening that Run completes. sessionDir is the folder of the session files, which the paths of
// the workspace give before it is open: the app reads its sidebar and its session from there at once.
func NewOpening(sessionDir string) *Opening {
	return &Opening{sessionDir: sessionDir, done: make(chan struct{})}
}

// Opened returns an Opening that is already complete, for a workspace opened before the app started.
func Opened(ws *flowi.Workspace) *Opening {
	o := NewOpening("")
	o.finish(ws, nil, nil)
	return o
}

// Run opens the workspace with open and completes the Opening; call it once, on a goroutine of its own.
func (o *Opening) Run(open func() (*flowi.Workspace, diag.List, error)) {
	ws, problems, err := open()
	o.finish(ws, problems, err)
}

func (o *Opening) finish(ws *flowi.Workspace, problems diag.List, err error) {
	o.once.Do(func() {
		o.ws, o.problems, o.err = ws, problems, err
		close(o.done)
	})
}

// Done is closed when the workspace is open, or when opening it failed.
func (o *Opening) Done() <-chan struct{} { return o.done }

// Result waits for the end of the opening: the workspace and what opening it reported, or the error.
func (o *Opening) Result() (*flowi.Workspace, diag.List, error) {
	<-o.done
	return o.ws, o.problems, o.err
}

// Workspace waits for the workspace. When opening it failed there is none and the call never returns: whoever asks
// is a worker that the app is about to end.
func (o *Opening) Workspace() *flowi.Workspace {
	<-o.done
	if o.err != nil {
		select {} // the app quits on the error; nothing can use the workspace
	}
	return o.ws
}

// Peek is the workspace when it is open, or nil: it never waits, for the one caller that may be on the UI goroutine.
func (o *Opening) Peek() *flowi.Workspace {
	select {
	case <-o.done:
		return o.ws
	default:
		return nil
	}
}

var errOpening = errors.New("the workspace could not be opened")

// ready is the workspace for a call that has an error to return.
func (o *Opening) ready() (*flowi.Workspace, error) {
	<-o.done
	if o.err != nil || o.ws == nil {
		return nil, errOpening
	}
	return o.ws, nil
}

// Rename renames the workspace.
func (o *Opening) Rename(name string) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.Rename(name)
}

// SetAvatar chooses the workspace's character.
func (o *Opening) SetAvatar(avatar string) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.SetAvatar(avatar)
}

// Folder is the workspace's folder.
func (o *Opening) Folder() string {
	if ws, err := o.ready(); err == nil {
		return ws.Folder()
	}
	return ""
}

// SpecOrigin is flowi.Specs.Origin.
func (o *Opening) SpecOrigin(t flowi.RequestTarget, label string) (flowi.SpecOrigin, error) {
	ws, err := o.ready()
	if err != nil {
		return flowi.SpecOrigin{}, err
	}
	return ws.Specs().Origin(t, label)
}

// PreviewSpecOverlay is flowi.Specs.PreviewOverlay.
func (o *Opening) PreviewSpecOverlay(t flowi.RequestTarget, v model.RequestVersion) (flowi.OverlayPlan, error) {
	ws, err := o.ready()
	if err != nil {
		return flowi.OverlayPlan{}, err
	}
	return ws.Specs().PreviewOverlay(t, v)
}

// ApplySpecOverlay is flowi.Specs.ApplyOverlay.
func (o *Opening) ApplySpecOverlay(p flowi.OverlayPlan, chosen []int) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.Specs().ApplyOverlay(p, chosen)
}

// KeptSpecs is flowi.Specs.Kept.
func (o *Opening) KeptSpecs(collection model.ID) ([]flowi.KeptSpec, error) {
	ws, err := o.ready()
	if err != nil {
		return nil, err
	}
	return ws.Specs().Kept(collection)
}

// PreviewSpecUpdate is flowi.Specs.PreviewUpdate.
func (o *Opening) PreviewSpecUpdate(collection model.ID, name string, data []byte) (flowi.ImportPlan, error) {
	ws, err := o.ready()
	if err != nil {
		return flowi.ImportPlan{}, err
	}
	return ws.Specs().PreviewUpdate(collection, name, data)
}

// ApplyImport is flowi.Imports.Apply.
func (o *Opening) ApplyImport(p flowi.ImportPlan, opts flowi.ApplyOptions) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.Imports().Apply(p, opts)
}

// SpecTexts is flowi.Specs.Texts.
func (o *Opening) SpecTexts(collection model.ID, name string) ([]flowi.SpecText, error) {
	ws, err := o.ready()
	if err != nil {
		return nil, err
	}
	return ws.Specs().Texts(collection, name)
}

// SetSpecText is flowi.Specs.SetText.
func (o *Opening) SetSpecText(collection model.ID, name, item, field, value string) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.Specs().SetText(collection, name, item, field, value)
}

// CollectionVariables is flowi.Collections.Variables.
func (o *Opening) CollectionVariables(collection model.ID) ([]model.KeyValue, error) {
	ws, err := o.ready()
	if err != nil {
		return nil, err
	}
	return ws.Collections().Variables(collection)
}

// SetCollectionVariables is flowi.Collections.SetVariables.
func (o *Opening) SetCollectionVariables(collection model.ID, vars []model.KeyValue, opts flowi.SaveOptions) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.Collections().SetVariables(collection, vars, opts)
}

// WorkspaceConnections is flowi.Settings.WorkspaceConnections; none while the workspace is still opening.
func (o *Opening) WorkspaceConnections() []model.Connection {
	ws, err := o.ready()
	if err != nil {
		return nil
	}
	return ws.Settings().WorkspaceConnections()
}

// SetWorkspaceConnections is flowi.Settings.SetWorkspaceConnections.
func (o *Opening) SetWorkspaceConnections(conns []model.Connection, opts flowi.SaveOptions) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.Settings().SetWorkspaceConnections(conns, opts)
}

// SetCollectionConnections is flowi.Settings.SetCollectionConnections.
func (o *Opening) SetCollectionConnections(collection model.ID, conns []model.Connection, opts flowi.SaveOptions) error {
	ws, err := o.ready()
	if err != nil {
		return err
	}
	return ws.Settings().SetCollectionConnections(collection, conns, opts)
}
