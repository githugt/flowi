// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// openSignupOn is openSignup that also returns the backend, to change what the disk does.
func openSignupOn(t *testing.T) (*bridge.FlowService, bridge.FlowView, *published, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, DiskSum: "loaded"}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return app.Flows(), v, pub, b
}

func TestFlowService_Save_Given_an_edited_flow_Then_it_is_written_and_no_longer_dirty_and_a_failed_write_shows_the_reason(t *testing.T) {
	// Arrange
	flows, v, pub, b := openSignupOn(t)
	flows.Delete(v.Node, []string{"b"})

	// Act
	flows.Save(v.Node)
	saved := lastView(pub)
	b.Mu.Lock()
	b.SaveFlowErr = errors.New("permission denied")
	b.Mu.Unlock()
	flows.Delete(v.Node, []string{"a"})
	flows.Save(v.Node)
	failed := lastView(pub)

	// Assert
	b.Mu.Lock()
	written := len(b.SavedFlows)
	b.Mu.Unlock()
	if written != 1 || saved.Dirty || saved.Error != "" {
		t.Fatalf("written %d, dirty %v, error %q", written, saved.Dirty, saved.Error)
	}
	if !failed.Dirty || !strings.Contains(failed.Error, "Permission was denied") {
		t.Errorf("a failed write: dirty %v, error %q", failed.Dirty, failed.Error)
	}
}

func TestFlowService_Save_Given_the_file_changed_elsewhere_Then_nothing_is_overwritten_until_KeepMine_and_Revert_takes_the_disk_version(t *testing.T) {
	// Arrange
	flows, v, pub, b := openSignupOn(t)
	flows.Delete(v.Node, []string{"b"})
	b.Mu.Lock()
	b.DiskSum = "edited by another program"
	b.Mu.Unlock()

	// Act
	flows.Save(v.Node)
	refused := lastView(pub)
	b.Mu.Lock()
	writtenAfterRefusal := len(b.SavedFlows)
	b.Mu.Unlock()
	flows.KeepMine(v.Node)
	flows.Save(v.Node)
	kept := lastView(pub)

	// Assert
	if writtenAfterRefusal != 0 || !refused.OnDisk || !refused.Dirty {
		t.Fatalf("refusal: written %d, onDisk %v, dirty %v", writtenAfterRefusal, refused.OnDisk, refused.Dirty)
	}
	if kept.OnDisk || kept.Dirty {
		t.Errorf("after Keep mine and a save: onDisk %v, dirty %v", kept.OnDisk, kept.Dirty)
	}
}

func TestFlowService_Save_Given_a_write_that_would_drop_comments_Then_it_asks_and_declining_keeps_the_edit_and_confirming_writes(t *testing.T) {
	// Arrange
	flows, v, pub, b := openSignupOn(t)
	b.Mu.Lock()
	b.SaveErr = diag.List{diag.New(diag.CodeWriteDropsComments, diag.Location{}, map[string]string{"file": "signup.arazzo.yaml"})}.Err()
	b.Mu.Unlock()
	flows.Delete(v.Node, []string{"b"})

	// Act
	flows.Save(v.Node)
	asked := lastView(pub)
	flows.DeclineDrop(v.Node)
	declined := lastView(pub)
	flows.Save(v.Node)
	flows.SaveDroppingComments(v.Node)
	confirmed := lastView(pub)

	// Assert
	b.Mu.Lock()
	written := len(b.SavedFlows)
	b.Mu.Unlock()
	if !asked.NeedsDrop || declined.NeedsDrop || !declined.Dirty {
		t.Fatalf("asked %v; after declining needsDrop %v, dirty %v", asked.NeedsDrop, declined.NeedsDrop, declined.Dirty)
	}
	if written != 1 || confirmed.NeedsDrop || confirmed.Dirty {
		t.Errorf("after confirming: written %d, needsDrop %v, dirty %v", written, confirmed.NeedsDrop, confirmed.Dirty)
	}
}

func TestFlowService_Undo_then_Redo_Given_an_edit_Then_the_step_comes_back_and_goes_again_and_Revert_drops_every_edit(t *testing.T) {
	// Arrange
	flows, v, pub, _ := openSignupOn(t)
	flows.Delete(v.Node, []string{"b"})

	// Act
	flows.Undo(v.Node)
	undone := order(lastView(pub))
	flows.Redo(v.Node)
	redone := order(lastView(pub))
	flows.Revert(v.Node)
	reverted := lastView(pub)

	// Assert
	if undone != "a,b" || redone != "a" || order(reverted) != "a,b" || reverted.Dirty || reverted.CanUndo {
		t.Fatalf("undone %q, redone %q, reverted %q (dirty %v, can undo %v)", undone, redone, order(reverted), reverted.Dirty, reverted.CanUndo)
	}
}
