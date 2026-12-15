// SPDX-License-Identifier: AGPL-3.0-or-later

// Package backend adapts the flowi-lib workspace to vm.Backend. Every call
// first checks that it is not on the UI goroutine (see uithread).
package backend

import (
	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/uithread"
	"github.com/githugt/flowi/app/internal/vm"
)

// Workspace is vm.Backend over an open flowi-lib workspace.
type Workspace struct {
	open  *Opening
	guard *uithread.Guard
}

// New wraps ws; guard checks every call.
func New(ws *flowi.Workspace, guard *uithread.Guard) *Workspace {
	return &Workspace{open: Opened(ws), guard: guard}
}

// NewOver wraps a workspace that is still being opened: a call waits for it, on the worker it runs on.
func NewOver(o *Opening, guard *uithread.Guard) *Workspace {
	return &Workspace{open: o, guard: guard}
}

// w is the workspace, waiting for it to be open.
func (b *Workspace) w() *flowi.Workspace { return b.open.Workspace() }

var _ vm.Backend = (*Workspace)(nil)

func (b *Workspace) ApplyImport(p flowi.ImportPlan, o flowi.ApplyOptions) error {
	b.guard.Check("ApplyImport")
	return b.w().Imports().Apply(p, o)
}
