// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/specoverlay"
	"github.com/githugt/flowi/lib/store"
)

// ExportItem is an API description a collection can hand to someone outside Flowi.
type ExportItem struct {
	ID    string // what ExportDescription takes
	Label string // in words, for a list
	File  string // the file name to suggest
}

// The ids of the descriptions Flowi makes itself; a kept one is "kept:<name>", a .proto file "proto:<path below
// protos/>".
const (
	ExportGenerated      = "generated"
	ExportGeneratedAsync = "generated-async"
	// ExportGraphQL is the GraphQL operations of the collection's requests, written when asked and not kept on disk.
	ExportGraphQL     = "graphql-operations"
	exportKeptPrefix  = "kept:"
	exportProtoPrefix = "proto:"
)

// ErrNoExport is returned for an id ExportItems does not list.
var ErrNoExport = errors.New("this collection has no such description to export")

// ExportItems lists what a collection can export: its requests as Flowi sends them (the generated OpenAPI
// description, one operation per request, and the AsyncAPI one when it has message requests), the GraphQL operations
// of its GraphQL requests, each OpenAPI, AsyncAPI or OpenRPC description it kept at import as it stands now, with its
// overlays and Flowi's own edits laid over it, and each .proto file as it is. Nothing is written.
//
// Before: a .proto file was listed as a document but could not be saved, and the GraphQL operations could not be
// handed on at all.
func (w *Workspace) ExportItems(collection model.ID) ([]ExportItem, error) {
	root, err := w.collectionRoot(collection)
	if err != nil {
		return nil, err
	}
	var out []ExportItem
	if exists(filepath.Join(root, filepath.FromSlash(store.GeneratedDescription))) {
		out = append(out, ExportItem{ID: ExportGenerated, Label: "The requests as Flowi sends them (OpenAPI)", File: "requests.openapi.yaml"})
	}
	if exists(filepath.Join(root, filepath.FromSlash(store.GeneratedAsyncDescription))) {
		out = append(out, ExportItem{ID: ExportGeneratedAsync, Label: "The message requests as Flowi sends them (AsyncAPI)", File: "requests.asyncapi.yaml"})
	}
	if c, ok := w.loadedCollection(collection); ok && len(graphqlOperations(c)) > 0 {
		out = append(out, ExportItem{ID: ExportGraphQL, Label: "The GraphQL operations of the requests", File: "operations.graphql"})
	}
	for _, l := range lintables(root) {
		if l.proto {
			out = append(out, ExportItem{ID: exportProtoPrefix + l.name, Label: l.name + " as it is", File: filepath.Base(l.file)})
			continue
		}
		out = append(out, ExportItem{ID: exportKeptPrefix + filepath.Base(l.file), Label: l.name + " as it stands, with its overlays applied", File: filepath.Base(l.file)})
	}
	return out, nil
}

// graphqlOperation is the document one GraphQL request sends, with the path of the request it is in.
type graphqlOperation struct{ request, query string }

// graphqlOperations are the GraphQL documents of the collection's requests (the default version of each), in request
// order. A request that is not GraphQL, or has an empty document, has none.
func graphqlOperations(c model.Collection) []graphqlOperation {
	var out []graphqlOperation
	for _, r := range c.Requests {
		if len(r.Versions) == 0 {
			continue
		}
		v := r.Versions[0]
		for _, candidate := range r.Versions {
			if candidate.Label == r.Default {
				v = candidate
			}
		}
		if g := v.Body.GraphQL; g != nil && strings.TrimSpace(g.Query) != "" {
			out = append(out, graphqlOperation{request: r.Path, query: strings.TrimSpace(g.Query)})
		}
	}
	return out
}

// graphqlOperationsText writes the operations one after another, each under a comment naming its request. Values never
// appear (a document holds none: they travel as variables). It is a list of documents for tools that take operations
// as files, and not one executable document: two requests may name their operation alike.
func graphqlOperationsText(c model.Collection) []byte {
	var b strings.Builder
	b.WriteString("# The GraphQL operations of " + c.Manifest.Name + ", one after another, each under the request it is sent by.\n")
	for _, o := range graphqlOperations(c) {
		b.WriteString("\n# " + o.request + "\n" + o.query + "\n")
	}
	return []byte(b.String())
}

func exists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// ExportDescription returns the text of one item of ExportItems: the generated description as it is on disk (it is
// rewritten after every change to a request, a flow or a learned schema), or a kept description with its overlays
// applied. A kept description whose overlays do not apply cannot be exported, and the error says so.
func (w *Workspace) ExportDescription(collection model.ID, id string) ([]byte, error) {
	root, err := w.collectionRoot(collection)
	if err != nil {
		return nil, err
	}
	switch {
	case id == ExportGenerated:
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(store.GeneratedDescription)))
	case id == ExportGeneratedAsync:
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(store.GeneratedAsyncDescription)))
	case id == ExportGraphQL:
		if c, ok := w.loadedCollection(collection); ok && len(graphqlOperations(c)) > 0 {
			return graphqlOperationsText(c), nil
		}
	case strings.HasPrefix(id, exportProtoPrefix):
		// Compared with the files the collection keeps, never joined from the id.
		name := strings.TrimPrefix(id, exportProtoPrefix)
		for _, l := range lintables(root) {
			if l.proto && l.name == name {
				return os.ReadFile(l.file)
			}
		}
	case strings.HasPrefix(id, exportKeptPrefix):
		base := strings.TrimPrefix(id, exportKeptPrefix)
		for _, l := range lintables(root) {
			if l.proto || filepath.Base(l.file) != base {
				continue
			}
			data, overlays, err := l.read()
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", l.name, err)
			}
			out, diags := specoverlay.Apply(data, overlays)
			if diags.HasErrors() {
				return nil, diags.Err()
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNoExport, id)
}
