// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"github.com/githugt/flowi/lib/model"
)

// CanUndo and CanRedo report whether there is something to undo or redo.
func (d *FlowDoc) CanUndo() bool { return len(d.undo) > 0 }

// CanRedo reports whether there is something to redo.
func (d *FlowDoc) CanRedo() bool { return len(d.redo) > 0 }

// Undo restores the draft before the last command.
func (d *FlowDoc) Undo() {
	if len(d.undo) == 0 {
		return
	}
	d.redo = append(d.redo, d.draft)
	d.draft, d.undo = d.undo[len(d.undo)-1], d.undo[:len(d.undo)-1]
	d.lastMerge = "" // typing after an undo starts a new step
	d.rev++
	d.dirty = true
	d.relayout()
	d.changed()
}

// Redo re-applies the last undone command.
func (d *FlowDoc) Redo() {
	if len(d.redo) == 0 {
		return
	}
	d.undo = append(d.undo, d.draft)
	d.draft, d.redo = d.redo[len(d.redo)-1], d.redo[:len(d.redo)-1]
	d.rev++
	d.dirty = true
	d.relayout()
	d.changed()
}

// Snapshot is a copy of the draft and its revision, for a write done
// elsewhere (a hook editor puts its nodes into the request); MarkSavedAt
// says it was written.
func (d *FlowDoc) Snapshot() (model.Flow, int) { return cloneFlow(d.draft), d.rev }
