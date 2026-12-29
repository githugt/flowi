// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
	"github.com/githugt/flowi/lib/store"
)

// SpecMock is what Specs.Mock plans: the pinned examples that make a kept description answerable by the replayer
// (flowi serve), before any back end exists.
type SpecMock struct {
	Name       string
	Collection model.ID
	// Examples are the files that would be written, in request and status order.
	Examples []MockExample
	// Kept are examples that are already there and stay as they are: a hand-written one is never replaced.
	Kept []MockExample
	// NoRequest are the operations the description has that no request of the collection stands for, so nothing is pinned
	// for them; import or sync the description first.
	NoRequest []string

	files []store.FileChange
}

// MockExample is one pinned example.
type MockExample struct {
	Request string // the request's path
	Name    string // the example's name: the status, and the version when the request has several
	Status  int
	File    string // relative to the collection's folder, slash-separated
}

// Mock plans a pinned example for each documented response of each operation of a kept description: the example the
// description gives for it, else one made from its schema. An empty name is the only description the collection keeps.
// Nothing is written; ApplyMock writes the plan. An example that already exists is never replaced.
func (fa Specs) Mock(collection model.ID, name string) (SpecMock, error) {
	w := fa.w

	root, err := w.collectionRoot(collection)
	if err != nil {
		return SpecMock{}, err
	}
	kept, err := keptForImpact(root, name)
	if err != nil {
		return SpecMock{}, err
	}
	m, err := w.keptMatch(collection, kept.Name)
	if err != nil {
		return SpecMock{}, err
	}
	data, err := m.overlaid(m.editActions())
	if err != nil {
		return SpecMock{}, err
	}
	res, diags := openapi.Import(data, openapi.Options{NewID: func() model.ID { return "" }, Files: kept.refFiles(), Examples: true})
	if diags.HasErrors() {
		return SpecMock{}, diags.Err()
	}
	c, _ := w.collection(collection)
	out := SpecMock{Name: kept.Name, Collection: collection}
	have := map[string]bool{}
	for _, r := range res.Requests {
		if _, ok := collectionRequest(c, r); ok {
			have[r.Path] = true
		}
	}
	for _, r := range res.Requests {
		if !have[r.Path] {
			out.NoRequest = append(out.NoRequest, r.Path)
		}
	}
	for _, ex := range res.Examples {
		if !have[ex.RequestPath] || !names.Valid(ex.Name) {
			continue
		}
		rel := "requests/" + ex.RequestPath + ".examples/" + ex.Name + ".json"
		item := MockExample{Request: ex.RequestPath, Name: ex.Name, Status: ex.Status, File: rel}
		file := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(file); err == nil {
			out.Kept = append(out.Kept, item)
			continue
		}
		body, err := json.MarshalIndent(ex, "", "  ")
		if err != nil {
			return SpecMock{}, fmt.Errorf("encoding the example %s of %s: %w", ex.Name, ex.RequestPath, err)
		}
		out.Examples = append(out.Examples, item)
		out.files = append(out.files, store.FileChange{File: file, New: append(body, '\n')})
	}
	slices.Sort(out.NoRequest)
	return out, nil
}

// collectionRequest is the request of the collection that a request read from the description stands for: the one at
// the same path.
func collectionRequest(c model.Collection, r model.Request) (model.Request, bool) {
	i := slices.IndexFunc(c.Requests, func(x model.Request) bool { return x.Path == r.Path })
	if i < 0 {
		return model.Request{}, false
	}
	return c.Requests[i], true
}

// ApplyMock writes the examples of a plan from Mock. Files that appeared since are left as they are.
func (fa Specs) ApplyMock(m SpecMock) error {
	var changes []store.FileChange
	for _, f := range m.files {
		if _, err := os.Stat(f.File); err == nil {
			continue
		}
		changes = append(changes, f)
	}
	if len(changes) == 0 {
		return nil
	}
	if err := store.Apply(changes); err != nil {
		return fmt.Errorf("pinning examples: %w", err)
	}
	return nil
}
