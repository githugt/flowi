// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/internal/notebook"
)

func TestNotebooksEdit_Given_a_block_that_is_not_on_the_page_Then_it_is_refused_and_the_file_is_unchanged(t *testing.T) {
	w, c, file := notebookWorkspace(t, signInNotebook)
	edit := NotebookBlockEdit{Kind: "request", Target: "auth/login"}

	setErr := w.Notebooks().SetBlock(c, "sign-in", 9, edit)
	_, addErr := w.Notebooks().AddBlock(c, "sign-in", 9, edit, "")
	removeErr := w.Notebooks().RemoveBlock(c, "sign-in", -2)

	if setErr == nil || addErr == nil || removeErr == nil {
		t.Errorf("set %v, add %v, remove %v", setErr, addErr, removeErr)
	}
	if got, _ := os.ReadFile(file); string(got) != signInNotebook {
		t.Errorf("the page changed:\n%s", got)
	}
}

func TestNotebooksEdit_Given_a_notebook_that_is_not_there_Then_every_edit_says_so(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)
	edit := NotebookBlockEdit{Kind: "request", Target: "auth/login"}

	setErr := w.Notebooks().SetBlock(c, "nope", 0, edit)
	_, addErr := w.Notebooks().AddBlock(c, "nope", notebook.End, edit, "")
	removeErr := w.Notebooks().RemoveBlock(c, "nope", 0)
	_, stepErr := w.Notebooks().AddStep(c, "nope", notebook.End, NotebookStep{Kind: "request", Target: "auth/login"})

	for name, err := range map[string]error{"set": setErr, "add": addErr, "remove": removeErr, "step": stepErr} {
		if !errors.Is(err, ErrNoNotebook) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNotebooksEdit_Given_a_name_that_leaves_the_folder_Then_no_edit_reads_or_writes_outside_it(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	setErr := w.Notebooks().SetBlock(c, "../flowi", 0, NotebookBlockEdit{Kind: "request", Target: "auth/login"})
	removeErr := w.Notebooks().RemoveBlock(c, "../../etc/passwd", 0)

	if setErr == nil || removeErr == nil || errors.Is(setErr, ErrNoNotebook) || errors.Is(removeErr, ErrNoNotebook) {
		t.Errorf("set %v, remove %v: a path that leaves the folder should be refused as such", setErr, removeErr)
	}
}

func TestNotebooksAddStep_Given_a_request_the_collection_lacks_Then_it_is_an_error_and_the_page_is_unchanged(t *testing.T) {
	w, c, file := notebookWorkspace(t, signInNotebook)

	_, err := w.Notebooks().AddStep(c, "sign-in", notebook.End, NotebookStep{Kind: "request", Target: "no/such"})

	if err == nil {
		t.Fatal("a block for a request that does not exist was added")
	}
	if got, _ := os.ReadFile(file); string(got) != signInNotebook {
		t.Errorf("the page changed:\n%s", got)
	}
}

func TestNotebooksNew_Given_a_step_that_does_not_exist_Then_no_notebook_is_made(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	_, err := w.Notebooks().New(c, "broken", "Broken", NotebookSteps, []NotebookStep{{Kind: "request", Target: "auth/login"}, {Kind: "request", Target: "no/such"}})

	if err == nil || !strings.Contains(err.Error(), "no/such") {
		t.Fatalf("err %v", err)
	}
	if _, readErr := w.Notebooks().Read(c, "broken"); !errors.Is(readErr, ErrNoNotebook) {
		t.Errorf("a half-made notebook was left: %v", readErr)
	}
}

func TestNotebooksNew_Given_a_name_that_leaves_the_folder_Then_it_is_refused(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	_, err := w.Notebooks().New(c, "../escape", "Escape", NotebookBlank, nil)

	if err == nil {
		t.Fatal("a notebook was made outside the notebooks folder")
	}
}

func TestNotebooksNew_Given_the_how_to_style_and_several_steps_Then_only_the_first_is_used(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	page, err := w.Notebooks().New(c, "one-call", "One call", NotebookHowTo, []NotebookStep{{Kind: "request", Target: "auth/login"}, {Kind: "request", Target: "auth/verify"}})

	if err != nil || len(page.Blocks) != 1 {
		t.Fatalf("blocks %d, err %v", len(page.Blocks), err)
	}
}
