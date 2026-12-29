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

// syncEnv imports the pets description (with a flow that reads the pet's name) into the Tools collection and writes a newer
// description beside it that drops the name.
func syncEnv(t *testing.T) (e *sendEnv, newer string) {
	t.Helper()
	e = newSendEnv(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pets.yaml"), strings.Replace(petsSpec, "FIELD", "name", 1))
	newer = filepath.Join(dir, "pets-new.yaml")
	writeFile(t, newer, strings.Replace(petsSpec, "FIELD", "label", 1))
	writeFile(t, filepath.Join(dir, "fetch.arazzo.yaml"), standaloneArazzo+"        outputs:\n          name: $response.body#/name\n")
	for _, args := range [][]string{
		{"import", "openapi", filepath.Join(dir, "pets.yaml"), "--collection", "Tools"},
		{"import", "arazzo", filepath.Join(dir, "fetch.arazzo.yaml"), "--collection", "Tools"},
	} {
		if code, _, errOut := e.run(context.Background(), args...); code != 0 {
			t.Fatalf("%v: exit %d\n%s", args, code, errOut)
		}
	}
	return e, newer
}

// keptPets is the text of the description the collection kept, found wherever the collection is.
func keptPets(t *testing.T, root string) string {
	t.Helper()
	var found string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "pets.openapi.yaml" {
			data, _ := os.ReadFile(p)
			found = string(data)
		}
		return nil
	})
	if found == "" {
		t.Fatal("the collection keeps no pets description")
	}
	return found
}

func TestSync_Given_a_newer_description_that_drops_a_field_a_flow_reads_Then_exit_1_and_nothing_is_written(t *testing.T) {
	// Before: n/a. A newer description could only be imported blind.
	e, newer := syncEnv(t)
	before := keptPets(t, e.dir)

	code, out, errOut := e.run(context.Background(), "sync", newer, "--collection", "Tools")

	if code != 1 || !strings.Contains(out, "the field name is gone") || !strings.Contains(out, "arazzo/fetchName") || !strings.Contains(out, "Nothing was written") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if keptPets(t, e.dir) != before {
		t.Error("a sync without --apply changed the kept description")
	}
}

func TestSync_Given_the_same_description_Then_exit_0_and_it_says_nothing_changed(t *testing.T) {
	e, _ := syncEnv(t)
	same := filepath.Join(t.TempDir(), "same.yaml")
	writeFile(t, same, strings.Replace(petsSpec, "FIELD", "name", 1))

	code, out, errOut := e.run(context.Background(), "sync", same, "--collection", "Tools")

	if code != 0 || !strings.Contains(out, "changes nothing") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestSync_Given_apply_Then_the_description_is_kept_and_a_second_sync_has_nothing_to_say(t *testing.T) {
	e, newer := syncEnv(t)

	code, out, errOut := e.run(context.Background(), "sync", newer, "--collection", "Tools", "--apply")
	again, againOut, _ := e.run(context.Background(), "sync", newer, "--collection", "Tools")

	if code != 0 || !strings.Contains(out, "Wrote") {
		t.Fatalf("apply: exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if again != 0 || !strings.Contains(againOut, "changes nothing") {
		t.Errorf("after applying, a second sync: exit %d\n%s", again, againOut)
	}
	if !strings.Contains(keptPets(t, e.dir), "label") {
		t.Error("the kept description is not the new one")
	}
}

func TestSync_Given_json_output_Then_it_has_the_changes_and_the_flows_reached(t *testing.T) {
	e, newer := syncEnv(t)

	code, out, errOut := e.run(context.Background(), "sync", newer, "--collection", "Tools", "--output", "json")

	if code != 1 || !strings.Contains(out, `"breaking": 1`) || !strings.Contains(out, `"arazzo/fetchName"`) || !strings.Contains(out, `"applied": false`) {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestSync_Given_a_newer_description_with_a_new_version_Then_the_summary_line_and_the_json_say_both(t *testing.T) {
	// Before: the summary said only the name of the description, so a pipeline log did not say which version it saw.
	e, newer := syncEnv(t)
	writeFile(t, newer, strings.Replace(strings.Replace(petsSpec, "FIELD", "label", 1), "version: 1.0.0", "version: 1.1.0", 1))

	_, out, errOut := e.run(context.Background(), "sync", newer, "--collection", "Tools")
	_, js, _ := e.run(context.Background(), "sync", newer, "--collection", "Tools", "--output", "json")

	if !strings.Contains(out, "pets 1.0.0 → 1.1.0: 1 breaking") {
		t.Errorf("summary line has no versions\nstdout: %s\nstderr: %s", out, errOut)
	}
	if !strings.Contains(js, `"from_version": "1.0.0"`) || !strings.Contains(js, `"to_version": "1.1.0"`) {
		t.Errorf("json has no versions: %s", js)
	}
}
