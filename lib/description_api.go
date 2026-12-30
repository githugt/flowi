// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/githugt/flowi/lib/asyncapi"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
	"github.com/githugt/flowi/lib/specoverlay"
	"github.com/githugt/flowi/lib/store"
)

// ErrNoDescription is returned for a file that is not one of the descriptions the collection kept.
var ErrNoDescription = errors.New("the collection keeps no description with that file")

// DescriptionRequests says, for each kept OpenAPI or AsyncAPI description, how many of the collection's requests look
// like they come from it: the requests whose path is one the description imports to, in any folder, overlays and
// Flowi's own edits applied (see countMade). The keys are the files relative to the collection
// ("descriptions/pets.openapi.yaml"). A description that cannot be read or whose requests are not worked out (OpenRPC,
// Swagger 2) has no entry, so the page does not claim a count it does not know. A count of 0 means no request has such
// a path: they were deleted, or renamed, which is not recognised, so it is a hint and not proof.
func (fa Collections) DescriptionRequests(collection model.ID) (map[string]int, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return nil, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	out := map[string]int{}
	for _, l := range lintables(c.Root) {
		if l.proto {
			continue
		}
		paths, ok := importedPaths(l)
		if !ok {
			continue
		}
		rel, err := filepath.Rel(c.Root, l.file)
		if err != nil {
			continue
		}
		out[filepath.ToSlash(rel)] = countMade(paths, c.Requests)
	}
	return out, nil
}

// countMade is how many of the requests have a path the description imports to. An import may have put its requests
// in a folder ("Messaging/kafkaSendInbox" for the path "kafkaSendInbox"), and the description does not remember
// which, so a request matches when its path, or the end of it after any folder, is one of the paths.
//
// Before: only an exact path matched, so a description imported into a folder looked as if none of its requests
// were left.
func countMade(paths []string, requests []model.Request) int {
	made := make(map[string]bool, len(paths))
	for _, p := range paths {
		made[p] = true
	}
	n := 0
	for _, r := range requests {
		for rest := r.Path; ; {
			if made[rest] {
				n++
				break
			}
			_, after, found := strings.Cut(rest, "/")
			if !found {
				break
			}
			rest = after
		}
	}
	return n
}

// importedPaths are the request paths a kept description imports to, ok false when that is not known for it.
func importedPaths(l lintable) ([]string, bool) {
	data, overlays, err := l.read()
	if err != nil {
		return nil, false
	}
	applied, diags := specoverlay.Apply(data, overlays)
	if diags.HasErrors() {
		return nil, false
	}
	base := filepath.Base(l.file)
	switch {
	case strings.Contains(base, ".openapi."):
		ops, err := openapi.OperationsOf(applied)
		if err != nil {
			return nil, false
		}
		out := make([]string, len(ops))
		for i, o := range ops {
			out[i] = o.RequestPath
		}
		return out, true
	case strings.Contains(base, ".asyncapi."):
		r, diags := asyncapi.Import(applied, asyncapi.Options{NewID: func() model.ID { return "" }})
		if diags.HasErrors() {
			return nil, false
		}
		out := make([]string, len(r.Requests))
		for i, req := range r.Requests {
			out[i] = req.Path
		}
		return out, true
	}
	return nil, false
}

// RemoveDescription deletes a kept description, given as its file relative to the collection
// ("descriptions/pets.openapi.yaml"), with what belongs to it: its overlays, the overlay Flowi saves its edits to and
// the files kept beside it. Nothing goes to the trash, so the caller confirms first. The requests it made stay as they
// are; they only lose the description they could be updated from. A file that is not a kept description is
// ErrNoDescription: the path is only compared with the ones the collection keeps, never joined.
func (fa Collections) RemoveDescription(collection model.ID, rel string) error {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	for _, l := range lintables(c.Root) {
		if l.proto {
			continue
		}
		if got, err := filepath.Rel(c.Root, l.file); err != nil || filepath.ToSlash(got) != rel {
			continue
		}
		return w.removeDescription(c, l)
	}
	return fmt.Errorf("%w: %s", ErrNoDescription, rel)
}

func (w *Workspace) removeDescription(c model.Collection, l lintable) error {
	files := append([]string{l.file, l.edits}, l.overlays...)
	for _, f := range files {
		if f == "" {
			continue
		}
		if err := rootpath.Removable(f); err != nil {
			return err
		}
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing %s: %w", f, err)
		}
	}
	dir := filepath.Join(filepath.Dir(l.file), l.name+".files")
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		if err := rootpath.Removable(dir); err != nil {
			return err
		}
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("removing %s: %w", dir, err)
		}
	}
	_, err := w.Reload(Change{Root: c.Root, File: c.Root, Op: store.ChangeRescan})
	return err
}
