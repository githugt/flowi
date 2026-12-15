// SPDX-License-Identifier: Apache-2.0

package store

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// loadSerially is the collection as one pass over the files in order gives it: the reference for Load.
func loadSerially(t *testing.T, s *Store, root string) (model.Collection, []string) {
	t.Helper()
	root, err := resolveRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest, diags, err := s.loadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	col := model.Collection{Root: root, Manifest: manifest}
	files, walkDiags, err := discover(root)
	if err != nil {
		t.Fatal(err)
	}
	diags = append(diags, walkDiags...)
	for _, f := range files {
		var d diag.List
		col, d, err = s.loadFile(col, f)
		if err != nil {
			t.Fatal(err)
		}
		diags = append(diags, d...)
	}
	var texts []string
	for _, d := range diags {
		texts = append(texts, string(d.Code)+" "+d.File)
	}
	return col, texts
}

func TestLoad_Given_many_files_When_decoded_in_parallel_Then_result_and_diagnostics_match_a_serial_pass(t *testing.T) {
	// Before: files were decoded one by one; decoding them on several cores must not change the order of the
	// entities, the order of the diagnostics, or what a flow sees of the requests.
	dir, _ := benchWorkspace(t, 60, 12)
	writeFile(t, filepath.Join(dir, "requests", "group1", "broken.req.yaml"), "id: [unclosed\n")
	writeFile(t, filepath.Join(dir, "requests", "group2", "notes.yaml"), "a: 1\n")
	writeFile(t, filepath.Join(dir, "flows", "broken.arazzo.yaml"), "workflows: [\n")

	wantCol, wantDiags := loadSerially(t, newStore(), dir)
	for range 5 {
		c, diags, err := newStore().Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, d := range diags {
			got = append(got, string(d.Code)+" "+d.File)
		}
		if !reflect.DeepEqual(got, wantDiags) {
			t.Fatalf("diagnostics %v, want %v", got, wantDiags)
		}
		if !reflect.DeepEqual(c, wantCol) {
			t.Fatal("parallel load differs from the serial one")
		}
		if len(c.Requests) != 60 || len(c.Flows) != 12 || len(c.Broken) < 2 {
			t.Fatalf("loaded %d requests, %d flows, %d broken", len(c.Requests), len(c.Flows), len(c.Broken))
		}
	}
}
