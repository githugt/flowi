// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
)

// A folder inside a cloned collection can be a link to anywhere on the machine. Before: saving, moving and removing
// followed it, so they changed the person's own files.

const linkedRefusal = "FLW-WRITE-009"

// linkOut puts a link at path that leads to a new folder outside every collection, holding one file of the person's.
func linkOut(t *testing.T, path string) (outside, mine string) {
	t.Helper()
	outside = t.TempDir()
	mine = filepath.Join(outside, "sub", "mine.json")
	if err := os.MkdirAll(filepath.Dir(mine), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte(`{"status":200}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Skip("symlinks are not available here:", err)
	}
	return outside, mine
}

// onlyMine fails when anything outside was added, changed or taken away.
func onlyMine(t *testing.T, outside, mine string) {
	t.Helper()
	var files []string
	if err := filepath.Walk(outside, func(p string, _ os.FileInfo, err error) error {
		if err == nil && p != outside {
			files = append(files, p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(mine); string(data) != `{"status":200}` || len(files) != 2 {
		t.Errorf("outside the collection now holds %v, and the file %q", files, data)
	}
}

func refusedAsLinked(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(errText(err), linkedRefusal) {
		t.Errorf("err %v, want %s", err, linkedRefusal)
	}
}

func firstSavedRequest(t *testing.T, w *Workspace) (model.Collection, model.Request, RequestTarget) {
	t.Helper()
	c := w.Collections().List()[0]
	r := c.Requests[0]
	return c, r, RequestTarget{Collection: c.Manifest.ID, Request: r.ID}
}

func TestSave_Given_an_examples_folder_linked_out_of_the_collection_Then_nothing_is_written_or_removed_there(t *testing.T) {
	w := demoWorkspace(t)
	c, r, target := firstSavedRequest(t, w)
	examples := strings.TrimSuffix(r.File, ".req.yaml") + ".examples"
	if err := os.RemoveAll(examples); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	mine := filepath.Join(outside, "mine.json")
	if err := os.WriteFile(mine, []byte(`{"status":200}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, examples); err != nil {
		t.Skip("symlinks are not available here:", err)
	}

	_, saveErr := w.Examples().Save(target, "theirs", examplefile.File{Status: 200})
	deleteErr := w.Responses().DeleteStored(target, StoredExample, "", "mine")
	_, pinErr := w.Examples().Pin(engine.Record{CollectionID: c.Manifest.ID, RequestID: r.ID, Status: 200}, "pinned")

	refusedAsLinked(t, saveErr)
	refusedAsLinked(t, deleteErr)
	refusedAsLinked(t, pinErr)
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 1 {
		t.Errorf("an example was written outside the collection: %v %v", entries, err)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("the file outside was removed:", err)
	}
}

func TestSave_Given_a_folder_linked_out_of_the_collection_Then_no_request_or_notebook_goes_into_it(t *testing.T) {
	w := demoWorkspace(t)
	c, r, target := firstSavedRequest(t, w)
	outside, mine := linkOut(t, filepath.Join(c.Root, "requests", "linked"))
	pages, page := linkOut(t, filepath.Join(c.Root, "notebooks", "linked"))
	if err := w.Notebooks().Save(c.Manifest.ID, "here", "# here\n", true); err != nil {
		t.Fatal(err)
	}

	_, newErr := w.Requests().New(c.Manifest.ID, "linked/theirs")
	_, moveErr := w.Requests().Move(target, c.Manifest.ID, "linked/moved")
	saveErr := w.Notebooks().Save(c.Manifest.ID, "linked/theirs", "# theirs\n", true)
	renameErr := w.Notebooks().Move(c.Manifest.ID, "here", "linked/here")

	refusedAsLinked(t, newErr)
	refusedAsLinked(t, moveErr)
	refusedAsLinked(t, saveErr)
	refusedAsLinked(t, renameErr)
	onlyMine(t, outside, mine)
	onlyMine(t, pages, page)
	for _, file := range []string{r.File, filepath.Join(c.Root, "notebooks", "here.md")} {
		if _, err := os.Stat(file); err != nil {
			t.Error("what was to be moved is gone:", err)
		}
	}
}

func TestDeleteFolder_Given_a_folder_under_a_link_out_of_the_collection_Then_it_stays_where_it_is(t *testing.T) {
	w := demoWorkspace(t)
	c, _, _ := firstSavedRequest(t, w)
	outside, mine := linkOut(t, filepath.Join(c.Root, "requests", "linked"))

	_, trashErr := w.Trash().DeleteFolder(c.Manifest.ID, "requests", "linked/sub")

	refusedAsLinked(t, trashErr)
	onlyMine(t, outside, mine)
}

// A collection that is itself reached through a link is one the person linked: everything in it is inside it.
func TestSave_Given_a_collection_mounted_through_a_link_Then_it_is_saved_as_any_other(t *testing.T) {
	folder := copyDir(t, filepath.Join("examples", "user-creation"))
	link := filepath.Join(t.TempDir(), "linked-collection")
	if err := os.Symlink(folder, link); err != nil {
		t.Skip("symlinks are not available here:", err)
	}
	w := newEnv(t).open(t)
	mustMount(t, w, link)
	c := w.Collections().List()[0]

	err := w.Notebooks().Save(c.Manifest.ID, "linked/theirs", "# theirs\n", true)

	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "notebooks", "linked", "theirs.md")); err != nil {
		t.Error(err)
	}
}

func TestRestore_Given_the_folder_is_now_a_link_out_of_the_collection_Then_it_stays_in_the_trash(t *testing.T) {
	w := demoWorkspace(t)
	c, _, _ := firstSavedRequest(t, w)
	if err := w.Notebooks().Save(c.Manifest.ID, "linked/kept", "# kept\n", true); err != nil {
		t.Fatal(err)
	}
	item, err := w.Trash().DeleteNotebook(c.Manifest.ID, "linked/kept")
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(c.Root, "notebooks", "linked")
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	outside, mine := linkOut(t, folder)

	_, restoreErr := w.Trash().Restore(item.ID)

	refusedAsLinked(t, restoreErr)
	onlyMine(t, outside, mine)
	if items, err := w.Trash().List(); err != nil || len(items) != 1 {
		t.Errorf("the item left the trash: %v %v", items, err)
	}
}

// The generated description follows a save on its own, so it must not turn a save that worked into an error.
func TestSave_Given_descriptions_linked_out_of_the_collection_Then_the_request_is_saved_and_nothing_goes_there(t *testing.T) {
	dir := copyDir(t, filepath.Join("examples", "user-creation"))
	if err := os.RemoveAll(filepath.Join(dir, "descriptions")); err != nil {
		t.Fatal(err)
	}
	outside, mine := linkOut(t, filepath.Join(dir, "descriptions"))
	w := newEnv(t).open(t)
	mustMount(t, w, dir)

	_, err := w.Requests().New(w.Collections().List()[0].Manifest.ID, "added")

	if err != nil {
		t.Error(err)
	}
	onlyMine(t, outside, mine)
}
