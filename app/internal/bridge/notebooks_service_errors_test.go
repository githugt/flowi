// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"testing"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestNotebooksService_New_Given_a_name_with_spaces_around_it_Then_the_notebook_is_made_under_the_trimmed_name_and_announced(t *testing.T) {
	mem := &memoryNotebooks{}
	app, pub := notebooksFixture(t, mem)
	scope := string(vmtest.SampleCollection().Manifest.ID)

	name, err := app.Notebooks().New(scope, "  first-login ", "First login", "steps", []bridge.NotebookStepForm{{Kind: "request", Target: "auth/login"}})

	if err != nil || name != "first-login" || pub.last["notebooks"] == nil {
		t.Errorf("name %q err %v announced %v", name, err, pub.last["notebooks"])
	}
}

func TestNotebooksService_Given_the_library_refuses_Then_each_change_returns_the_reason_in_words_and_announces_nothing(t *testing.T) {
	mem := &memoryNotebooks{err: flowi.ErrNotebookExists}
	app, pub := notebooksFixture(t, mem)
	pub.last = map[string]any{}
	scope := string(vmtest.SampleCollection().Manifest.ID)

	_, newErr := app.Notebooks().New(scope, "sign-in", "", "steps", nil)
	saveErr := app.Notebooks().SaveText(scope, "sign-in", "# x\n")
	moveErr := app.Notebooks().Move(scope, "sign-in", "other")
	_, dupErr := app.Notebooks().Duplicate(scope, "sign-in")
	delErr := app.Notebooks().Delete(scope, "sign-in")

	for name, err := range map[string]error{"new": newErr, "save": saveErr, "move": moveErr, "duplicate": dupErr, "delete": delErr} {
		if err == nil || errors.Is(err, flowi.ErrNotebookExists) || err.Error() != flowi.ErrNotebookExists.Error() {
			t.Errorf("%s: %v", name, err)
		}
	}
	if pub.last["notebooks"] != nil || pub.last["trash"] != nil {
		t.Errorf("a failed change was announced: %v", pub.last)
	}
}

func TestNotebooksService_SaveText_Given_a_page_Then_it_is_written_and_the_list_is_announced(t *testing.T) {
	app, pub := notebooksFixture(t, &memoryNotebooks{})
	pub.last = map[string]any{}

	err := app.Notebooks().SaveText(string(vmtest.SampleCollection().Manifest.ID), "sign-in", "# Sign in\n")

	if err != nil || pub.last["notebooks"] == nil {
		t.Errorf("err %v announced %v", err, pub.last["notebooks"])
	}
}

func TestNotebooksService_HTML_Given_a_page_Then_the_library_page_comes_back(t *testing.T) {
	app, _ := notebooksFixture(t, &memoryNotebooks{})

	got := app.Notebooks().HTML("sign-in", "# Sign in\n")

	if got != "<html>sign-in" {
		t.Errorf("got %q", got)
	}
}

func TestNotebooksService_Given_edits_the_library_refuses_Then_the_reason_is_returned_and_no_text_comes_back(t *testing.T) {
	app, _ := notebooksFixture(t, &memoryNotebooks{err: flowi.ErrNotebookBlock})
	scope := string(vmtest.SampleCollection().Manifest.ID)

	set, setErr := app.Notebooks().SetBlock("text", 0, bridge.NotebookBlockForm{Kind: "request", Target: "auth/login"})
	added, addErr := app.Notebooks().AddStep(scope, "text", -1, bridge.NotebookStepForm{Kind: "request", Target: "no/such"})
	removed, removeErr := app.Notebooks().RemoveBlock("text", 9)
	_, needsErr := app.Notebooks().Needs(scope, "text", "request", "no/such", -1)

	if setErr == nil || addErr == nil || removeErr == nil || needsErr == nil || set != "" || added.Text != "" || removed != "" {
		t.Errorf("set %q %v, add %+v %v, remove %q %v, needs %v", set, setErr, added, addErr, removed, removeErr, needsErr)
	}
}
