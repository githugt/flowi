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
