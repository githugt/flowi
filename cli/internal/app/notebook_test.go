// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const cliNotebook = "# Sign in\n\n```flowi\nname: login\nrequest: auth/login\nversion: \"2\"\nwith:\n  email: a@example.com\n```\n\n```flowi\nrequest: auth/verify\nwith:\n  token: \"{{blocks.login.token}}\"\n  subject: \"{{blocks.login.subject}}\"\n  code: \"1\"\n```\n"

var demoToken = regexp.MustCompile(`u-[0-9a-f]{12}\.[0-9a-f]{64}`)

func notebookEnv(t *testing.T, text string) (*sendEnv, string) {
	t.Helper()
	e := newSendEnv(t)
	file := filepath.Join(e.dir, "example", "notebooks", "sign-in.md")
	writeFile(t, file, text)
	return e, file
}

func TestNotebook_Given_a_notebook_When_listed_Then_it_is_there_with_its_blocks(t *testing.T) {
	e, _ := notebookEnv(t, cliNotebook)

	code, out, errOut := e.run(context.Background(), "notebook", "ls", "--collection", "User creation")

	if code != 0 || !strings.Contains(out, "sign-in\t2 blocks") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestNotebook_Given_blocks_that_use_each_other_When_run_Then_the_page_shows_results_and_the_file_is_unchanged(t *testing.T) {
	// Before: n/a. There was no page to write down how to call the API and run it from.
	e, file := notebookEnv(t, cliNotebook)

	code, out, errOut := e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local")

	if code != 0 || strings.Count(out, "<!-- flowi:result -->") != 2 || !strings.Contains(out, "✓ 204") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if demoToken.MatchString(out) {
		t.Error("the page shows the token")
	}
	if got, _ := os.ReadFile(file); string(got) != cliNotebook {
		t.Error("a run without --write changed the notebook")
	}
}

func TestNotebook_Given_write_Then_the_results_are_saved_in_the_file_without_the_token(t *testing.T) {
	e, file := notebookEnv(t, cliNotebook)

	code, _, errOut := e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local", "--write")
	_, _, _ = e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local", "--write")

	saved, _ := os.ReadFile(file)
	if code != 0 || strings.Count(string(saved), "<!-- flowi:result -->") != 2 || demoToken.Match(saved) {
		t.Fatalf("exit %d, stderr %s\n%s", code, errOut, saved)
	}
}

func TestNotebook_Given_a_block_that_fails_Then_exit_1(t *testing.T) {
	e, _ := notebookEnv(t, "```flowi\nrequest: no/such\n```\n")

	code, out, _ := e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local")

	if code != 1 || !strings.Contains(out, "✗") || !strings.Contains(out, "FLW-REQ-001") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestNotebook_Given_html_Then_it_is_one_page_with_no_script_and_export_writes_it_to_a_file(t *testing.T) {
	e, _ := notebookEnv(t, "# <script>x</script>\n\n```flowi\nrequest: auth/login\nversion: \"2\"\nwith:\n  email: a@example.com\n```\n")
	out := filepath.Join(t.TempDir(), "page.html")

	code, page, errOut := e.run(context.Background(), "notebook", "run", "sign-in", "--collection", "User creation", "--env", "local", "--html")
	exportCode, _, exportErr := e.run(context.Background(), "notebook", "export", "sign-in", "--collection", "User creation", "-o", out)

	if code != 0 || strings.Contains(page, "<script") || !strings.Contains(page, "<!doctype html>") {
		t.Fatalf("run --html: exit %d\n%s\n%s", code, page, errOut)
	}
	written, _ := os.ReadFile(out)
	if exportCode != 0 || !strings.Contains(string(written), "<!doctype html>") || strings.Contains(string(written), "<script") {
		t.Fatalf("export: exit %d %s\n%s", exportCode, exportErr, written)
	}
}

func TestExportDocs_Given_a_collection_Then_the_site_is_written_to_the_folder_and_it_has_no_token(t *testing.T) {
	e, _ := notebookEnv(t, cliNotebook)
	dir := filepath.Join(t.TempDir(), "site")

	code, out, errOut := e.run(context.Background(), "export", "docs", "--collection", "User creation", "--out", dir)

	if code != 0 || !strings.Contains(out, "Wrote") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	for _, page := range []string{"index.html", "requests/auth/login.html", "flows/user-creation.html", "notebooks/sign-in.html"} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(page)))
		if err != nil || !strings.Contains(string(data), "<!doctype html>") || demoToken.Match(data) || strings.Contains(string(data), "<script") {
			t.Errorf("page %s: %v", page, err)
		}
	}
}

func TestExportDocs_Given_no_out_Then_it_is_a_usage_error(t *testing.T) {
	e, _ := notebookEnv(t, cliNotebook)

	code, _, errOut := e.run(context.Background(), "export", "docs", "--collection", "User creation")

	if code != 2 || !strings.Contains(errOut, "--out") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

func TestNotebook_Given_steps_When_new_Then_a_page_with_a_block_for_each_is_made(t *testing.T) {
	// Before: n/a. A new notebook was an empty file; the blocks, their names and values were all typed by hand.
	e := newSendEnv(t)

	code, out, errOut := e.run(context.Background(), "notebook", "new", "login-steps", "--collection", "User creation", "--title", "First login", "--step", "auth/login", "--step", "auth/verify")

	saved, _ := os.ReadFile(filepath.Join(e.dir, "example", "notebooks", "login-steps.md"))
	if code != 0 || !strings.Contains(out, "2 blocks") || !strings.Contains(string(saved), "# First login") || !strings.Contains(string(saved), "{{blocks.login.token}}") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s\n%s", code, out, errOut, saved)
	}
}
