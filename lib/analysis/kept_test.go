// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func keptCollection(id model.ID, requests ...model.Request) model.Collection {
	return model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: id}}, Requests: requests}
}

func keepingRequest(id model.ID, path string, rows ...model.Extraction) model.Request {
	return model.Request{Meta: model.Meta{ID: id}, Path: path, Versions: []model.RequestVersion{{Label: "1", Extract: rows}}}
}

func keptNamed(list []Kept) []string {
	var out []string
	for _, k := range list {
		out = append(out, k.Scope+":"+k.Name)
	}
	return out
}

// Before: nothing said that another request keeps a name, so {{example_id}} in a request that reads what "Create
// Example" extracted was reported as set nowhere.
func TestKeptNames_Given_extracts_that_keep_Then_each_request_sees_those_it_can_read(t *testing.T) {
	create := keepingRequest("create", "create.yaml",
		model.Extraction{Name: "example_id", Keep: model.KeepCollection},
		model.Extraction{Name: "etag", Keep: model.KeepRequest},
		model.Extraction{Name: "everywhere", Keep: model.KeepGlobal},
		model.Extraction{Name: "local_only"},
	)
	cs := []model.Collection{keptCollection("c1", create, keepingRequest("get", "get.yaml")), keptCollection("c2", keepingRequest("other", "o.yaml"))}

	forGet := keptNamed(KeptNames(cs, "c1", "get"))
	forCreate := keptNamed(KeptNames(cs, "c1", "create"))
	forOther := keptNamed(KeptNames(cs, "c2", "other"))

	if want := []string{"collection:example_id", "global:everywhere"}; !slices.Equal(forGet, want) {
		t.Errorf("get: %v, want %v", forGet, want)
	}
	if want := []string{"request:etag", "collection:example_id", "global:everywhere"}; !slices.Equal(forCreate, want) {
		t.Errorf("create: %v, want %v", forCreate, want)
	}
	if want := []string{"global:everywhere"}; !slices.Equal(forOther, want) {
		t.Errorf("another collection: %v, want %v", forOther, want)
	}
}

func TestFilled_has_Given_a_kept_name_Then_bare_and_vars_reads_are_filled_but_with_reads_are_not(t *testing.T) {
	f := filled{with: map[string]bool{}, vars: map[string]bool{}, env: map[string]bool{}, defaults: map[string]bool{}, kept: map[string]bool{"example_id": true}}

	bare := f.has(need{name: "example_id", expr: "example_id"})
	viaVars := f.has(need{name: "example_id", expr: "vars.example_id", root: "vars"})
	viaWith := f.has(need{name: "example_id", expr: "with.example_id", root: "with"})

	if !bare || !viaVars || viaWith {
		t.Fatalf("bare %v, vars. %v, with. %v", bare, viaVars, viaWith)
	}
}

func TestIndexKeptNames_should_give_what_KeptNames_gives_for_every_request(t *testing.T) {
	// Before: the analysis called KeptNames for each request node, and each call walked the whole workspace; the
	// index now scans the workspace once per collection, and this keeps the two answers the same.
	a := keptCollection("A",
		keepingRequest("r1", "one", model.Extraction{Name: "own1", Keep: model.KeepRequest}, model.Extraction{Name: "shared", Keep: model.KeepCollection}),
		keepingRequest("r2", "two", model.Extraction{Name: "own2", Keep: model.KeepRequest}, model.Extraction{Name: "everywhere", Keep: model.KeepGlobal}))
	a.Flows = []model.Flow{{Path: "f", File: "f.arazzo.yaml", Nodes: []model.Node{{ID: "s", Type: "set", Values: []model.SetValue{{Name: "fromflow", Keep: model.KeepCollection}, {Name: "gflow", Keep: model.KeepGlobal}}}}}}
	b := keptCollection("B", keepingRequest("r3", "three", model.Extraction{Name: "other", Keep: model.KeepCollection}, model.Extraction{Name: "bglobal", Keep: model.KeepGlobal}))
	cs := []model.Collection{a, b}
	ix := newIndex(cs)

	for _, c := range cs {
		for _, r := range c.Requests {
			want := KeptNames(cs, c.Manifest.ID, r.ID)
			got := ix.keptNames(c.Manifest.ID, r.ID)
			if !slices.Equal(got, want) {
				t.Errorf("%s/%s:\n got %v\nwant %v", c.Manifest.ID, r.ID, got, want)
			}
		}
	}
	if len(KeptNames(cs, "A", "r1")) == 0 {
		t.Fatal("the fixture keeps nothing, so the comparison proves nothing")
	}
}
