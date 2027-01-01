// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

const signInNotebook = "# Sign in\n\nLog in, then check the session:\n\n```flowi\nname: login\nrequest: auth/login\nversion: \"2\"\nwith:\n  email: a@example.com\n```\n\nNow verify it with what the login gave:\n\n```flowi\nrequest: auth/verify\nwith:\n  token: \"{{blocks.login.token}}\"\n  subject: \"{{blocks.login.subject}}\"\n  code: \"1\"\n```\n\nThat is all.\n"

// notebookWorkspace is the demo collection with the sign-in notebook saved in it.
func notebookWorkspace(t *testing.T, text string) (*Workspace, model.ID, string) {
	t.Helper()
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	if err := w.Notebooks().Save(c.Manifest.ID, "sign-in", text, true); err != nil {
		t.Fatal(err)
	}
	return w, c.Manifest.ID, filepath.Join(c.Root, "notebooks", "sign-in.md")
}

func TestNotebooksRun_Given_blocks_that_use_each_others_values_When_run_Then_they_all_pass_and_nothing_is_written(t *testing.T) {
	// Before: n/a. There was no page to write down how to call the API and run it from.
	w, c, file := notebookWorkspace(t, signInNotebook)

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local"})

	if err != nil {
		t.Fatal(err)
	}
	if run.Passed != 2 || run.Failed != 0 || run.Written {
		t.Fatalf("passed %d failed %d written %v: %+v", run.Passed, run.Failed, run.Written, run.Results)
	}
	if run.Results[0].HTTP != 200 || run.Results[1].HTTP != 204 {
		t.Errorf("statuses %d, %d", run.Results[0].HTTP, run.Results[1].HTTP)
	}
	if strings.Count(run.Page, "<!-- flowi:result -->") != 2 || !strings.Contains(run.Page, "# Sign in") || !strings.Contains(run.Page, "That is all.") {
		t.Errorf("page:\n%s", run.Page)
	}
	if got, _ := os.ReadFile(file); string(got) != signInNotebook {
		t.Error("a run without Write changed the notebook")
	}
}

func TestNotebooksRun_Given_a_response_with_a_token_Then_the_page_does_not_show_it_but_a_later_block_can_use_it(t *testing.T) {
	// Before: n/a. A notebook is a file in the collection, and a collection is committed: no credential goes into it.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Write: true})

	if err != nil {
		t.Fatal(err)
	}
	if tokenShape.MatchString(run.Page) {
		t.Errorf("the page shows the token:\n%s", run.Page)
	}
	if !strings.Contains(run.Page, `"token": "(redacted)"`) || !strings.Contains(run.Page, "| `token` | (redacted) |") {
		t.Errorf("the token is not marked as left out:\n%s", run.Page)
	}
	if run.Results[1].HTTP != 204 {
		t.Errorf("the verify block could not use the token the login gave: %+v", run.Results[1])
	}
	if saved, _ := os.ReadFile(filepath.Join(w.Collections().List()[0].Root, "notebooks", "sign-in.md")); tokenShape.Match(saved) {
		t.Error("the saved notebook has the token in it")
	}
}

// tokenShape is what the demo server's tokens look like: u-<12 hex>.<64 hex>.
var tokenShape = regexp.MustCompile(`u-[0-9a-f]{12}\.[0-9a-f]{64}`) //nolint:gochecknoglobals // a pattern of a test

func TestNotebooksRun_Given_write_Then_the_results_are_saved_and_a_second_run_replaces_them(t *testing.T) {
	w, c, file := notebookWorkspace(t, signInNotebook)

	first, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Write: true})
	second, err2 := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Write: true})

	if err != nil || err2 != nil || !first.Written || !second.Written {
		t.Fatalf("errs %v %v", err, err2)
	}
	saved, _ := os.ReadFile(file)
	if strings.Count(string(saved), "<!-- flowi:result -->") != 2 {
		t.Errorf("want one result for each block, not stacked:\n%s", saved)
	}
	if !strings.HasPrefix(string(saved), "# Sign in\n\nLog in, then check the session:\n\n```flowi\nname: login") {
		t.Errorf("the text of the page changed:\n%s", saved)
	}
}

func TestNotebooksRun_Given_a_reference_to_a_block_that_has_not_run_Then_that_block_is_an_error_naming_it(t *testing.T) {
	// only the second block is run: the value it needs was never made
	w, c, _ := notebookWorkspace(t, signInNotebook)

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Only: []int{1}})

	if err != nil || len(run.Results) != 1 || run.Results[0].Status != "error" || !strings.Contains(run.Results[0].Problem, `the block "login" has not run`) || run.Results[0].HTTP != 0 {
		t.Fatalf("err %v results %+v", err, run.Results)
	}
}

func TestNotebooksRun_Given_a_request_the_collection_lacks_Then_the_block_is_an_error_and_the_rest_still_run(t *testing.T) {
	text := "```flowi\nrequest: no/such\n```\n\n```flowi\nrequest: auth/login\nversion: \"2\"\nwith:\n  email: a@example.com\n```\n"
	w, c, _ := notebookWorkspace(t, text)

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local"})

	if err != nil || run.Failed != 1 || run.Passed != 1 || !strings.Contains(run.Results[0].Problem, "FLW-REQ-001") {
		t.Fatalf("err %v failed %d passed %d results %+v", err, run.Failed, run.Passed, run.Results)
	}
}

func TestNotebooksRun_Given_stop_Then_it_ends_at_the_first_block_that_did_not_pass(t *testing.T) {
	text := "```flowi\nrequest: no/such\n```\n\n```flowi\nrequest: auth/login\nwith:\n  email: a@example.com\n```\n"
	w, c, _ := notebookWorkspace(t, text)

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Stop: true})

	if err != nil || len(run.Results) != 1 || run.Failed != 1 {
		t.Errorf("err %v results %+v", err, run.Results)
	}
}

func TestNotebooksRun_Given_a_flow_block_Then_the_flow_runs_and_its_steps_are_listed(t *testing.T) {
	text := "```flowi\nflow: shared/login\ninputs:\n  email: a@b.c\n```\n"
	w, c, _ := notebookWorkspace(t, text)

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local"})

	if err != nil || run.Passed != 1 || !strings.Contains(run.Page, "| steps | |") || !strings.Contains(run.Page, "flow passed · shared/login") {
		t.Fatalf("err %v passed %d\n%s", err, run.Passed, run.Page)
	}
}

func TestNotebooks_Given_a_name_that_leaves_the_folder_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	// Before: n/a. A notebook name becomes a file name, so it must not be able to name another file.
	w, c, _ := notebookWorkspace(t, signInNotebook)
	root := w.Collections().List()[0].Root

	for _, name := range []string{"../escape", "a/../b", "/abs", "a//b", "a/", "a/.hidden", "..", ".hidden", "x\\y", "", "a\x00b", "trailing.", "dir/trailing."} {
		_, errRead := w.Notebooks().Read(c, name)
		errSave := w.Notebooks().Save(c, name, "x", false)
		_, errRun := w.Notebooks().Run(context.Background(), c, name, NotebookRunOptions{})

		if !errors.Is(errRead, ErrNotebookName) || !errors.Is(errSave, ErrNotebookName) || !errors.Is(errRun, ErrNotebookName) {
			t.Errorf("%q: read %v save %v run %v", name, errRead, errSave, errRun)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escape.md")); err == nil {
		t.Error("a file was written outside the notebooks folder")
	}
}

func TestNotebooks_Given_existing_and_missing_Then_save_create_and_read_say_so(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	errExists := w.Notebooks().Save(c, "sign-in", "again", true)
	_, errMissing := w.Notebooks().Read(c, "nope")
	list, errList := w.Notebooks().List(c)
	page, errRead := w.Notebooks().Read(c, "sign-in")

	if !errors.Is(errExists, ErrNotebookExists) || !errors.Is(errMissing, ErrNoNotebook) {
		t.Errorf("exists %v missing %v", errExists, errMissing)
	}
	// the demo collection ships four notebooks of its own (first-login, other-protocols, services, tour); the one saved here sorts before tour
	if errList != nil || len(list) != 5 || list[0].Name != "first-login" || list[1].Name != "other-protocols" || list[2].Name != "services" || list[4].Name != "tour" || list[3].Name != "sign-in" || list[3].Blocks != 2 || list[3].Problems != 0 || list[3].Rel != "notebooks/sign-in.md" {
		t.Errorf("list %+v %v", list, errList)
	}
	if errRead != nil || len(page.Blocks) != 2 || page.Blocks[0].Target != "auth/login" || page.Blocks[0].Name != "login" || page.Blocks[1].Line != 15 {
		t.Errorf("page %+v %v", page.Blocks, errRead)
	}
}

func TestNotebooksHTML_Given_html_in_the_text_Then_it_is_shown_as_text_and_the_markers_are_gone(t *testing.T) {
	w, c, _ := notebookWorkspace(t, "# <b>Title</b>\n\n<script>alert(1)</script>\n\n[x](javascript:alert(1))\n\n```flowi\nrequest: auth/login\nwith:\n  email: a@example.com\n```\n")
	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local"})
	if err != nil {
		t.Fatal(err)
	}

	page := w.Notebooks().HTML("sign-in", run.Page)

	if strings.Contains(page, "<script") || strings.Contains(page, "javascript:") || strings.Contains(page, "<b>") || strings.Contains(page, "flowi:result") {
		t.Errorf("unsafe or unclean page:\n%s", page)
	}
	if !strings.Contains(page, "<title>&lt;b&gt;Title&lt;/b&gt;</title>") || !strings.Contains(page, "language-flowi") || !strings.Contains(page, "200 POST") {
		t.Errorf("page:\n%s", page)
	}
}

func TestExportsDocs_Given_the_demo_collection_Then_a_site_with_every_request_flow_and_notebook_and_no_secret(t *testing.T) {
	// Before: n/a. A collection could only be read inside Flowi.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	site, err := w.Exports().Docs(c)

	if err != nil {
		t.Fatal(err)
	}
	have := map[string]string{}
	for _, f := range site.Files {
		have[f.Path] = string(f.Data)
	}
	for _, want := range []string{"index.html", "requests/auth/login.html", "requests/auth/verify.html", "flows/user-creation.html", "notebooks/sign-in.html"} {
		if _, ok := have[want]; !ok {
			t.Errorf("no page %s", want)
		}
	}
	for file, page := range have {
		if tokenShape.MatchString(page) || strings.Contains(page, "<script") {
			t.Errorf("%s has a token or a script", file)
		}
	}
	if !strings.Contains(have["requests/auth/login.html"], "Examples") {
		t.Error("the pinned examples of login are not on its page")
	}
}

func TestExportsDocsOf_Given_only_notebooks_Then_the_site_has_no_request_or_flow_page_and_the_index_links_none(t *testing.T) {
	// Before: n/a. A site was always the whole collection, so a page of notebooks for a team could not leave the requests out.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	site, err := w.Exports().DocsOf(c, DocsOptions{Notebooks: true})

	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	index := ""
	for _, f := range site.Files {
		paths = append(paths, f.Path)
		if f.Path == "index.html" {
			index = string(f.Data)
		}
	}
	if !slices.Equal(paths, []string{"index.html", "notebooks/first-login.html", "notebooks/other-protocols.html", "notebooks/services.html", "notebooks/sign-in.html", "notebooks/tour.html"}) {
		t.Errorf("pages %v", paths)
	}
	if strings.Contains(index, "requests/") || strings.Contains(index, "flows/") || !strings.Contains(index, "notebooks/sign-in.html") {
		t.Errorf("index:\n%s", index)
	}
}

func TestDocSiteWriteTo_Given_a_page_that_leaves_the_folder_Then_nothing_is_written(t *testing.T) {
	dir := t.TempDir()
	site := DocSite{Files: []DocFile{{Path: "index.html", Data: []byte("ok")}, {Path: "../escape.html", Data: []byte("bad")}}}

	err := site.WriteTo(filepath.Join(dir, "site"))

	if !errors.Is(err, ErrDocsPath) {
		t.Errorf("err %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "site", "index.html")); statErr == nil {
		t.Error("a page was written although another was refused")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "escape.html")); statErr == nil {
		t.Error("a page was written outside the folder")
	}
}

func TestDocSiteWriteTo_Given_a_site_Then_its_pages_are_files_under_the_folder(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)
	site, err := w.Exports().Docs(c)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "docs")

	if err := site.WriteTo(dir); err != nil {
		t.Fatal(err)
	}

	if data, err := os.ReadFile(filepath.Join(dir, "requests", "auth", "login.html")); err != nil || !strings.Contains(string(data), "<!doctype html>") {
		t.Errorf("login page: %v", err)
	}
}

func TestNotebooks_Given_a_notebook_in_a_folder_Then_it_is_listed_read_and_run_by_its_path(t *testing.T) {
	// Before: n/a. Notebooks sit in folders as flows do, so a collection with many keeps them in order.
	w, c, file := notebookWorkspace(t, signInNotebook)
	if err := w.Notebooks().Save(c, "guides/start/first", signInNotebook, true); err != nil {
		t.Fatal(err)
	}

	list, errList := w.Notebooks().List(c)
	page, errRead := w.Notebooks().Read(c, "guides/start/first")
	run, errRun := w.Notebooks().Run(context.Background(), c, "guides/start/first", NotebookRunOptions{Env: "local", Write: true})

	var names []string
	for _, n := range list {
		names = append(names, n.Name)
	}
	if errList != nil || !slices.Equal(names, []string{"first-login", "guides/start/first", "other-protocols", "services", "sign-in", "tour"}) {
		t.Errorf("list %v %v", names, errList)
	}
	if errRead != nil || len(page.Blocks) != 2 || page.Name != "guides/start/first" {
		t.Errorf("read %+v %v", page, errRead)
	}
	saved, _ := os.ReadFile(filepath.Join(filepath.Dir(file), "guides", "start", "first.md"))
	if errRun != nil || !run.Written || !strings.Contains(string(saved), "<!-- flowi:result -->") {
		t.Errorf("run %v written %v\n%s", errRun, run.Written, saved)
	}
}

func TestNotebooksRunIn_Given_a_draft_Then_it_runs_the_draft_and_writes_nothing(t *testing.T) {
	// Before: a run was of the saved file, so a change that was not saved could not be tried.
	w, c, file := notebookWorkspace(t, signInNotebook)
	draft := "```flowi\nname: draft\nrequest: auth/login\nversion: \"2\"\nwith:\n  email: a@example.com\nexpect: 200\n```\n"

	run, err := w.Notebooks().RunIn(context.Background(), c, "sign-in", draft, NotebookRunOptions{Env: "local", Write: true})

	onDisk, _ := os.ReadFile(file)
	if err != nil || run.Passed != 1 || run.Written || !strings.Contains(run.Page, "name: draft") || !strings.Contains(run.Page, "<!-- flowi:result -->") {
		t.Fatalf("err %v passed %d written %v\n%s", err, run.Passed, run.Written, run.Page)
	}
	if string(onDisk) != signInNotebook {
		t.Errorf("the saved page changed:\n%s", onDisk)
	}
}

func TestNotebooksMove_Given_a_new_name_in_a_folder_Then_the_file_moves_there_and_the_old_folder_goes_when_empty(t *testing.T) {
	// Before: a notebook could not be renamed or moved from the app.
	w, c, file := notebookWorkspace(t, signInNotebook)
	root := filepath.Dir(filepath.Dir(file))
	if err := w.Notebooks().Move(c, "sign-in", "guides/start/sign-in"); err != nil {
		t.Fatal(err)
	}

	err := w.Notebooks().Move(c, "guides/start/sign-in", "login")

	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "notebooks", "login.md")); err != nil {
		t.Errorf("the notebook is not where it was moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "notebooks", "guides")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the emptied folders are still there: %v", err)
	}
	list, _ := w.Notebooks().List(c)
	if !slices.ContainsFunc(list, func(n NotebookInfo) bool { return n.Name == "login" }) || slices.ContainsFunc(list, func(n NotebookInfo) bool { return n.Name == "sign-in" }) {
		t.Errorf("list %+v", list)
	}
}

func TestNotebooksMove_Given_a_name_that_is_taken_or_not_there_or_not_allowed_Then_it_is_refused_and_nothing_moves(t *testing.T) {
	w, c, file := notebookWorkspace(t, signInNotebook)
	if err := w.Notebooks().Save(c, "other", "# Other\n", true); err != nil {
		t.Fatal(err)
	}

	taken := w.Notebooks().Move(c, "sign-in", "other")
	missing := w.Notebooks().Move(c, "nope", "elsewhere")
	bad := w.Notebooks().Move(c, "sign-in", "../escape")
	same := w.Notebooks().Move(c, "sign-in", "sign-in")

	if !errors.Is(taken, ErrNotebookExists) || !errors.Is(missing, ErrNoNotebook) || !errors.Is(bad, ErrNotebookName) || same != nil {
		t.Errorf("taken %v, missing %v, bad %v, same %v", taken, missing, bad, same)
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the notebook moved anyway: %v", err)
	}
}

func TestNotebooksDuplicate_Given_a_notebook_Then_a_copy_with_the_same_text_sits_beside_it(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	first, err1 := w.Notebooks().Duplicate(c, "sign-in")
	second, err2 := w.Notebooks().Duplicate(c, "sign-in")

	if err1 != nil || err2 != nil || first != "sign-in-copy" || second != "sign-in-copy-2" {
		t.Fatalf("%q %v, %q %v", first, err1, second, err2)
	}
	page, err := w.Notebooks().Read(c, second)
	if err != nil || page.Text != signInNotebook {
		t.Errorf("copy %q, %v", page.Text, err)
	}
}

func TestNotebooksDelete_Given_a_notebook_in_a_folder_Then_it_goes_to_the_trash_and_Restore_puts_it_back_in_its_folder(t *testing.T) {
	// Before: a notebook could not be deleted from the app, and a delete would have left nothing to undo it with.
	w, c, _ := notebookWorkspace(t, signInNotebook)
	if err := w.Notebooks().Move(c, "sign-in", "guides/sign in"); err != nil {
		t.Fatal(err)
	}

	item, err := w.Trash().DeleteNotebook(c, "guides/sign in")
	if err != nil {
		t.Fatal(err)
	}
	gone, _ := w.Notebooks().List(c)
	if err := w.Notebooks().Save(c, "guides/sign in", "# New one\n", true); err != nil { // the name is taken again before the restore
		t.Fatal(err)
	}
	path, restoreErr := w.Trash().Restore(item.ID)

	if item.Kind != TrashNotebook || slices.ContainsFunc(gone, func(n NotebookInfo) bool { return n.Name == "guides/sign in" }) {
		t.Errorf("item %+v, still listed %+v", item, gone)
	}
	if restoreErr != nil || path != "guides/sign in-restored" {
		t.Fatalf("restored as %q, %v", path, restoreErr)
	}
	page, err := w.Notebooks().Read(c, "guides/sign in-restored")
	if err != nil || page.Text != signInNotebook {
		t.Errorf("restored text %q, %v", page.Text, err)
	}
}

func TestTrashRestore_Given_a_notebook_item_that_names_a_file_outside_its_own_page_Then_it_is_refused(t *testing.T) {
	// item.json is plain data on disk: a damaged one must not steer a restore elsewhere.
	bad := TrashedItem{Kind: TrashNotebook, Path: "a", Files: []string{"notebooks/../flowi.yaml"}}
	good := TrashedItem{Kind: TrashNotebook, Path: "guides/a b", Files: []string{"notebooks/guides/a b.md"}}

	if trashedItemSafe(bad) || !trashedItemSafe(good) {
		t.Errorf("bad %v, good %v", trashedItemSafe(bad), trashedItemSafe(good))
	}
}
