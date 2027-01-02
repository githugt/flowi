// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/githugt/flowi/lib/arazzo"
	"github.com/githugt/flowi/lib/asyncapi"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/yamldoc"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
	"github.com/githugt/flowi/lib/specoverlay"
)

// planOpenAPI maps requests to requests/<path>.req.yaml, their response
// schemas to <request>.schemas/<version>-<status>.json and suggested
// flows to flows/<path>.arazzo.yaml.
func (w *Workspace) planOpenAPI(c model.Collection, src ImportSource) (map[string][]byte, []ImportSetUp, diag.List, error) {
	kept, hasKept := keptSpecNamed(c.Root, specBaseName(src))
	// The overlay Flowi saves request edits to always applies, after the
	// overlays the import names: it is part of the kept spec.
	overlays, err := withEdits(src.Overlays, kept, hasKept)
	if err != nil {
		return nil, nil, nil, err
	}
	data, overlayDiags := specoverlay.ApplyTo(src.Data, overlayTarget(src), overlays)
	if overlayDiags.HasErrors() {
		return nil, nil, nil, overlayDiags.Err()
	}
	r, diags := openapi.Import(data, openapi.Options{NewID: w.newID, Files: specFolder(src), Auth: true})
	if diags.HasErrors() {
		return nil, nil, nil, diags.Err()
	}
	diags = append(overlayDiags, diags...)
	intoOpenAPI(&r, src.Into)
	base := intoBase(previousImport(kept, hasKept), src.Into)
	ids := map[model.ID]model.ID{} // imported id → existing id it keeps
	files := map[string][]byte{}
	for _, req := range r.Requests {
		req, mergeDiags := mergeWithExisting(c, base, req)
		diags = append(diags, mergeDiags...)
		if err := w.planRequest(c, req, r.Schemas[req.Path], r.Responses[req.Path], ids, files, &diags); err != nil {
			return nil, nil, nil, err
		}
	}
	if err := w.planFlows(c, r.Flows, ids, files); err != nil {
		return nil, nil, nil, err
	}
	setUp, err := w.specSetUp(c, r, specBaseName(src), files)
	if err != nil {
		return nil, nil, nil, err
	}
	planSpecCopy(c, src, "openapi", files)
	planRefFiles(c, src, r.Files, files)
	return files, setUp, diags, nil
}

// specFolder is where the files an OpenAPI document refers to are read from:
// only a folder the caller named, never one guessed from the document's name,
// so a document fetched from a URL cannot pull local files into a collection.
func specFolder(src ImportSource) fs.FS {
	if src.RefDir == "" {
		return nil
	}
	if info, err := os.Stat(src.RefDir); err != nil || !info.IsDir() {
		return nil
	}
	return os.DirFS(src.RefDir)
}

// planRefFiles keeps the files the document's references were followed into
// beside the kept copy, in descriptions/<name>.files/, under the paths the
// document writes them with, so a later import of the kept copy finds them.
func planRefFiles(c model.Collection, src ImportSource, refs map[string][]byte, files map[string][]byte) {
	for name, data := range refs {
		files[filepath.Join(c.Root, "descriptions", specBaseName(src)+".files", filepath.FromSlash(name))] = data
	}
}

// planAsyncAPI maps the operations of an AsyncAPI document to async requests
// under requests/, keeping the document in descriptions/.
func (w *Workspace) planAsyncAPI(c model.Collection, src ImportSource) (map[string][]byte, diag.List, error) {
	data, overlayDiags := specoverlay.ApplyTo(src.Data, overlayTarget(src), src.Overlays)
	if overlayDiags.HasErrors() {
		return nil, nil, overlayDiags.Err()
	}
	r, diags := asyncapi.Import(data, asyncapi.Options{NewID: w.newID})
	if diags.HasErrors() {
		return nil, nil, diags.Err()
	}
	diags = append(overlayDiags, diags...)
	intoRequests(r.Requests, src.Into)
	// A request this import replaces keeps what a spec has no place for (checks, extractions, hooks, settings) and
	// what the person changed, merged against what the previous import of this document made, as for OpenAPI.
	base := intoBase(previousAsyncImport(c.Root, specBaseName(src)), src.Into)
	ids := map[model.ID]model.ID{}
	files := map[string][]byte{}
	for _, req := range r.Requests {
		req, mergeDiags := mergeWithExisting(c, base, req)
		diags = append(diags, mergeDiags...)
		if _, err := w.planRequestFile(c, req, ids, files, &diags); err != nil {
			return nil, nil, err
		}
	}
	planSpecCopy(c, src, "asyncapi", files)
	return files, diags, nil
}

// planProto maps each method of a .proto file to a
// gRPC request under requests/<Service>/<Method>, and keeps the .proto file and
// the local files it imports under protos/ for the requests to compile. A
// method that streams from the client starts with an array holding one example
// message.
func (w *Workspace) planProto(c model.Collection, src ImportSource) (map[string][]byte, diag.List, error) {
	dir := ""
	if src.Name != "" {
		dir = filepath.Dir(src.Name)
	}
	p, err := grpcx.ReadProto(context.Background(), src.Name, src.Data, dir)
	if err != nil {
		return nil, nil, diag.List{diag.New(diag.CodeImportInvalid, diag.Location{}, map[string]string{"detail": err.Error()})}.Err()
	}
	files := map[string][]byte{}
	for _, f := range p.Files {
		files[filepath.Join(c.Root, "protos", filepath.FromSlash(f.Path))] = f.Data
	}
	main := "protos/" + p.Files[0].Path
	ids := map[model.ID]model.ID{}
	var diags diag.List
	for _, m := range p.Methods {
		service := m.Service[strings.LastIndex(m.Service, ".")+1:]
		g := model.GRPC{Server: "{{env.grpc_server}}", Method: m.Full(), Body: model.Body{JSON: m.Example}, Proto: []string{main}, Import: []string{"protos"}}
		if m.ServerStream {
			g.Receive = &model.AsyncReceive{}
		}
		if m.ClientStream {
			g.Body = model.Body{JSON: "[" + m.Example + "]"}
		}
		req := model.Request{Meta: model.Meta{ID: w.newID(), Name: service + "." + m.Name}, Path: joinInto(src.Into, service+"/"+m.Name),
			Versions: []model.RequestVersion{{Label: "1", GRPC: &g}}}
		if _, err := w.planRequestFile(c, req, ids, files, &diags); err != nil {
			return nil, nil, err
		}
	}
	return files, diags, nil
}

// planSpecCopy keeps the imported document, as it was, in
// descriptions/<name>.<kind>.<yaml|json> (and its overlays beside it as
// <name>.overlay.yaml, <name>.overlay-2.yaml, …): the generated description
// (requests.openapi.yaml) sits beside it and is never overwritten by it.
// The name is the source file's, else "imported".
func planSpecCopy(c model.Collection, src ImportSource, kind string, files map[string][]byte) {
	base := specBaseName(src)
	ext := ".yaml"
	if trimmed := strings.TrimSpace(string(src.Data)); strings.HasPrefix(trimmed, "{") {
		ext = ".json"
	}
	files[filepath.Join(c.Root, "descriptions", base+"."+kind+ext)] = src.Data
	for i, ov := range src.Overlays {
		suffix := ".overlay"
		if i > 0 {
			suffix = fmt.Sprintf(".overlay-%d", i+1)
		}
		files[filepath.Join(c.Root, "descriptions", base+suffix+".yaml")] = ov
	}
}

var dashes = regexp.MustCompile(`-{2,}`)

// specBaseName is the name a source is kept under in descriptions/: the
// source file's, the document's own title for pasted text, else "imported".
//
// Before: a pasted document was written to a temporary file and kept as
// descriptions/flowi-paste-2749985858.asyncapi.yaml, a name that meant nothing to the person and that every
// later paste reused, so a second pasted document was not kept beside the first.
func specBaseName(src ImportSource) string {
	base := ""
	switch {
	case src.Name == PastedSourceName:
		base = dashes.ReplaceAllString(importers.FileName(titleOf(src.Data)), "-")
	case src.Name != "":
		base = strings.TrimSuffix(filepath.Base(src.Name), filepath.Ext(src.Name))
		base = importers.FileName(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(base, ".openapi"), ".asyncapi"), ".arazzo"))
	}
	if base == "" || base == "requests" { // "requests" is the generated description's name
		base = "imported"
	}
	return base
}

// titleOf is the info.title of an OpenAPI or AsyncAPI document, "" when it has none.
func titleOf(data []byte) string {
	root, err := yamldoc.Decode(data)
	if err != nil {
		return ""
	}
	info, _ := root["info"].(map[string]any)
	title, _ := info["title"].(string)
	return title
}

// planArazzo maps workflows to flows/arazzo/<workflowId>.arazzo.yaml,
// calling the collection's requests by operation. OpenAPI Overlays given
// with the document fix it first, as for an OpenAPI description (the overlay
// format works on any YAML or JSON); the document and its overlays are then
// kept in descriptions/, so the fixes stay visible and repeatable. Without
// overlays nothing is kept, as before.
func (w *Workspace) planArazzo(c model.Collection, src ImportSource) (map[string][]byte, diag.List, error) {
	data, overlayDiags := specoverlay.ApplyTo(src.Data, overlayTarget(src), src.Overlays)
	if overlayDiags.HasErrors() {
		return nil, nil, overlayDiags.Err()
	}
	r, diags := arazzo.Import(data, arazzo.Options{NewID: w.newID, Resolve: collectionResolver{c: c}})
	if diags.HasErrors() {
		return nil, nil, diags.Err()
	}
	diags = append(overlayDiags, diags...)
	intoFlows(r.Flows, src.Into, false) // its requests are the collection's own: they stay where they are
	files := map[string][]byte{}
	if err := w.planFlows(c, r.Flows, map[model.ID]model.ID{}, files); err != nil {
		return nil, nil, err
	}
	if len(src.Overlays) > 0 {
		planSpecCopy(c, src, "arazzo", files)
	}
	return files, diags, nil
}

// overlayTarget is the name an overlay's "extends" is checked against: the
// document's own name, or nothing when it came from standard input.
func overlayTarget(src ImportSource) string {
	if src.Name == "stdin" {
		return ""
	}
	return src.Name
}
