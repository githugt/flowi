// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

const captureHeader = "seq,at,type,key,partition,offset,headers,body\n"

func TestFilesOf_Given_capture_files_When_listed_Then_the_ones_no_request_reads_are_listed_and_every_capture_can_be_sent(t *testing.T) {
	// Before: a recording that no request reads was not listed anywhere, so yesterday's could not be sent again from the page.
	root := t.TempDir()
	write := func(rel, text string) {
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("captures/day.csv", captureHeader+"1,,,,0,0,{},a\n")
	write("captures/read.csv", captureHeader+"1,,,,0,0,{},a\n")
	write("captures/notes.csv", "a,b\n1,2\n")
	write("captures/readme.txt", "text")
	write("data/sales.csv", "a,b\n1,2\n")
	c := model.Collection{Root: root, Requests: []model.Request{
		{Path: "reports/read", Versions: []model.RequestVersion{{File: &model.DataFile{Path: "captures/read.csv"}}}},
		{Path: "reports/sales", Versions: []model.RequestVersion{{File: &model.DataFile{Path: "data/sales.csv"}}}},
	}}

	got := filesOf(c)

	byPath := map[string]PageFile{}
	for _, f := range got.Files {
		byPath[f.Path] = f
	}
	if len(got.Files) != 3 {
		t.Fatalf("files %+v", got.Files)
	}
	if f := byPath["captures/day.csv"]; f.Kind != "capture" || !f.Capture || len(f.Requests) != 0 {
		t.Errorf("a recording no request reads: %+v", f)
	}
	if f := byPath["captures/read.csv"]; f.Kind != "data" || !f.Capture || len(f.Requests) != 1 {
		t.Errorf("a recording a request reads: %+v", f)
	}
	if f := byPath["data/sales.csv"]; f.Kind != "data" || f.Capture {
		t.Errorf("a CSV that is not a recording: %+v", f)
	}
}
