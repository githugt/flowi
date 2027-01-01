// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

// Before: an id, a version label or an edit_overlay that was not one was reported and then used as it was written, as
// part of a file path. A collection from someone else could write saved responses, cookies and data files anywhere.
func TestMount_Given_ids_and_labels_that_are_paths_Then_nothing_of_the_collection_leaves_its_data_folder(t *testing.T) {
	const evil = "../../../../evil"
	dir := copyDir(t, filepath.Join("examples", "user-creation"))
	edit := func(file string, pairs ...string) {
		t.Helper()
		path := filepath.Join(dir, file)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(pairs); i += 2 {
			if !bytes.Contains(data, []byte(pairs[i])) {
				t.Fatalf("%s has no %q", file, pairs[i])
			}
			data = bytes.Replace(data, []byte(pairs[i]), []byte(pairs[i+1]), 1)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	edit("flowi.yaml", "id: 01JA0000000000000000000001", "id: "+evil)
	edit("flows/user-creation.arazzo.yaml", "id: 01JA0000000000000000000020", "id: "+evil)
	hostile := "id: " + evil + "\nname: Hostile\nedit_overlay: /../../../x\nversions:\n  \"" + evil + "\":\n    method: GET\n    url: http://127.0.0.1:1/\n"
	if err := os.WriteFile(filepath.Join(dir, "requests", "hostile.req.yaml"), []byte(hostile), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	w := e.open(t)

	mustMount(t, w, dir)

	c := w.Collections().List()[0]
	inside := func(what, path, root string) {
		t.Helper()
		if rel, err := filepath.Rel(root, path); err != nil || !filepath.IsLocal(rel) {
			t.Errorf("%s reaches %s, outside %s", what, path, root)
		}
	}
	data := w.Collections().DataDir(c.Manifest.ID)
	inside("the data folder", data, filepath.Join(e.home, "config"))
	for _, f := range c.Flows {
		inside("flow "+f.Path, filepath.Join(data, "runs", string(f.ID)), data)
	}
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			inside("request "+r.Path, filepath.Join(data, "responses", string(r.ID), engine.ResponseKey(v.Label, r.EditOverlay)), data)
		}
		if strings.ContainsAny(r.EditOverlay, `/\`) {
			t.Errorf("edit_overlay %q is a path", r.EditOverlay)
		}
	}
}
