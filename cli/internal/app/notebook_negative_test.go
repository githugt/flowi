// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotebook_Given_a_notebook_that_is_not_there_Then_run_export_and_new_steps_say_so(t *testing.T) {
	e := newSendEnv(t)

	runCode, _, runErr := e.run(context.Background(), "notebook", "run", "missing", "--collection", "User creation")
	exportCode, exportOut, exportErr := e.run(context.Background(), "notebook", "export", "missing", "--collection", "User creation")

	if runCode != 2 || !strings.Contains(runErr, "missing") || exportCode == 0 || exportOut != "" || !strings.Contains(exportErr, "missing") {
		t.Errorf("run: %d %s\nexport: %d %q %s", runCode, runErr, exportCode, exportOut, exportErr)
	}
}

func TestNotebook_Given_a_name_that_is_taken_Then_new_refuses_and_leaves_the_notebook_alone(t *testing.T) {
	e, file := notebookEnv(t, cliNotebook)

	code, _, errOut := e.run(context.Background(), "notebook", "new", "sign-in", "--collection", "User creation", "--step", "auth/login")

	// Before: a name that was taken exited 4 (a system failure), which scripts read as an I/O or network error.
	if got, _ := os.ReadFile(file); code != 2 || !strings.Contains(errOut, "already has a notebook") || string(got) != cliNotebook {
		t.Errorf("exit %d\n%s\nfile:\n%s", code, errOut, got)
	}
}

func TestNotebook_Given_a_step_that_does_not_exist_Then_new_fails_and_makes_no_file(t *testing.T) {
	e := newSendEnv(t)

	code, _, errOut := e.run(context.Background(), "notebook", "new", "broken", "--collection", "User creation", "--step", "auth/login", "--step", "no/such")

	_, statErr := os.Stat(filepath.Join(e.dir, "example", "notebooks", "broken.md"))
	if code == 0 || !strings.Contains(errOut, "no/such") || statErr == nil {
		t.Errorf("exit %d\n%s\nstat %v", code, errOut, statErr)
	}
}

func TestNotebook_Given_the_how_to_style_When_new_Then_one_request_gets_its_needs_listed_and_a_block_to_try_it(t *testing.T) {
	e := newSendEnv(t)

	code, out, errOut := e.run(context.Background(), "notebook", "new", "how-login", "--collection", "User creation", "--style", "howto", "--step", "auth/login")

	saved, _ := os.ReadFile(filepath.Join(e.dir, "example", "notebooks", "how-login.md"))
	if code != 0 || !strings.Contains(out, "1 blocks") || strings.Count(string(saved), "```flowi") != 1 || !strings.Contains(string(saved), "request: auth/login") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s\n%s", code, out, errOut, saved)
	}
}

func TestNotebook_Given_block_Then_only_that_block_runs_and_a_reference_to_one_that_did_not_is_an_error_naming_it(t *testing.T) {
	// Before: n/a. The request is never sent with a hole in it.
	e, _ := notebookEnv(t, cliNotebook)

	code, out, _ := e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local", "--block", "1")

	if code != 1 || strings.Count(out, "<!-- flowi:result -->") != 1 || !strings.Contains(out, "blocks.login") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestNotebook_Given_stop_When_the_first_block_fails_Then_the_rest_are_not_run(t *testing.T) {
	e, _ := notebookEnv(t, "```flowi\nrequest: no/such\n```\n\n```flowi\nname: second\nrequest: auth/login\nversion: \"2\"\nwith:\n  email: a@example.com\n```\n")

	stopCode, stopOut, _ := e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local", "--stop")
	allCode, allOut, _ := e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local")

	if stopCode != 1 || strings.Count(stopOut, "<!-- flowi:result -->") != 1 {
		t.Errorf("stop: exit %d\n%s", stopCode, stopOut)
	}
	if allCode != 1 || strings.Count(allOut, "<!-- flowi:result -->") != 2 {
		t.Errorf("without stop: exit %d\n%s", allCode, allOut)
	}
}

func TestNotebook_Given_json_output_When_listed_Then_the_notebooks_are_an_array_and_an_empty_collection_is_an_empty_array(t *testing.T) {
	withOne, _ := notebookEnv(t, cliNotebook)
	none := newSendEnv(t)
	if err := os.RemoveAll(filepath.Join(none.dir, "example", "notebooks")); err != nil { // the ones the example ships with
		t.Fatal(err)
	}

	code, out, _ := withOne.run(context.Background(), "--output", "json", "notebook", "ls", "--collection", "User creation")
	noneCode, noneOut, _ := none.run(context.Background(), "--output", "json", "notebook", "ls", "--collection", "User creation")

	if code != 0 || !strings.Contains(out, `"Name": "sign-in"`) || noneCode != 0 || strings.TrimSpace(noneOut) != "[]" {
		t.Errorf("exit %d\n%s\nempty: exit %d %q", code, out, noneCode, noneOut)
	}
}

func TestExportDocs_Given_a_folder_that_holds_other_files_Then_pages_are_written_and_the_other_files_are_left_alone(t *testing.T) {
	e, _ := notebookEnv(t, cliNotebook)
	dir := filepath.Join(t.TempDir(), "site")
	writeFile(t, filepath.Join(dir, "CNAME"), "docs.example.com\n")
	writeFile(t, filepath.Join(dir, "index.html"), "old index")

	code, _, errOut := e.run(context.Background(), "export", "docs", "--collection", "User creation", "--out", dir)

	cname, _ := os.ReadFile(filepath.Join(dir, "CNAME"))
	index, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if code != 0 || string(cname) != "docs.example.com\n" || strings.Contains(string(index), "old index") || !strings.Contains(string(index), "<!doctype html>") {
		t.Errorf("exit %d\n%s\nCNAME %q\nindex %q", code, errOut, cname, index)
	}
}

func TestExportDocs_Given_a_collection_that_is_not_mounted_Then_it_fails_and_writes_nothing(t *testing.T) {
	e := newSendEnv(t)
	dir := filepath.Join(t.TempDir(), "site")

	code, _, errOut := e.run(context.Background(), "export", "docs", "--collection", "No such collection", "--out", dir)

	_, statErr := os.Stat(dir)
	if code == 0 || errOut == "" || statErr == nil {
		t.Errorf("exit %d\n%s\nstat %v", code, errOut, statErr)
	}
}

func TestExportDocs_Given_a_typed_credential_in_a_request_Then_the_site_shows_the_redaction(t *testing.T) {
	// Before: a header or query parameter written api_key, private_key or x-jwt was published with its value.
	e, _ := notebookEnv(t, cliNotebook)
	writeFile(t, filepath.Join(e.dir, "example", "requests", "leaky.req.yaml"), "id: 01JA00000000000000000000L1\nname: Leaky\nversions:\n  \"1\":\n    method: GET\n    url: \"{{env.base_url}}/x?api_key=typed-leak\"\n    headers:\n      - key: X-Api_Key\n        value: typed-leak\n")
	dir := filepath.Join(t.TempDir(), "site")

	code, _, errOut := e.run(context.Background(), "export", "docs", "--collection", "User creation", "--out", dir)

	page, _ := os.ReadFile(filepath.Join(dir, "requests", "leaky.html"))
	index, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if code != 0 || strings.Contains(string(page)+string(index), "typed-leak") || !strings.Contains(string(page), "(redacted)") {
		t.Errorf("exit %d\n%s\n%s", code, errOut, page)
	}
}
