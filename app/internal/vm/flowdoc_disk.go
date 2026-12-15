// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"maps"
	"reflect"
	"slices"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// loadSum reads the flow file's sum in the background: the version a later save must find on disk.
func (d *FlowDoc) loadSum() {
	target := d.target
	Run(d.w, func() string {
		sum, _ := d.b.FlowSum(target) // no sum, no check: the save then behaves as it did before
		return sum
	}, func(sum string) { d.sum = sum })
}

// KeepMine accepts that the next save overwrites a change made to the file outside Flowi (the person chose "Keep
// mine" on the banner), so that save is no longer refused.
func (d *FlowDoc) KeepMine() { d.sum = "" }

// ChangedOnDisk reports a change on disk while there were edits.
func (d *FlowDoc) ChangedOnDisk() bool { return d.onDisk }

// NeedsDropConfirm reports that saving would drop the file's comments.
func (d *FlowDoc) NeedsDropConfirm() bool { return d.confirm }

// Save writes the flow (if edited) and then the layout (if changed).
func (d *FlowDoc) Save(dropComments bool) {
	draft, flowDue, layoutDue := cloneFlow(d.draft), d.dirty, d.layoutDue
	rev, layoutRev := d.rev, d.layoutRev
	layout := model.Layout{Flow: d.target.Flow, Nodes: maps.Clone(d.positions), Collapsed: slices.Sorted(maps.Keys(d.collapsed))}
	target := d.target
	expect := d.sum
	Run(d.w, func() error {
		if flowDue {
			if err := d.b.SaveFlow(target, draft, dropComments, expect); err != nil {
				return err
			}
		}
		if layoutDue {
			return d.b.SaveFlowLayout(target, layout)
		}
		return nil
	}, func(err error) { d.saved(draft, flowDue, layoutDue, rev, layoutRev, err) })
}

// SaveThen is Save, and calls done on the UI goroutine once the write has been tried, whether or not it worked: the
// caller reads Dirty and Err to see which. A change from outside the flow editor (a request adding an arrow to a
// flow) uses it to say what happened.
func (d *FlowDoc) SaveThen(dropComments bool, done func()) {
	d.afterSave = append(d.afterSave, done)
	d.Save(dropComments)
}

func (d *FlowDoc) tellSaved() {
	tell := d.afterSave
	d.afterSave = nil
	for _, f := range tell {
		f()
	}
}

// saved records a save's outcome. Edits made while it ran (a newer
// revision) stay unsaved.
func (d *FlowDoc) saved(draft model.Flow, flowDue, layoutDue bool, rev, layoutRev int, err error) {
	defer d.tellSaved()
	d.confirm, d.err = false, ""
	switch {
	case hasCode(err, diag.CodeWriteDropsComments):
		d.confirm = true
		d.changed()
		for _, f := range d.onDrop {
			f()
		}
		return
	case hasCode(err, diag.CodeWriteChangedOnDisk):
		// Before: the save overwrote the change. Now it waits, and the banner offers Load from disk or Keep mine.
		d.onDisk = true
		d.changed()
		return
	case err != nil:
		d.err = ErrorText(err)
		d.changed()
		return
	}
	if flowDue {
		d.disk, d.dirty, d.onDisk = draft, d.rev != rev, false
		d.loadSum() // the file is ours now: the next save expects what this one wrote
	}
	if layoutDue {
		d.layoutDue = d.layoutRev != layoutRev
	}
	d.changed()
	if flowDue {
		d.loadCompatibility() // a saved edit may add or remove a Flowi-only step
	}
}

// MarkSavedAt records that the snapshot taken at revision rev is now what is
// on disk. Edits made since stay unsaved.
func (d *FlowDoc) MarkSavedAt(snapshot model.Flow, rev int) {
	d.disk, d.dirty, d.onDisk = snapshot, d.rev != rev, false
	d.changed()
}

// ConfirmDrop saves again, dropping the flow file's comments.
func (d *FlowDoc) ConfirmDrop() { d.Save(true) }

// DeclineDrop gives up the save that would drop comments.
func (d *FlowDoc) DeclineDrop() {
	d.confirm = false
	d.changed()
}

// Reloaded tells the document its file was reloaded; found is false when
// the flow no longer exists. Unsaved edits are kept and flagged.
func (d *FlowDoc) Reloaded(c model.Collection, f model.Flow, found bool) {
	d.coll = c
	switch {
	case !found:
		d.err = "this flow was removed or its file no longer loads (see Problems)"
	case d.dirty && sameFlowBesidesLabels(f, d.disk):
		// Only the tags or the status changed, set from the sidebar or the flow panel, which write at once. Before: that
		// counted as a change on disk, so a flow with edits was refused its next save.
		d.disk.Tags, d.disk.Status = f.Tags, f.Status
		d.draft.Tags, d.draft.Status = f.Tags, f.Status
		for _, history := range [][]model.Flow{d.undo, d.redo} {
			for i := range history { // an undo restores a whole copy of the flow: it must not bring the old labels back
				history[i].Tags, history[i].Status = f.Tags, f.Status
			}
		}
		d.loadSum()
	case d.dirty:
		d.disk, d.onDisk = f, true
	default:
		d.load(f)
		d.loadSum()
	}
	d.changed()
}

// sameFlowBesidesLabels reports whether two loads of a flow differ in nothing but their tags and status.
func sameFlowBesidesLabels(a, b model.Flow) bool {
	a.Tags, a.Status, b.Tags, b.Status = nil, "", nil, ""
	return reflect.DeepEqual(a, b)
}

// Revert drops the edits and shows the flow as on disk.
func (d *FlowDoc) Revert() {
	d.load(d.disk)
	d.loadSum()
	d.err = ""
	d.changed()
}

// KeepEdits stores the unsaved edits, to come back with RestoreKept on the next
// start. It writes at once, not on the worker: a quit waits for it.
func (d *FlowDoc) KeepEdits() error {
	write := d.KeepEditsJob()
	if write == nil {
		return nil
	}
	return write()
}

// KeepEditsJob takes, on the UI goroutine, a copy of the unsaved edits and returns the func that writes them; call
// that one off the UI goroutine. It is nil when there are no edits. Before: KeepEdits wrote to disk on the UI
// goroutine.
func (d *FlowDoc) KeepEditsJob() func() error {
	if !d.dirty {
		return nil
	}
	t, draft := d.target, cloneFlow(d.draft)
	return func() error { return d.b.KeepFlowEdits(t, draft) }
}

// RestoreKept brings back the edits KeepEdits stored, as one edit that can be
// undone, and says whether there were any. Kept text that no longer reads is
// dropped: the file on disk is the flow then.
func (d *FlowDoc) RestoreKept(done func(restored bool)) {
	t := d.target
	type kept struct {
		text string
		ok   bool
	}
	Run(d.w, func() kept {
		text, ok, _ := d.b.KeptFlowEdits(t) // an unreadable store is as good as none
		return kept{text, ok}
	}, func(k kept) {
		if !k.ok {
			done(false)
			return
		}
		d.ApplySource(k.text, func(problems, _ []string) { done(len(problems) == 0) }, func(error) { done(false) })
	})
}
