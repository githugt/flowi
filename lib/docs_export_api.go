// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/docsite"
	"github.com/githugt/flowi/lib/internal/notebook"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// DocSite is a collection written as a documentation site: pages of HTML with the style inline, no script and nothing
// to fetch, that can be put on any file server. See package docsite for what goes into a page and what never does.
type DocSite struct {
	Collection string
	// Files are the pages by path, slash-separated and relative to the folder the site is written to, in path order.
	Files []DocFile
}

// DocFile is one page of a DocSite.
type DocFile struct {
	Path string
	Data []byte
}

// DocsOptions says what a documentation site holds. A site with a kind left out has no page for it and no link to it
// on the index.
type DocsOptions struct {
	Requests, Flows, Notebooks bool
}

// AllDocs is the options of a site that holds everything a collection has: what Docs makes.
func AllDocs() DocsOptions { return DocsOptions{Requests: true, Flows: true, Notebooks: true} }

// Docs makes the documentation site of a collection: an index, a page for each request and flow, and one for each
// notebook (as it is saved, with the results it has). It reads the collection and writes nothing; WriteTo puts it in a
// folder.
func (fa Exports) Docs(collection model.ID) (DocSite, error) {
	return fa.DocsOf(collection, AllDocs())
}

// DocsOf is Docs for the kinds of page o names: a site of the notebooks only, say, has no request pages and an index
// that lists no requests. Nothing a page says is let through that Docs would not: the redaction is the same.
func (fa Exports) DocsOf(collection model.ID, o DocsOptions) (DocSite, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return DocSite{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	if !o.Requests {
		c.Requests = nil
	}
	if !o.Flows {
		c.Flows = nil
	}
	in := docsite.Input{Collection: c, Examples: map[string]map[string]any{}, Notebooks: map[string]string{}, Style: docStyle}
	for _, r := range c.Requests {
		if ex := readPinnedExamples(r.File); len(ex) > 0 {
			in.Examples[r.Path] = ex
		}
	}
	var list []NotebookInfo
	if o.Notebooks {
		var err error
		if list, err = w.Notebooks().List(collection); err != nil {
			return DocSite{}, err
		}
	}
	for _, n := range list {
		page, err := w.Notebooks().Read(collection, n.Name)
		if err != nil {
			continue // one that cannot be read is left out, not a reason to write no site
		}
		in.Notebooks[n.Name] = notebook.Parse(page.Text).Display()
	}
	pages := docsite.Build(in)
	site := DocSite{Collection: c.Manifest.Name}
	for p, html := range pages {
		site.Files = append(site.Files, DocFile{Path: p, Data: []byte(html)})
	}
	sort.Slice(site.Files, func(i, j int) bool { return site.Files[i].Path < site.Files[j].Path })
	return site, nil
}

// readPinnedExamples reads the examples pinned next to a request file: <request>.examples/<name>.json.
func readPinnedExamples(requestFile string) map[string]any {
	dir := strings.TrimSuffix(requestFile, ".req.yaml") + ".examples"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := map[string]any{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var v any
		if json.Unmarshal(data, &v) == nil {
			out[name] = v
		}
	}
	return out
}

// ErrDocsPath is returned by WriteTo for a page whose path would leave the folder.
var ErrDocsPath = errors.New("a page of the site would be written outside its folder")

// WriteTo writes the pages under dir, making the folders. It overwrites a page of the same path and leaves every other
// file in dir alone. A path that would leave dir is ErrDocsPath and nothing is written.
func (s DocSite) WriteTo(dir string) error {
	for _, f := range s.Files {
		if !filepath.IsLocal(filepath.FromSlash(f.Path)) {
			return fmt.Errorf("%q: %w", f.Path, ErrDocsPath)
		}
	}
	changes := make([]store.FileChange, 0, len(s.Files))
	for _, f := range s.Files {
		changes = append(changes, store.FileChange{File: filepath.Join(dir, filepath.FromSlash(f.Path)), New: f.Data})
	}
	if err := store.Apply(changes); err != nil {
		return fmt.Errorf("writing the site: %w", err)
	}
	return nil
}
