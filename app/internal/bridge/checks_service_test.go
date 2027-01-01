// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
)

func TestChecksService_Coverage_Given_imported_operations_When_measured_Then_each_has_its_path_and_the_tags_are_counted(t *testing.T) {
	// Before: an operation was its file's path alone, and there was one total for the whole description.
	_, _, _, app, b := openLoginOptions(t)
	c := b.Cols[0]
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.Path == "auth/login" })
	login := c.Requests[i]
	b.Check.Coverage = analysis.Coverage{Operations: []analysis.OperationCoverage{
		{Collection: c.Manifest.Name, Request: "auth/login", Version: login.Versions[0].Label, Used: []string{"smoke"}},
		{Collection: c.Manifest.Name, Request: "auth/logout", Version: "1"},
	}}

	got, err := app.Checks().Coverage(string(c.Manifest.ID))

	if err != nil {
		t.Fatal(err)
	}
	first := got.Operations[0]
	if first.ID != string(login.ID) || first.Method != login.Versions[0].Method || !strings.HasPrefix(first.Path, "/") {
		t.Fatalf("operation %+v", first)
	}
	if !slices.Equal(got.Tags, []bridge.TagView{{Name: "auth", Used: 1, Total: 2}}) || got.Operations[1].ID != "" {
		t.Fatalf("tags %+v, second %+v", got.Tags, got.Operations[1])
	}
}

func TestChecksService_SpecChangeDropped_Given_a_description_dropped_on_the_window_Then_its_text_is_compared(t *testing.T) {
	// Before: only a file path or an address could be compared, and a dropped file has neither.
	_, _, _, app, b := openLoginOptions(t)
	b.Check.Impact.Spec = "api"

	got, err := app.Checks().SpecChangeDropped("c1", "api", "new.yaml", "openapi: 3.1.0")
	_, tooBig := app.Checks().SpecChangeDropped("c1", "api", "huge.yaml", strings.Repeat("x", 16<<20+1))

	if err != nil || got.Spec != "api" || got.Broken {
		t.Fatalf("got %+v, %v", got, err)
	}
	if tooBig == nil || !strings.Contains(tooBig.Error(), "16 MB") {
		t.Fatalf("too big: %v", tooBig)
	}
}
