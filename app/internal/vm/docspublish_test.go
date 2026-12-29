// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestDocsPlaceOf_Given_a_relative_folder_Then_it_is_inside_the_collection(t *testing.T) {
	// Before: n/a. There was no place to publish a site to.
	root := filepath.Join(t.TempDir(), "shop")

	p, err := vm.DocsPlaceOf(root, "")

	if err != nil || p.Dir != filepath.Join(root, "docs-site") || !p.Inside || p.Root {
		t.Errorf("place %+v err %v", p, err)
	}
}

func TestDocsPlaceOf_Given_a_path_that_leaves_the_collection_Then_it_is_outside(t *testing.T) {
	// Before: a path with .. was taken for a folder in the collection.
	base := t.TempDir()
	root := filepath.Join(base, "shop")

	up, errUp := vm.DocsPlaceOf(root, filepath.Join("..", "site"))
	abs, errAbs := vm.DocsPlaceOf(root, filepath.Join(base, "elsewhere"))
	sibling, errSib := vm.DocsPlaceOf(root, filepath.Join(base, "shop-docs"))

	for name, p := range map[string]vm.DocsPlace{"up": up, "abs": abs, "sibling named like the root": sibling} {
		if p.Inside {
			t.Errorf("%s: %+v is inside", name, p)
		}
	}
	if errUp != nil || errAbs != nil || errSib != nil || up.Dir != filepath.Join(base, "site") {
		t.Errorf("up %+v %v", up, errUp)
	}
}

func TestDocsPlaceOf_Given_the_collection_folder_itself_Then_it_is_the_root(t *testing.T) {
	// Before: n/a. The site could have been written among the requests.
	root := filepath.Join(t.TempDir(), "shop")

	p, err := vm.DocsPlaceOf(root, root+string(filepath.Separator))

	if err != nil || !p.Root || !p.Inside {
		t.Errorf("place %+v err %v", p, err)
	}
}

func TestDocsPlaceOf_Given_a_relative_folder_and_no_collection_folder_Then_it_says_to_type_the_whole_path(t *testing.T) {
	// Before: n/a. A relative path would have been written to the working directory.
	_, err := vm.DocsPlaceOf("", "site")

	if err == nil || !strings.Contains(err.Error(), "whole path") {
		t.Errorf("err %v", err)
	}
}

func TestDocsRefusal_Given_where_a_site_would_go_Then_only_a_surprising_place_is_refused(t *testing.T) {
	// Before: n/a. Any folder was taken.
	inside := vm.DocsPlace{Dir: "/c/docs-site", Inside: true}
	outside := vm.DocsPlace{Dir: "/elsewhere"}
	cases := []struct {
		name   string
		place  vm.DocsPlace
		target vm.DocsTarget
		refuse string
	}{
		{"a new folder in the collection", inside, vm.DocsTarget{}, ""},
		{"a folder in the collection with other files", inside, vm.DocsTarget{Exists: true, IsDir: true, Entries: 4}, ""},
		{"a new folder outside", outside, vm.DocsTarget{}, ""},
		{"an empty folder outside", outside, vm.DocsTarget{Exists: true, IsDir: true}, ""},
		{"a site written before, outside", outside, vm.DocsTarget{Exists: true, IsDir: true, Entries: 3, Has: map[string]bool{"index.html": true}}, ""},
		{"a folder outside with other files", outside, vm.DocsTarget{Exists: true, IsDir: true, Entries: 3}, "outside the collection and not empty"},
		{"a file", inside, vm.DocsTarget{Exists: true}, "a file, not a folder"},
		{"the collection's own folder", vm.DocsPlace{Dir: "/c", Inside: true, Root: true}, vm.DocsTarget{Exists: true, IsDir: true, Entries: 9}, "own folder"},
	}

	for _, c := range cases {
		got := vm.DocsRefusal(c.place, c.target)

		if (c.refuse == "") != (got == "") || !strings.Contains(got, c.refuse) {
			t.Errorf("%s: refusal %q, want one with %q", c.name, got, c.refuse)
		}
	}
}

func TestDocsList_Given_the_pages_of_a_site_Then_they_are_grouped_by_folder_with_the_top_first(t *testing.T) {
	// Before: n/a. The pages were a flat list.
	paths := []string{"requests/b.html", "index.html", "flows/f.html", "requests/a.html", "requests/auth/c.html"}

	l := vm.DocsList(paths, vm.DocsTarget{Has: map[string]bool{"requests/a.html": true}})

	var got []string
	for _, g := range l.Groups {
		got = append(got, fmt.Sprintf("%q %d %q", g.Name, g.Pages, g.Note))
	}
	want := []string{`"" 1 ""`, `"flows/" 1 "1 page"`, `"requests/" 3 "3 pages"`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("groups %v", got)
	}
	if top := l.Groups[0].Files[0]; top.Note != "collection overview" || l.Summary != "5 files, 1 of them replacing what is in the folder" {
		t.Errorf("top page %+v, summary %q", top, l.Summary)
	}
	if l.Total != 5 || l.Replaces != 1 || !l.Groups[2].Files[0].Replaces || l.Groups[2].Files[0].Path != "requests/a.html" {
		t.Errorf("listing %+v", l)
	}
}

func TestDocsList_Given_a_folder_of_many_pages_Then_the_list_names_some_and_counts_the_rest(t *testing.T) {
	// Before: n/a. A collection of a thousand requests would have made a thousand rows in the dialog.
	var paths []string
	for i := range vm.DocsFilesShown + 30 {
		paths = append(paths, fmt.Sprintf("requests/r%04d.html", i))
	}

	l := vm.DocsList(paths, vm.DocsTarget{})

	g := l.Groups[0]
	if len(g.Files) != vm.DocsFilesShown || g.More != 30 || g.Pages != vm.DocsFilesShown+30 || l.Total != len(paths) {
		t.Errorf("shown %d more %d pages %d total %d", len(g.Files), g.More, g.Pages, l.Total)
	}
}

func TestDocsList_Given_no_pages_Then_there_are_no_groups_and_not_nil(t *testing.T) {
	// Before: n/a. The list was null, which the screen could not loop over.
	l := vm.DocsList(nil, vm.DocsTarget{})

	if l.Groups == nil || len(l.Groups) != 0 || l.Total != 0 {
		t.Errorf("listing %+v", l)
	}
}
