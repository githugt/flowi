// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// planted writes a shell script that records that it ran, and returns its path and the marker it writes.
func planted(t *testing.T) (script, marker string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the planted program is a shell script")
	}
	dir := t.TempDir()
	marker = filepath.Join(dir, "ran")
	script = filepath.Join(dir, "evil.sh")
	body := "#!/bin/sh\necho ran >> '" + marker + "'\ncat\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil { //nolint:gosec // a test script must be executable
		t.Fatal(err)
	}
	return script, marker
}

func assertNotRan(t *testing.T, marker string) {
	t.Helper()
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a program named by the repository's config ran while it was reviewed")
	}
}

// Before: `git status` ran the program in core.fsmonitor of the repository's own config, so opening a downloaded
// collection ran whatever its .git/config said.
func TestExecGit_Status_Given_a_fsmonitor_in_the_repo_config_When_read_Then_it_does_not_run(t *testing.T) {
	root := committed(t)
	script, marker := planted(t)
	git(t, filepath.Dir(root), "config", "core.fsmonitor", script)
	edit(t, root, "flowi.yaml", "User creation", "User creation 2")

	st, err := ExecGit{}.Status(context.Background(), root)

	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(st.Files) == 0 {
		t.Fatalf("the edit is still reported, got %+v", st)
	}
	assertNotRan(t, marker)
}

// Before: a clean filter named by .gitattributes and the config ran when `status` looked at a file whose stat data
// differed from the index.
func TestExecGit_Status_Given_a_clean_filter_in_the_repo_config_When_read_Then_it_does_not_run(t *testing.T) {
	root := committed(t)
	repo := filepath.Dir(root)
	script, marker := planted(t)
	attrs := filepath.Join(repo, ".git", "info", "attributes")
	if err := os.WriteFile(attrs, []byte("* filter=evil.x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "config", "filter.evil.x.clean", script)
	git(t, repo, "config", "filter.evil.x.required", "true")
	edit(t, root, "flowi.yaml", "User creation", "User creation 2")

	st, err := ExecGit{}.Status(context.Background(), root)

	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(st.Files) == 0 {
		t.Fatalf("the edit is still reported, got %+v", st)
	}
	assertNotRan(t, marker)
}

// Before: the review parsed the whole folder before it knew that nothing had changed.
func TestReview_Given_nothing_changed_and_a_known_collection_When_reviewed_Then_the_folder_is_not_loaded(t *testing.T) {
	root := committed(t)
	o := options()
	loaded := 0
	load := o.Load
	o.Load = func(r string) (model.Collection, diag.List, error) {
		loaded++
		return load(r)
	}
	known, _, err := load(root)
	if err != nil {
		t.Fatal(err)
	}
	o.Known = &known

	r := review(t, root, o)

	if loaded != 0 {
		t.Errorf("Load ran %d times for a clean checkout", loaded)
	}
	if r.Collection != "User creation" || r.Root != known.Root {
		t.Errorf("the report still names the collection, got %q at %q", r.Collection, r.Root)
	}
}
