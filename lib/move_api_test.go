// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/diag"
)

func TestMoveRequest_should_move_a_request_to_another_collection_keeping_its_id_and_edit(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	source := requestOf(t, w, target)
	other, err := w.Collections().Init(filepath.Join(t.TempDir(), "other"), "Other", true)
	if err != nil {
		t.Fatal(err)
	}
	_ = w.storeEdit(target, source.Versions[0].Label, editOf("http://kept-edit"), SaveOptions{})

	moved, err := w.Requests().Move(target, other.ID, "users/signin")

	_, after, findErr := w.requestFor(moved)
	_, _, goneErr := w.requestFor(target)
	_, statErr := os.Stat(source.File)
	if err != nil || findErr != nil || after.ID != source.ID || after.Path != "users/signin" || after.Edit == nil || after.Edit.URL != "http://kept-edit" {
		t.Fatalf("err %v find %v request %+v", err, findErr, after)
	}
	if goneErr == nil || !os.IsNotExist(statErr) {
		t.Fatalf("the source must be gone: lookup %v stat %v", goneErr, statErr)
	}
}

// Before: the saved responses stayed behind, so the moved request came back as never sent.
func TestMoveRequest_Given_a_saved_response_When_moved_to_another_collection_Then_it_goes_along(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	other, err := w.Collections().Init(filepath.Join(t.TempDir(), "other"), "Other", true)
	if err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(w.Collections().DataDir(target.Collection), "responses", string(target.Request), "1")
	if err := os.MkdirAll(saved, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(saved, "last.json"), []byte(`{"status":201}`), 0o600); err != nil {
		t.Fatal(err)
	}

	moved, err := w.Requests().Move(target, other.ID, "users/signin")

	rec, ok := w.Responses().Last(moved, "1")
	if err != nil || !ok || rec.Status != 201 {
		t.Fatalf("err %v found %v record %+v", err, ok, rec)
	}
}

func TestMoveRequest_should_rename_within_a_collection(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	source := requestOf(t, w, target)

	moved, err := w.Requests().Move(target, target.Collection, "auth/renamed")

	_, after, _ := w.requestFor(moved)
	if err != nil || after.Path != "auth/renamed" || after.ID != source.ID || filepath.Base(after.File) != "renamed.req.yaml" {
		t.Fatalf("err %v request %+v", err, after)
	}
}

func TestMoveRequest_Given_an_existing_destination_or_bad_path_Then_FLW_WRITE_006_and_nothing_moves(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	source := requestOf(t, w, target)
	other := w.Collections().List()[0]
	verify := ""
	for _, r := range other.Requests {
		if r.ID != source.ID {
			verify = r.Path
			break
		}
	}

	_, exists := w.Requests().Move(target, target.Collection, verify)
	_, bad := w.Requests().Move(target, target.Collection, "../escape")

	_, stillThere, err := w.requestFor(target)
	if !slices.Equal(codesOfErr(exists), []diag.Code{diag.CodeWriteMovePath}) || !slices.Equal(codesOfErr(bad), []diag.Code{diag.CodeWriteMovePath}) || err != nil || stillThere.File != source.File {
		t.Fatalf("exists %v bad %v err %v", exists, bad, err)
	}
}

func TestMoveRequest_Given_an_unknown_collection_Then_FLW_WS_005(t *testing.T) {
	w := demoWorkspace(t)

	_, err := w.Requests().Move(loginTarget(t, w), "01JA0000000000000000000099", "x")

	if !slices.Equal(codesOfErr(err), []diag.Code{diag.CodeWSUnknownCollection}) {
		t.Fatalf("err %v", err)
	}
}

func TestMoveFlow_should_rename_and_move_a_flow_keeping_its_id_and_layout(t *testing.T) {
	// Before: a mistyped flow could only be fixed with Duplicate then Delete, which loses its saved runs.
	w := demoWorkspace(t)
	target, source := userCreation(t, w)
	layout := layoutFile(source.File)
	if err := os.WriteFile(layout, []byte("nodes: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := w.Flows().Move(target, "journeys/signup")

	_, after, findErr := w.flowFor(moved)
	_, oldLayout := os.Stat(layout)
	_, newLayout := os.Stat(layoutFile(after.File))
	if err != nil || findErr != nil || after.ID != source.ID || after.Path != "journeys/signup" || filepath.Base(after.File) != "signup.arazzo.yaml" || len(after.Nodes) != len(source.Nodes) {
		t.Fatalf("err %v find %v flow %+v", err, findErr, after)
	}
	if !os.IsNotExist(oldLayout) || newLayout != nil {
		t.Fatalf("old layout %v, new layout %v", oldLayout, newLayout)
	}
}

func TestMoveFlow_Given_a_taken_or_bad_path_Then_FLW_WRITE_006_and_nothing_moves(t *testing.T) {
	w := demoWorkspace(t)
	target, source := userCreation(t, w)
	c := w.Collections().List()[0]
	taken := ""
	for _, f := range c.Flows {
		if f.ID != source.ID {
			taken = f.Path
			break
		}
	}
	if taken == "" {
		t.Skip("the demo has one flow")
	}

	_, exists := w.Flows().Move(target, taken)
	_, bad := w.Flows().Move(target, "../escape")

	_, still, err := w.flowFor(target)
	if !slices.Equal(codesOfErr(exists), []diag.Code{diag.CodeWriteMovePath}) || !slices.Equal(codesOfErr(bad), []diag.Code{diag.CodeWriteMovePath}) || err != nil || still.File != source.File {
		t.Fatalf("exists %v bad %v err %v", exists, bad, err)
	}
}

func TestMoveFlow_Given_the_same_path_Then_nothing_changes(t *testing.T) {
	w := demoWorkspace(t)
	target, source := userCreation(t, w)

	got, err := w.Flows().Move(target, source.Path)

	if err != nil || got != target {
		t.Fatalf("got %+v err %v", got, err)
	}
}

// Before: when the old file could not be removed the move returned with both files in place, and the next load
// reported two flows with the same id.
func TestMoveFlow_Given_the_old_file_cannot_be_removed_Then_the_copy_is_taken_back(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes files from a read-only folder")
	}
	if runtime.GOOS == "windows" {
		t.Skip("a read-only folder on Windows still lets its files be removed")
	}
	w := demoWorkspace(t)
	target, source := userCreation(t, w)
	dir := filepath.Dir(source.File)
	dest := filepath.Join(dir, "journeys")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil { // the old file cannot be unlinked; the new folder is still writable
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	_, err := w.Flows().Move(target, "journeys/signup")

	if err == nil {
		t.Fatal("want the removal error")
	}
	if _, statErr := os.Stat(source.File); statErr != nil {
		t.Fatalf("the original is gone: %v", statErr)
	}
	left, _ := filepath.Glob(filepath.Join(dest, "signup*"))
	if len(left) != 0 {
		t.Fatalf("the copy was left behind: %v", left)
	}
}
