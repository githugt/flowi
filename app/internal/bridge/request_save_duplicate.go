// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// SaveDupView says whether the collection already has a request that does what the open request does, for the Save
// dialog to ask what to do before a second one is made.
type SaveDupView struct {
	Found bool `json:"found"`
	// Request is the title of the request the collection has.
	Request string `json:"request"`
	// Proposed is what fits best (version or scenario, from what differs), "" when it sends the same and a copy of its own
	// is the only sensible thing; Why says what differs in words.
	Proposed string `json:"proposed"`
	Why      string `json:"why"`
	// Lines say what replacing what that request sends would change.
	Lines []string `json:"lines"`
}

// savedVersionOf is the version of a request to bring: the default one, else the first.
func savedVersionOf(r model.Request) model.RequestVersion {
	if i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == r.Default }); i >= 0 {
		return r.Versions[i]
	}
	return r.Versions[0]
}

// saveChange is the change that brings req into the request d is, by action.
func saveChange(req model.Request, d flowi.Duplicate, action, title string) importers.Change {
	kind := map[string]string{"version": importers.ChangeVersion, "scenario": importers.ChangeScenario, "overwrite": importers.ChangeOverwrite}[action]
	return importers.Change{Action: kind, Base: d.Base, Name: req.Name, Title: title, Version: savedVersionOf(req), Source: importers.SourceSave, TakesDocs: true}
}

// SaveDuplicate says whether saving the open request at the place a tree row stands for, under the name text, would
// make a second request for something the collection already has: the same method and a path that reads the same.
func (s *RequestService) SaveDuplicate(node, placeRow, text string) SaveDupView {
	var (
		req  model.Request
		to   model.ID
		dest string
		ok   bool
	)
	s.with(node, func(o *openRequest) {
		var folder string
		if to, folder, ok = placeDestination(s.app.workspace, placeRow, "requests"); !ok {
			return
		}
		dest = placePath(folder, text)
		req = model.Request{Meta: model.Meta{ID: o.req.Target().Request, Name: text}, Path: dest, Versions: []model.RequestVersion{o.req.Current()}}
	})
	if !ok || len(req.Versions) == 0 {
		return SaveDupView{}
	}
	d, found := s.app.backend.DuplicateOf(to, req, dest)
	if !found || d.SamePath {
		return SaveDupView{}
	}
	v := SaveDupView{Found: true, Request: d.BaseName, Why: d.Why, Lines: []string{}}
	if d.Proposed == "version" || d.Proposed == "scenario" {
		v.Proposed = d.Proposed
	}
	for _, l := range s.app.backend.PreviewChanges(to, []importers.Change{saveChange(req, d, "overwrite", text)}) {
		v.Lines = append(v.Lines, l.Lines...)
	}
	return v
}

// SaveMerged saves the open request (its pending edits too) into a request the collection already has, in place of
// making one of its own: as another version of it, as a scenario, or replacing what it sends, by action. The try-out
// request goes to the trash, and the request it went into opens in place of this tab.
func (s *RequestService) SaveMerged(node, placeRow, text, action string) {
	if !slices.Contains([]string{"version", "scenario", "overwrite"}, action) {
		return
	}
	s.with(node, func(o *openRequest) {
		to, folder, ok := placeDestination(s.app.workspace, placeRow, "requests")
		if !ok {
			s.app.emit("notice", Notice{Level: "error", Text: "Choose a collection or a folder."})
			return
		}
		dest := placePath(folder, text)
		fail := func(msg string) { s.app.emit("notice", Notice{Level: "error", Text: msg}) }
		o.req.SaveThen(false, func() {
			// What was just saved: the workspace's own copy of a try-out request is not refreshed until the tree reloads.
			saved := o.req.Draft()
			if len(saved.Versions) == 0 {
				return
			}
			type merged struct {
				applied flowi.AppliedChanges
				base    model.ID
				found   bool
			}
			vm.Run(s.app.worker, func() merged {
				d, found := s.app.backend.DuplicateOf(to, saved, dest)
				if !found {
					return merged{}
				}
				applied, base := s.app.backend.ApplyChange(to, saveChange(saved, d, action, cmp.Or(text, saved.Name)))
				return merged{applied, base, true}
			}, func(m merged) {
				switch {
				case !m.found || m.base == "":
					fail("The request it duplicates is not in the collection any more, so nothing was merged.")
					return
				case len(m.applied.Notes) > 0:
					fail(m.applied.Notes[0])
					return
				}
				s.app.workspace.Delete([]string{node}, func([]string) {
					s.app.emit("open", "r:"+string(to)+":"+string(m.base))
					s.app.emit("close", node)
				}, nil, func(err error) { fail(vm.ErrorText(err)) })
			})
		})
	})
}
