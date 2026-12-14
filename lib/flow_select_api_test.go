// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// taggedFlows makes a collection with flows billing/refund (tag slow), billing/invoice, and signup (tag smoke).
func taggedFlows(t *testing.T) (*Workspace, model.ID) {
	t.Helper()
	w, c := petsCollection(t)
	for path, tags := range map[string][]string{"billing/refund": {"slow"}, "billing/invoice": nil, "signup": {"smoke"}} {
		ft, err := w.Flows().New(c, path)
		if err != nil {
			t.Fatal(err)
		}
		_, f, _ := w.flowFor(ft)
		f.Tags = tags
		if err := w.Flows().Save(ft, f, SaveOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	return w, c
}

func pathsOf(t *testing.T, w *Workspace, targets []FlowTarget) []string {
	t.Helper()
	var out []string
	for _, ft := range targets {
		_, f, err := w.flowFor(ft)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f.Path)
	}
	return out
}

func TestSelectFlows_should_narrow_by_folder_tags_and_skipped_tags(t *testing.T) {
	w, _ := taggedFlows(t)
	cases := []struct {
		name string
		sel  FlowSelection
		want string
	}{
		{"everything", FlowSelection{}, "billing/invoice billing/refund signup"},
		{"a folder", FlowSelection{Folder: "billing"}, "billing/invoice billing/refund"},
		{"a folder with a slash", FlowSelection{Folder: "billing/"}, "billing/invoice billing/refund"},
		{"either tag", FlowSelection{Tags: []string{"slow", "smoke"}}, "billing/refund signup"},
		{"skip a tag", FlowSelection{SkipTags: []string{"slow"}}, "billing/invoice signup"},
		{"a tag and a skipped one", FlowSelection{Tags: []string{"slow", "smoke"}, SkipTags: []string{"slow"}}, "signup"},
		{"folder and skip", FlowSelection{Folder: "billing", SkipTags: []string{"slow"}}, "billing/invoice"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := w.Flows().Select(tc.sel)

			if err != nil {
				t.Fatal(err)
			}
			if joined := joinSorted(pathsOf(t, w, got)); joined != tc.want {
				t.Errorf("got %s, want %s", joined, tc.want)
			}
		})
	}
}

func joinSorted(s []string) string { return strings.Join(slices.Sorted(slices.Values(s)), " ") }

func TestSelectFlows_Given_nothing_is_left_Then_it_fails_instead_of_passing_with_nothing_run(t *testing.T) {
	w, _ := taggedFlows(t)

	_, noTag := w.Flows().Select(FlowSelection{Tags: []string{"nightly"}})
	_, noneLeft := w.Flows().Select(FlowSelection{Tags: []string{"slow"}, SkipTags: []string{"slow"}})
	_, noFolder := w.Flows().Select(FlowSelection{Folder: "nowhere"})

	for name, err := range map[string]error{"no tag": noTag, "skipped all": noneLeft, "no folder": noFolder} {
		var list *diag.ListError
		if !errors.As(err, &list) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var list *diag.ListError
	if errors.As(noTag, &list) && list.List[0].Code != diag.CodeFlowTagEmpty {
		t.Errorf("a tag nothing carries is %s", list.List[0].Code)
	}
}

func TestIsFlowFolder_should_tell_a_folder_from_a_flow(t *testing.T) {
	w, _ := taggedFlows(t)

	if !w.Flows().IsFolder("billing", "") || !w.Flows().IsFolder("billing/", "") {
		t.Error("billing is a folder")
	}
	if w.Flows().IsFolder("signup", "") || w.Flows().IsFolder("billing/refund", "") || w.Flows().IsFolder("nowhere", "") || w.Flows().IsFolder("", "") {
		t.Error("a flow, or nothing, is not a folder")
	}
}
