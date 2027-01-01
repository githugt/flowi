// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// siteNotebooks is the notebooks backend that can also make a site: one page for each kind that is asked for.
type siteNotebooks struct {
	*memoryNotebooks
	asked flowi.DocsOptions
}

func (s *siteNotebooks) DocsSite(_ model.ID, o flowi.DocsOptions) (flowi.DocSite, error) {
	s.asked = o
	site := flowi.DocSite{Collection: "Shop", Files: []flowi.DocFile{{Path: "index.html", Data: []byte("<h1>Shop</h1>")}}}
	if o.Requests {
		site.Files = append(site.Files, flowi.DocFile{Path: "requests/auth/login.html", Data: []byte("login (redacted)")})
	}
	if o.Flows {
		site.Files = append(site.Files, flowi.DocFile{Path: "flows/checkout.html", Data: []byte("checkout")})
	}
	if o.Notebooks {
		site.Files = append(site.Files, flowi.DocFile{Path: "notebooks/sign-in.html", Data: []byte("sign in")})
	}
	return site, nil
}

// docsFixture is an app over one collection whose folder is root.
func docsFixture(t *testing.T, root string) (*bridge.App, *siteNotebooks, string) {
	t.Helper()
	col := vmtest.SampleCollection()
	col.Root = root
	site := &siteNotebooks{memoryNotebooks: &memoryNotebooks{}}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{col}}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithNotebooks(site))
	app.Start(t.Context())
	return app, site, string(col.Manifest.ID)
}

func allDocs() bridge.DocsChoiceForm {
	return bridge.DocsChoiceForm{Requests: true, Flows: true, Notebooks: true}
}

func TestDocsService_Ask_Given_a_collection_Then_it_says_how_much_of_each_kind_there_is_and_offers_a_folder(t *testing.T) {
	// Before: n/a. A collection could not be published from the window.
	app, _, id := docsFixture(t, t.TempDir())

	v, err := app.Docs().Ask(id)

	if err != nil {
		t.Fatal(err)
	}
	col := vmtest.SampleCollection()
	if v.Requests != len(col.Requests) || v.Flows != len(col.Flows) || v.Notebooks != 1 || v.Folder != "docs-site" || v.Name != col.Manifest.Name {
		t.Errorf("ask %+v", v)
	}
}

func TestDocsService_Preview_Given_only_notebooks_Then_the_library_is_asked_for_those_and_nothing_is_written(t *testing.T) {
	// Before: The library could only make the whole collection, so a site of the notebooks alone had links to pages it did not have.
	root := t.TempDir()
	app, site, id := docsFixture(t, root)

	v, err := app.Docs().Preview(id, bridge.DocsChoiceForm{Notebooks: true}, "")

	if err != nil || v.Problem != "" {
		t.Fatalf("preview %+v err %v", v, err)
	}
	if !site.asked.Notebooks || site.asked.Requests || site.asked.Flows {
		t.Errorf("asked for %+v", site.asked)
	}
	if v.Listing.Total != 2 || v.Folder != filepath.Join(root, "docs-site") {
		t.Errorf("listing %+v folder %q", v.Listing, v.Folder)
	}
	if _, err := os.Stat(filepath.Join(root, "docs-site")); err == nil {
		t.Error("a preview made the folder")
	}
}

func TestDocsService_Preview_Given_nothing_ticked_Then_it_says_to_choose_something(t *testing.T) {
	// Before: n/a. A site of nothing would have been written as an index and nothing else.
	app, site, id := docsFixture(t, t.TempDir())

	v, err := app.Docs().Preview(id, bridge.DocsChoiceForm{}, "")

	if err != nil || v.Problem == "" || v.Listing.Total != 0 || v.Listing.Groups == nil {
		t.Errorf("preview %+v err %v", v, err)
	}
	if site.asked != (flowi.DocsOptions{}) {
		t.Errorf("the library was asked for %+v", site.asked)
	}
}

func TestDocsService_Publish_Given_a_folder_in_the_collection_Then_every_page_is_written_as_the_library_made_it(t *testing.T) {
	// Before: n/a. The site could be written only by the command line.
	root := t.TempDir()
	app, _, id := docsFixture(t, root)

	v, err := app.Docs().Publish(id, allDocs(), "")

	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "docs-site")
	if v.Files != 4 || v.Folder != dir || !strings.Contains(v.Message, "4 files written to "+dir) {
		t.Errorf("published %+v", v)
	}
	got, err := os.ReadFile(filepath.Join(dir, "requests", "auth", "login.html"))
	if err != nil || string(got) != "login (redacted)" {
		t.Errorf("page %q err %v", got, err)
	}
}

func TestDocsService_Preview_Given_a_site_published_before_Then_its_pages_are_marked_as_replaced(t *testing.T) {
	// Before: n/a. Publishing again replaced pages without saying so.
	root := t.TempDir()
	app, _, id := docsFixture(t, root)
	if _, err := app.Docs().Publish(id, bridge.DocsChoiceForm{Notebooks: true}, "site"); err != nil {
		t.Fatal(err)
	}

	v, err := app.Docs().Preview(id, allDocs(), "site")

	if err != nil || v.Problem != "" {
		t.Fatalf("preview %+v err %v", v, err)
	}
	if v.Listing.Total != 4 || v.Listing.Replaces != 2 {
		t.Errorf("listing %+v", v.Listing)
	}
}

func TestDocsService_Publish_Given_a_folder_outside_the_collection_that_holds_other_files_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	// Before: n/a. The pages of a site would have been mixed into whatever folder was typed.
	elsewhere := t.TempDir()
	keep := filepath.Join(elsewhere, "notes.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	app, _, id := docsFixture(t, t.TempDir())

	prev, errPrev := app.Docs().Preview(id, allDocs(), elsewhere)
	_, err := app.Docs().Publish(id, allDocs(), elsewhere)

	if errPrev != nil || !strings.Contains(prev.Problem, "outside the collection and not empty") {
		t.Errorf("preview %+v err %v", prev, errPrev)
	}
	if err == nil || !strings.Contains(err.Error(), "outside the collection and not empty") {
		t.Errorf("publish err %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(elsewhere, "index.html")); statErr == nil {
		t.Error("a page was written to the refused folder")
	}
}

func TestDocsService_Publish_Given_an_empty_folder_outside_the_collection_Then_it_is_written(t *testing.T) {
	// Before: n/a. The folder had to be inside the collection.
	elsewhere := filepath.Join(t.TempDir(), "public")
	app, _, id := docsFixture(t, t.TempDir())

	v, err := app.Docs().Publish(id, allDocs(), elsewhere)

	if err != nil || v.Files != 4 {
		t.Fatalf("published %+v err %v", v, err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "index.html")); err != nil {
		t.Error(err)
	}
}

func TestDocsService_Reveal_Given_no_publish_or_no_file_manager_Then_it_says_so_and_shows_only_what_was_written(t *testing.T) {
	// Before: n/a. After a publish the folder had to be found by hand.
	root := t.TempDir()
	app, _, id := docsFixture(t, root)
	var shown []string
	app.SetPickers(bridge.Pickers{Reveal: func(folder string) error { shown = append(shown, folder); return nil }})

	before := app.Docs().Reveal()
	v, errPub := app.Docs().Publish(id, allDocs(), "")
	after := app.Docs().Reveal()

	if before == nil || len(shown) != 1 || shown[0] != v.Folder || after != nil || errPub != nil || !v.CanReveal {
		t.Errorf("before %v shown %v after %v published %+v", before, shown, after, v)
	}
}
