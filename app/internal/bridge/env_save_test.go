// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"

	"github.com/githugt/flowi/app/internal/bridge"
)

// envEventually waits until ok is true, polling the open environment the way the window does.
func envEventually(t *testing.T, app *bridge.App, node string, ok func(bridge.EnvView) bool) bridge.EnvView {
	t.Helper()
	var v bridge.EnvView
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v, _ = app.Environments().Open(node)
		if ok(v) {
			return v
		}
		<-time.After(2 * time.Millisecond) // polling a worker that answers on another goroutine
	}
	t.Fatalf("the environment never reached the expected state: %+v", v)
	return v
}

func TestEnvironmentService_Save_Given_edited_variables_a_colour_and_a_base_Then_one_save_writes_them_and_the_screen_is_clean(t *testing.T) {
	node, app, b := openStaging(t)
	app.Environments().SetRows(node, []bridge.EnvRow{{Name: "base_url", Value: "https://staging.example.test"}, {Name: "retries", Value: "3", Kind: "number"}})
	app.Environments().SetColour(node, "orange")
	dirty, _ := app.Environments().Open(node)

	app.Environments().Save(node)

	clean := envEventually(t, app, node, func(v bridge.EnvView) bool { return !v.Dirty })
	if !dirty.Dirty || dirty.Colour != "orange" {
		t.Fatalf("before the save the screen must show the edits: %+v", dirty)
	}
	if clean.Error != "" || len(b.SavedEnvs) != 1 {
		t.Fatalf("error %q, saved %d", clean.Error, len(b.SavedEnvs))
	}
	saved := b.SavedEnvs[0]
	if saved.Colour != "orange" || len(saved.Vars) != 2 || saved.Vars[1].Name != "retries" || string(saved.Vars[1].Kind) != "number" {
		t.Fatalf("what was written: %+v", saved)
	}
}

func TestEnvironmentService_Save_Given_the_file_cannot_be_written_Then_the_edits_stay_and_the_screen_says_why(t *testing.T) {
	node, app, b := openStaging(t)
	b.SaveErr = errors.New("disk full")
	app.Environments().SetRows(node, []bridge.EnvRow{{Name: "base_url", Value: "https://other.example.test"}})

	app.Environments().Save(node)

	v := envEventually(t, app, node, func(v bridge.EnvView) bool { return v.Error != "" })
	if !v.Dirty || v.Rows[0].Value != "https://other.example.test" {
		t.Fatalf("a failed save must keep what was typed: %+v", v)
	}
}

func TestEnvironmentService_Save_Given_the_file_has_comments_Then_nothing_is_dropped_until_the_person_agrees(t *testing.T) {
	node, app, b := openStaging(t)
	b.SaveErr = diag.List{diag.New(diag.CodeWriteDropsComments, diag.Location{}, map[string]string{"file": "staging.yaml"})}.Err()
	app.Environments().SetRows(node, []bridge.EnvRow{{Name: "base_url", Value: "https://other.example.test"}})

	app.Environments().Save(node)
	asked := envEventually(t, app, node, func(v bridge.EnvView) bool { return v.NeedsDrop })
	app.Environments().DeclineDrop(node)
	declined, _ := app.Environments().Open(node)
	app.Environments().Save(node)
	envEventually(t, app, node, func(v bridge.EnvView) bool { return v.NeedsDrop })
	b.SaveErr = nil
	app.Environments().SaveDroppingComments(node)

	envEventually(t, app, node, func(v bridge.EnvView) bool { return !v.Dirty && !v.NeedsDrop })
	if !asked.Dirty || declined.NeedsDrop || !declined.Dirty {
		t.Fatalf("declining must close the question and keep the edits: asked %+v declined %+v", asked, declined)
	}
}

func TestEnvironmentService_Revert_Given_unsaved_edits_Then_the_file_as_it_is_on_disk_comes_back(t *testing.T) {
	node, app, b := openStaging(t)
	before, _ := app.Environments().Open(node)
	app.Environments().SetRows(node, []bridge.EnvRow{{Name: "changed", Value: "x"}})
	app.Environments().SetColour(node, "orange")

	app.Environments().Revert(node)

	v := envEventually(t, app, node, func(v bridge.EnvView) bool { return !v.Dirty })
	if len(v.Rows) != len(before.Rows) || v.Rows[0].Name != before.Rows[0].Name || v.Colour != before.Colour || len(b.SavedEnvs) != 0 {
		t.Fatalf("after revert %+v, before %+v, saved %d", v, before, len(b.SavedEnvs))
	}
}

func TestEnvironmentService_SetExtends_Given_a_base_that_does_not_exist_Then_it_is_ignored_and_a_closed_environment_is_forgotten(t *testing.T) {
	node, app, _ := openStaging(t)

	app.Environments().SetExtends(node, "no-such-environment")
	v, _ := app.Environments().Open(node)
	app.Environments().Close(node)
	app.Environments().SetColour(node, "orange") // a node that is no longer open: nothing happens
	reopened, _ := app.Environments().Open(node)

	if v.Extends != "" || v.Dirty {
		t.Fatalf("a base that is not there was taken: %+v", v)
	}
	if reopened.Dirty || reopened.Colour == "orange" {
		t.Fatalf("an edit reached a closed environment: %+v", reopened)
	}
}
