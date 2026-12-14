// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestSetCollectionVariables_should_write_them_to_the_manifest_and_read_them_back(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)

	// Act
	err := w.Collections().SetVariables(target.Collection, []model.KeyValue{{Key: "region", Value: "eu"}, {Key: "api_base", Value: "https://api.example.com"}}, SaveOptions{DropComments: true})
	got, readErr := w.Collections().Variables(target.Collection)

	// Assert
	if err != nil || readErr != nil || len(got) != 2 || got[0].Key != "region" || got[1].Value != "https://api.example.com" {
		t.Fatalf("got %+v, err %v / %v", got, err, readErr)
	}
}

func TestSetCollectionVariables_should_refuse_a_name_that_cannot_be_read_in_a_template_and_a_repeat(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	bad := [][]model.KeyValue{
		{{Key: "with space", Value: "x"}},
		{{Key: "1st", Value: "x"}},
		{{Key: "a.b", Value: "x"}},
		{{Key: "", Value: "x"}},
		{{Key: "dup", Value: "1"}, {Key: "dup", Value: "2"}},
	}
	for _, vars := range bad {
		if err := w.Collections().SetVariables(target.Collection, vars, SaveOptions{DropComments: true}); err == nil {
			t.Errorf("%v was accepted", vars)
		}
	}
}

func TestSetCollectionDetails_should_write_the_name_and_description_and_refuse_an_empty_name(t *testing.T) {
	// Before: the name and the description of a collection needed a hand edit of flowi.yaml.
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)

	err := w.Collections().SetDetails(target.Collection, "  Pet store v2 ", "What the shop calls.\n", SaveOptions{DropComments: true})
	empty := w.Collections().SetDetails(target.Collection, "   ", "x", SaveOptions{DropComments: true})
	twoLines := w.Collections().SetDetails(target.Collection, "a\nb", "x", SaveOptions{DropComments: true})

	var c model.Collection
	for _, got := range w.Collections().List() {
		if got.Manifest.ID == target.Collection {
			c = got
		}
	}
	if err != nil || c.Manifest.Name != "Pet store v2" || c.Manifest.Description != "What the shop calls." || empty == nil || twoLines == nil {
		t.Fatalf("err %v, name %q, description %q, empty %v, two lines %v", err, c.Manifest.Name, c.Manifest.Description, empty, twoLines)
	}
}

// Before: each save encoded the manifest from a snapshot taken before the write, so concurrent saves of different
// parts of flowi.yaml (variables, details) overwrote one another.
func TestCollectionSaves_Given_concurrent_saves_of_variables_and_details_Then_neither_is_lost(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	id := target.Collection
	opts := SaveOptions{DropComments: true}
	var wg sync.WaitGroup
	errs := make(chan error, 40)

	for i := range 20 {
		wg.Go(func() { errs <- w.Collections().SetVariables(id, []model.KeyValue{{Key: "region", Value: "eu"}}, opts) })
		wg.Go(func() { errs <- w.Collections().SetDetails(id, fmt.Sprintf("Name %d", i), "described", opts) })
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	vars, _ := w.Collections().Variables(id)
	var desc string
	for _, c := range w.Collections().List() {
		if c.Manifest.ID == id {
			desc = c.Manifest.Description
		}
	}
	if len(vars) != 1 || desc != "described" {
		t.Fatalf("vars %+v description %q: a save dropped the other's change", vars, desc)
	}
}
