// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"
)

// Duplicate is a request an import would write that the collection already has: the same method and a path that
// reads the same (a variable stands for any one segment, and the host is not compared), or the same file. What to do
// with it is chosen per request, with the actions a recording's duplicates have (see ApplyOptions.Actions).
type Duplicate struct {
	Rel      string // the planned request file
	Base     string // the path of the request the collection has (requests/<Base>.req.yaml)
	BaseName string // its title
	// SamePath says the request the collection has is at the very file the import writes: a re-import of what is
	// already there. Otherwise it is another file that does the same call, and the import would make a second one.
	SamePath bool
	// Proposed is the action the comparison of what each sends suggests ("" for a request at the same path: it follows
	// ApplyOptions.Overwrite and SkipExisting, as before); Why says what differs in words.
	Proposed string
	Why      string
}

// requestPathOf is the path of a request below requests/, without the extension.
func requestPathOf(rel string) string {
	return strings.TrimSuffix(strings.TrimPrefix(rel, "requests/"), ".req.yaml")
}

// duplicateIndex finds the request of a collection that does what an incoming request does.
type duplicateIndex struct {
	byShape map[string]model.Request // by method and path shape, over every version
	byPath  map[string]model.Request
}

// newDuplicateIndex indexes the requests of c, leaving out the one with id skip (a request that is being saved again).
func newDuplicateIndex(c model.Collection, skip model.ID) duplicateIndex {
	x := duplicateIndex{byShape: map[string]model.Request{}, byPath: map[string]model.Request{}}
	for _, r := range c.Requests {
		if len(r.Versions) == 0 || (skip != "" && r.ID == skip) {
			continue
		}
		x.byPath[r.Path] = r
		for _, v := range r.Versions {
			if key := endpointKey(v); key != "" {
				if _, have := x.byShape[key]; !have {
					x.byShape[key] = r
				}
			}
		}
	}
	return x
}

// find says whether the collection has a request that does what req does. rel is the path req would be saved at (below
// requests/, without the extension) and exists says whether a file is there. Only HTTP requests are compared: the other
// protocols have no method and path to compare.
func (x duplicateIndex) find(req model.Request, path string, exists bool) (Duplicate, bool) {
	if len(req.Versions) == 0 {
		return Duplicate{}, false
	}
	key := endpointKey(req.Versions[defaultVersionIndex(req)])
	if key == "" {
		return Duplicate{}, false
	}
	if have, ok := x.byPath[path]; ok && exists {
		return Duplicate{Base: have.Path, BaseName: have.Name, SamePath: true}, true
	}
	if have, ok := x.byShape[key]; ok {
		d := Duplicate{Base: have.Path, BaseName: have.Name}
		d.Proposed, d.Why = proposalFor(have, req)
		return d, true
	}
	return Duplicate{}, false
}

// markDuplicates finds the requests of the plan that the collection already has.
func (w *Workspace) markDuplicates(p *ImportPlan, c model.Collection) {
	if len(c.Requests) == 0 {
		return
	}
	idx := newDuplicateIndex(c, "")
	for _, f := range p.Files {
		if f.Kind != PlannedRequest || f.Same || f.Remove {
			continue
		}
		req, ok := w.plannedRequest(*p, f)
		if !ok {
			continue
		}
		if d, ok := idx.find(req, requestPathOf(f.Rel), f.Exists); ok {
			d.Rel = f.Rel
			p.Duplicates = append(p.Duplicates, d)
		}
	}
}

// DuplicateOf says whether the collection has a request that does what req does (the same method and a path that reads
// the same), for a request about to be saved at path. A request already in the collection is not its own duplicate.
func (w *Workspace) DuplicateOf(collection model.ID, req model.Request, path string) (Duplicate, bool) {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return Duplicate{}, false
	}
	exists := slices.ContainsFunc(c.Requests, func(r model.Request) bool { return r.Path == path })
	return newDuplicateIndex(c, req.ID).find(req, path, exists)
}

// ApplyChange does one change to a request the collection has (a request saved a second time, brought as a replacement, a
// version or a scenario), and says what it did and the id of the request it changed.
func (w *Workspace) ApplyChange(collection model.ID, ch importers.Change) (AppliedChanges, model.ID) {
	var applied AppliedChanges
	w.applyChanges(collection, []importers.Change{ch}, &applied)
	w.mu.RLock()
	defer w.mu.RUnlock()
	c, _ := w.collection(collection)
	for _, r := range c.Requests {
		if r.Path == ch.Base {
			return applied, r.ID
		}
	}
	return applied, ""
}

// proposalFor is what to do with an imported request that does what one the collection has does: leave it out when it
// sends the same, a scenario when a few values differ, a version when more does. Replacing is never proposed.
func proposalFor(have, got model.Request) (action, why string) {
	action, why = recording.ProposalSaved(savedRefOf(have), savedRefOf(got))
	if action == recording.ActionExample {
		return recording.ActionLeave, "it sends what " + have.Name + " sends"
	}
	return action, why
}

// endpointKey is the method and path shape of an HTTP version, or "" for one that is not (a message, a gRPC call).
func endpointKey(v model.RequestVersion) string {
	if v.Async != nil || v.GRPC != nil || v.Method == "" || v.URL == "" {
		return ""
	}
	return strings.ToUpper(v.Method) + " " + shapeOf(pathOfURL(v.URL))
}

// plannedRequest reads the request a planned file holds, when it holds one with a version.
func (w *Workspace) plannedRequest(p ImportPlan, f PlannedFile) (model.Request, bool) {
	req, diags := ParseRequest(p.data[f.File], filepath.Base(f.Rel))
	if diags.HasErrors() || len(req.Versions) == 0 {
		return model.Request{}, false
	}
	return req, true
}

// withActions returns the plan without the requests that actions turn into something else, and the changes they are:
// a request left out is dropped with its examples and schemas; one that is replaced, or added as a version or a
// scenario, is dropped as a file and returned as a change to apply after the rest is written. left are the requests that
// were left out, for the report. The plan given is not changed.
func (w *Workspace) withActions(p ImportPlan, actions map[string]string) (ImportPlan, []importers.Change, []PlannedFile) {
	var changes []importers.Change
	var dropped []PlannedFile // the requests that are left out
	drop := map[string]bool{}
	for _, d := range p.Duplicates {
		action := actions[d.Rel]
		if action == "" || action == recording.ActionSeparate {
			continue
		}
		i := slices.IndexFunc(p.Files, func(f PlannedFile) bool { return f.Rel == d.Rel })
		if i < 0 {
			continue
		}
		f := p.Files[i]
		stem := strings.TrimSuffix(f.Rel, ".req.yaml") + "."
		for _, x := range p.Files {
			if x.Rel == f.Rel || (strings.HasPrefix(x.Rel, stem) && (x.Kind == PlannedExample || x.Kind == PlannedSchema)) {
				drop[x.File] = true
			}
		}
		if action == recording.ActionLeave {
			dropped = append(dropped, f)
			continue
		}
		req, ok := w.plannedRequest(p, f)
		if !ok {
			continue
		}
		var kind string
		switch action {
		case recording.ActionOverwrite:
			kind = importers.ChangeOverwrite
		case recording.ActionVersion:
			kind = importers.ChangeVersion
		case recording.ActionScenario:
			kind = importers.ChangeScenario
		default:
			continue
		}
		changes = append(changes, importers.Change{
			Action: kind, Base: d.Base, Name: cmp.Or(req.Name, d.Rel), Title: req.Name,
			Version: req.Versions[defaultVersionIndex(req)], Source: importers.SourceImport, TakesDocs: true,
		})
	}
	// Any other request or flow can be left out too, so a person imports only what they ticked.
	for _, f := range p.Files {
		if actions[f.Rel] != recording.ActionLeave || drop[f.File] || (f.Kind != PlannedRequest && f.Kind != PlannedFlow) {
			continue
		}
		stem := strings.TrimSuffix(f.Rel, ".req.yaml") + "."
		for _, x := range p.Files {
			if x.Rel == f.Rel || (f.Kind == PlannedRequest && strings.HasPrefix(x.Rel, stem) && (x.Kind == PlannedExample || x.Kind == PlannedSchema)) {
				drop[x.File] = true
			}
		}
		dropped = append(dropped, f)
	}
	if len(drop) == 0 {
		return p, nil, nil
	}
	out := p
	out.Files = slices.DeleteFunc(slices.Clone(p.Files), func(f PlannedFile) bool { return drop[f.File] })
	out.data = map[string][]byte{}
	for k, v := range p.data {
		if !drop[k] {
			out.data[k] = v
		}
	}
	return out, changes, dropped
}

// PreviewActions says what the changes that actions would make to the requests the collection has: one line for each
// thing a replacement changes, before anything is written.
func (fa Imports) PreviewActions(p ImportPlan, actions map[string]string) []ChangePreview {
	_, changes, _ := fa.w.withActions(p, actions)
	return fa.w.PreviewChanges(p.Collection, changes)
}

// UndoActions puts back what ApplyReport replaced by an action, and takes away the versions it added.
func (fa Imports) UndoActions(collection model.ID, applied AppliedChanges) error {
	return fa.w.UndoChanges(collection, applied)
}
