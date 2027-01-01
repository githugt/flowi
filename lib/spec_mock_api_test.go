// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSpecsMock_Given_a_kept_description_Then_the_plan_pins_an_example_for_each_response_and_writes_nothing(t *testing.T) {
	// Before: n/a. An imported description made requests, and a person pinned answers one at a time.
	w, c := syncedCollection(t)
	before := treeOf(t, rootOf(t, w, c))

	plan, err := w.Specs().Mock(c, keptName)

	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Examples) == 0 || len(plan.NoRequest) != 0 {
		t.Fatalf("examples %v, no request for %v", plan.Examples, plan.NoRequest)
	}
	for _, ex := range plan.Examples {
		if ex.Status < 100 || ex.Status > 599 || filepath.Ext(ex.File) != ".json" {
			t.Errorf("example %+v", ex)
		}
	}
	after := treeOf(t, rootOf(t, w, c))
	if len(before) != len(after) {
		t.Fatalf("a preview wrote files: %d before, %d after", len(before), len(after))
	}
}

func TestSpecsApplyMock_Given_a_plan_Then_the_examples_are_files_the_replayer_reads_and_a_second_plan_has_nothing_to_add(t *testing.T) {
	w, c := syncedCollection(t)
	plan, err := w.Specs().Mock(c, keptName)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Specs().ApplyMock(plan); err != nil {
		t.Fatal(err)
	}
	again, err := w.Specs().Mock(c, keptName)

	if err != nil {
		t.Fatal(err)
	}
	if len(again.Examples) != 0 || len(again.Kept) != len(plan.Examples) {
		t.Fatalf("a second plan wants to write %d and keeps %d, the first wrote %d", len(again.Examples), len(again.Kept), len(plan.Examples))
	}
	root := rootOf(t, w, c)
	first := plan.Examples[0]
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(first.File)))
	if err != nil {
		t.Fatal(err)
	}
	var ex struct {
		Status  int `json:"status"`
		Version string
	}
	if json.Unmarshal(data, &ex) != nil || ex.Status != first.Status {
		t.Fatalf("file %s: %s", first.File, data)
	}
}

func TestSpecsApplyMock_Given_an_example_somebody_wrote_Then_it_is_kept_as_it_is(t *testing.T) {
	// Before: n/a. A hand-written answer is what the person wants served, whatever the description says.
	w, c := syncedCollection(t)
	plan, err := w.Specs().Mock(c, keptName)
	if err != nil {
		t.Fatal(err)
	}
	root := rootOf(t, w, c)
	mine := filepath.Join(root, filepath.FromSlash(plan.Examples[0].File))
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte(`{"status":200,"body":{"mine":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	again, err := w.Specs().Mock(c, keptName)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Specs().ApplyMock(plan); /* the old plan, made before the file existed */ err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(mine)
	if string(got) != `{"status":200,"body":{"mine":true}}` {
		t.Errorf("the example was replaced: %s", got)
	}
	if !slices.ContainsFunc(again.Kept, func(e MockExample) bool { return e.File == plan.Examples[0].File }) {
		t.Errorf("a new plan does not say it keeps it: %+v", again.Kept)
	}
}

func TestSpecsMock_Given_an_example_under_another_name_for_a_documented_response_Then_that_response_is_kept_not_pinned_again(t *testing.T) {
	// Before: only a file with the status's own name counted as there already, so a hand-written "created.json" for a 201
	// got a second 201.json beside it and the replayer had two answers for one response.
	w, c := syncedCollection(t)
	plan, err := w.Specs().Mock(c, keptName)
	if err != nil {
		t.Fatal(err)
	}
	first := plan.Examples[0]
	root := rootOf(t, w, c)
	mine := filepath.Join(root, "requests", filepath.FromSlash(first.Request)+".examples", "mine.json")
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte(`{"status":`+strconv.Itoa(first.Status)+`,"body":{"mine":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	again, err := w.Specs().Mock(c, keptName)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Specs().ApplyMock(again); err != nil {
		t.Fatal(err)
	}

	if slices.ContainsFunc(again.Examples, func(e MockExample) bool { return e.Request == first.Request && e.Status == first.Status }) {
		t.Errorf("the response is pinned again: %+v", again.Examples)
	}
	if !slices.ContainsFunc(again.Kept, func(e MockExample) bool {
		return e.Request == first.Request && e.Status == first.Status && e.Name == "mine"
	}) {
		t.Errorf("the plan does not say it keeps the example: %+v", again.Kept)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(first.File))); err == nil {
		t.Errorf("%s was written beside the example that was there", first.File)
	}
}

func TestSpecsMock_Given_a_description_with_an_operation_that_has_no_request_Then_it_is_listed_and_nothing_is_pinned_for_it(t *testing.T) {
	w, c := syncedCollection(t)
	root := rootOf(t, w, c)
	var victim string
	for _, col := range w.Collections().List() {
		if col.Manifest.ID == c {
			victim = col.Requests[0].Path
			if err := os.Remove(col.Requests[0].File); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := w.Reload(Change{Root: root, File: root, Op: ChangeRescan}); err != nil {
		t.Fatal(err)
	}

	plan, err := w.Specs().Mock(c, keptName)

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(plan.NoRequest, victim) {
		t.Fatalf("%s is not listed in %v", victim, plan.NoRequest)
	}
	for _, ex := range plan.Examples {
		if ex.Request == victim {
			t.Errorf("an example was planned for a request that is gone: %+v", ex)
		}
	}
}

func TestSpecsApplyMock_Given_the_plan_applied_Then_the_replayer_answers_the_described_calls_with_the_described_shape(t *testing.T) {
	// Before: n/a. The replayer served what a person had pinned or recorded, and an imported description pinned nothing.
	w, c := syncedCollection(t)
	plan, err := w.Specs().Mock(c, keptName)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Specs().ApplyMock(plan); err != nil {
		t.Fatal(err)
	}
	s := serveOnFreePorts(t, w, func(o *ServeOptions) { o.NoTriggers = true })

	status, header, body := call(t, "GET", "http://"+s.ReplayAddr()+"/v1/pets", "", "")

	var pets []map[string]any
	if status != 200 || !strings.Contains(header.Get("Content-Type"), "json") || json.Unmarshal([]byte(body), &pets) != nil || len(pets) != 1 {
		t.Fatalf("GET /v1/pets: %d %v %s", status, header, body)
	}
	if _, ok := pets[0]["id"]; !ok {
		t.Errorf("the example pet has no id: %v", pets[0])
	}
}
