// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pinnedExamples are the example files under a collection folder.
func pinnedExamples(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(filepath.ToSlash(p), ".examples/") {
			found = append(found, p)
		}
		return nil
	})
	return found
}

func mockEnv(t *testing.T) *sendEnv {
	t.Helper()
	e := newSendEnv(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pets.yaml"), strings.Replace(petsSpec, "FIELD", "name", 1))
	if code, _, errOut := e.run(context.Background(), "import", "openapi", filepath.Join(dir, "pets.yaml"), "--collection", "Tools"); code != 0 {
		t.Fatalf("import: exit %d\n%s", code, errOut)
	}
	return e
}

func TestMock_Given_an_imported_description_When_run_without_apply_Then_it_lists_the_examples_and_writes_nothing(t *testing.T) {
	// Before: n/a. An imported description pinned no answers, so 'flowi serve' had nothing to say for it.
	e := mockEnv(t)
	before := len(pinnedExamples(t, filepath.Join(e.dir, "tools")))

	code, out, errOut := e.run(context.Background(), "mock", "--collection", "Tools")

	if code != 0 || !strings.Contains(out, "+ ") || !strings.Contains(out, "1 examples would be written") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if after := len(pinnedExamples(t, filepath.Join(e.dir, "tools"))); after != before {
		t.Errorf("a preview wrote %d files", after-before)
	}
}

func TestMock_Given_apply_Then_the_example_is_a_file_with_a_value_that_fits_and_a_second_run_keeps_it(t *testing.T) {
	e := mockEnv(t)

	code, out, errOut := e.run(context.Background(), "mock", "--collection", "Tools", "--apply")
	again, againOut, _ := e.run(context.Background(), "mock", "--collection", "Tools")

	if code != 0 || !strings.Contains(out, "Wrote 1 examples") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	files := pinnedExamples(t, filepath.Join(e.dir, "tools"))
	if len(files) != 1 {
		t.Fatalf("example files: %v", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	data := string(raw)
	if !strings.Contains(data, `"name": "string"`) || !strings.Contains(data, `"status": 200`) {
		t.Errorf("example:\n%s", data)
	}
	if again != 0 || !strings.Contains(againOut, "already there, kept") || !strings.Contains(againOut, "0 examples would be written") {
		t.Errorf("second run: exit %d\n%s", again, againOut)
	}
}

func TestMock_Given_a_collection_that_keeps_no_description_Then_it_says_so_and_exits_non_zero(t *testing.T) {
	e := newSendEnv(t)

	code, _, errOut := e.run(context.Background(), "mock", "--collection", "Tools")

	if code == 0 || !strings.Contains(errOut, "keeps no spec") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}
