// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/workspace"
)

func TestNewDraft_should_mount_a_collection_under_the_drafts_dir(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)

	m, err := w.Drafts().New("Try-out")

	if err != nil {
		t.Fatal(err)
	}
	if !w.Drafts().Is(m.ID) {
		t.Fatal("not a draft")
	}
	root := w.Collections().List()[0].Root
	drafts, _ := filepath.EvalSymlinks(workspace.DraftsDir(e.opts.Paths, workspace.DefaultName))
	if !strings.HasPrefix(root, drafts) {
		t.Fatalf("root %s", root)
	}
}

func TestIsDraft_Given_a_collection_in_a_user_folder_Then_false(t *testing.T) {
	w := newEnv(t).open(t)
	m, err := w.Collections().Init(filepath.Join(t.TempDir(), "mine"), "mine", true)
	if err != nil {
		t.Fatal(err)
	}

	got := w.Drafts().Is(m.ID)

	if got {
		t.Fatal("user folder reported as draft")
	}
}

func TestNewScratchRequest_should_create_Scratch_once_and_number_requests(t *testing.T) {
	w := newEnv(t).open(t)

	first, err1 := w.Drafts().NewScratchRequest()
	second, err2 := w.Drafts().NewScratchRequest()

	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if len(w.Collections().List()) != 1 || w.Collections().List()[0].Manifest.Name != "Scratch" || first.Collection != second.Collection {
		t.Fatalf("collections %+v", w.Collections().List())
	}
	paths := []string{}
	for _, r := range w.Collections().List()[0].Requests {
		paths = append(paths, r.Path)
	}
	slices.Sort(paths)
	if strings.Join(paths, ",") != "untitled,untitled-2" {
		t.Fatalf("paths %v", paths)
	}
}

func TestScratch_Given_unmounted_scratch_folder_Then_mounts_it_again(t *testing.T) {
	w := newEnv(t).open(t)
	target, err := w.Drafts().NewScratchRequest()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Collections().Unmount(target.Collection); err != nil {
		t.Fatal(err)
	}

	m, err := w.Drafts().Scratch()

	if err != nil {
		t.Fatal(err)
	}
	if m.ID != target.Collection || len(w.Collections().List()[0].Requests) != 1 {
		t.Fatalf("got %s with %+v", m.ID, w.Collections().List())
	}
}

func TestDrafts_should_survive_reopening(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	m, err := w.Drafts().New("kept")
	if err != nil {
		t.Fatal(err)
	}

	again := e.open(t)

	if !again.Drafts().Is(m.ID) || len(again.Collections().List()) != 1 {
		t.Fatalf("collections %+v", again.Collections().List())
	}
}

func TestSaveDraft_should_move_files_keep_id_and_stop_being_a_draft(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	target, err := w.Drafts().NewScratchRequest()
	if err != nil {
		t.Fatal(err)
	}
	draftRoot := w.Collections().List()[0].Root
	dir := filepath.Join(t.TempDir(), "saved")

	err = w.Drafts().Save(target.Collection, dir)

	if err != nil {
		t.Fatal(err)
	}
	if w.Drafts().Is(target.Collection) {
		t.Fatal("still a draft")
	}
	if _, err := os.Stat(filepath.Join(dir, "requests", "untitled.req.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(draftRoot); !os.IsNotExist(err) {
		t.Fatalf("draft dir left behind: %v", err)
	}
	again := e.open(t)
	if again.Collections().List()[0].Manifest.ID != target.Collection || len(again.Collections().List()[0].Requests) != 1 {
		t.Fatalf("reopened %+v", again.Collections().List())
	}
}

func TestSaveDraft_Given_a_bad_target_Then_refused_and_draft_untouched(t *testing.T) {
	w := newEnv(t).open(t)
	m, err := w.Drafts().New("d")
	if err != nil {
		t.Fatal(err)
	}
	root := w.Collections().List()[0].Root
	full := t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "keep.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"non-empty folder": full,
		"inside the draft": filepath.Join(root, "requests", "nested"),
		"the draft itself": root,
	}
	for name, dir := range cases {
		t.Run(name, func(t *testing.T) {
			err := w.Drafts().Save(m.ID, dir)

			if err == nil {
				t.Fatal("accepted")
			}
			if !w.Drafts().Is(m.ID) {
				t.Fatal("no longer a draft")
			}
			if _, err := os.Stat(filepath.Join(root, "flowi.yaml")); err != nil {
				t.Fatal(err)
			}
		})
	}
	if data, _ := os.ReadFile(filepath.Join(full, "keep.txt")); string(data) != "mine" {
		t.Fatal("user file changed")
	}
}

func TestSaveDraft_Given_an_unwritable_target_Then_no_partial_folder(t *testing.T) {
	w := newEnv(t).open(t)
	m, err := w.Drafts().New("d")
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) }) // let TempDir clean up

	err = w.Drafts().Save(m.ID, filepath.Join(parent, "saved"))

	if err == nil {
		t.Skip("running with permissions that ignore mode bits")
	}
	if !w.Drafts().Is(m.ID) {
		t.Fatal("no longer a draft")
	}
	if _, err := os.Stat(filepath.Join(parent, "saved")); !os.IsNotExist(err) {
		t.Fatalf("partial folder: %v", err)
	}
}

func TestSaveDraft_Given_a_user_collection_Then_refused(t *testing.T) {
	w := newEnv(t).open(t)
	m, err := w.Collections().Init(filepath.Join(t.TempDir(), "mine"), "mine", true)
	if err != nil {
		t.Fatal(err)
	}

	err = w.Drafts().Save(m.ID, filepath.Join(t.TempDir(), "elsewhere"))

	if err == nil {
		t.Fatal("moved a user collection")
	}
}

func TestDiscardDraft_should_unmount_and_delete_only_drafts(t *testing.T) {
	w := newEnv(t).open(t)
	draft, err := w.Drafts().New("d")
	if err != nil {
		t.Fatal(err)
	}
	draftRoot := w.Collections().List()[0].Root
	userDir := filepath.Join(t.TempDir(), "mine")
	mine, err := w.Collections().Init(userDir, "mine", true)
	if err != nil {
		t.Fatal(err)
	}

	errDraft := w.discardDraft(draft.ID)
	errMine := w.discardDraft(mine.ID)

	if errDraft != nil {
		t.Fatal(errDraft)
	}
	if errMine == nil {
		t.Fatal("discarded a user collection")
	}
	if _, err := os.Stat(draftRoot); !os.IsNotExist(err) {
		t.Fatalf("draft dir left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(userDir, "flowi.yaml")); err != nil {
		t.Fatal(err)
	}
	ids := []model.ID{}
	for _, c := range w.Collections().List() {
		ids = append(ids, c.Manifest.ID)
	}
	if len(ids) != 1 || ids[0] != mine.ID {
		t.Fatalf("mounted %v", ids)
	}
}

func TestNewScratchRequest_Given_concurrent_calls_Then_one_Scratch_and_distinct_names(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	const calls = 8
	errs := make(chan error, calls)

	var wg sync.WaitGroup
	for range calls {
		wg.Go(func() { _, err := w.Drafts().NewScratchRequest(); errs <- err })
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	again := e.open(t)
	if len(again.Collections().List()) != 1 || len(again.Collections().List()[0].Requests) != calls {
		t.Fatalf("collections %+v", again.Collections().List())
	}
	if err := again.discardDraft(again.Collections().List()[0].Manifest.ID); err != nil {
		t.Fatalf("scratch unusable after reopen: %v", err)
	}
}

func TestSaveDraft_Given_a_target_inside_Flow_I_own_dir_Then_refused(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	a, err := w.Drafts().New("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Drafts().New("b"); err != nil {
		t.Fatal(err)
	}
	var bRoot string
	for _, c := range w.Collections().List() {
		if c.Manifest.ID != a.ID {
			bRoot = c.Root
		}
	}
	wsDir := workspace.Dir(e.opts.Paths, workspace.DefaultName)
	for name, dir := range map[string]string{
		"inside another draft": filepath.Join(bRoot, "sub"),
		"the drafts dir":       filepath.Join(wsDir, "drafts", "mine"),
		"the data dir":         filepath.Join(wsDir, "data", "x"),
	} {
		t.Run(name, func(t *testing.T) {
			err := w.Drafts().Save(a.ID, dir)

			if err == nil {
				t.Fatalf("saved into %s", dir)
			}
			if !w.Drafts().Is(a.ID) {
				t.Fatal("no longer a draft")
			}
		})
	}
}

func TestDraftsDir_should_belong_to_the_default_user(t *testing.T) {
	e := newEnv(t)

	dir := workspace.DraftsDir(e.opts.Paths, workspace.DefaultName)

	if !strings.HasSuffix(filepath.ToSlash(dir), "/users/"+workspace.DefaultUser+"/drafts") {
		t.Fatalf("drafts dir %s", dir)
	}
}

func TestSessionDir_should_name_a_session_folder_of_the_default_user_without_creating_it(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)

	dir := w.Drafts().SessionDir()

	if !strings.HasSuffix(filepath.ToSlash(dir), "/users/"+workspace.DefaultUser+"/session") {
		t.Fatalf("session dir %s", dir)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Errorf("%s exists: the library only names the place", dir)
	}
}

// Before this change drafts lived directly under the workspace directory. They
// stay where they are (they are mounted by path) and stay drafts.
func TestIsDraft_Given_a_draft_from_before_users_Then_still_a_draft_and_Scratch_is_reused(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	legacyScratch := filepath.Join(workspace.Dir(e.opts.Paths, workspace.DefaultName), "drafts", "scratch")
	m, err := w.Collections().Init(legacyScratch, "Scratch", true)
	if err != nil {
		t.Fatal(err)
	}

	again, scratchErr := w.Drafts().Scratch()

	if scratchErr != nil || !w.Drafts().Is(m.ID) || again.ID != m.ID || len(w.Collections().List()) != 1 {
		t.Fatalf("err %v draft %v ids %s/%s collections %d", scratchErr, w.Drafts().Is(m.ID), again.ID, m.ID, len(w.Collections().List()))
	}
}
