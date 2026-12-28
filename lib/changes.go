// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"
)

// ChangedBefore is a request as it was before a change replaced part of it, for undoing that.
type ChangedBefore struct {
	Path    string
	Request model.Request
}

// AddedVersion is a version a change added to a request.
type AddedVersion struct {
	Path  string
	Label string
}

// AppliedChanges is what applying changes did, and what undoing it needs: the requests as they were before a replacement,
// the versions that were added, the scenarios made, and a note for each change that could not be made as chosen.
type AppliedChanges struct {
	Overwritten   []ChangedBefore
	AddedVersions []AddedVersion
	Scenarios     []string
	Notes         []string
}

// Undoable says whether UndoChanges has anything to put back. Scenarios are not undone.
func (a AppliedChanges) Undoable() bool { return len(a.Overwritten) > 0 || len(a.AddedVersions) > 0 }

// SavedEndpoints returns a func that finds the request a collection has for an endpoint: the same method and a path that
// reads the same, where a variable stands for any one segment. The host is not compared, because a request usually takes
// it from an environment. What a recording is compared with is the request's default version.
func (w *Workspace) SavedEndpoints(collection model.ID) func(method, host, template string) (recording.SavedRef, bool) {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	seen := map[string]recording.SavedRef{}
	if ok {
		for _, r := range c.Requests {
			if len(r.Versions) == 0 {
				continue
			}
			ref := savedRefOf(r)
			for _, x := range r.Versions {
				key := strings.ToUpper(x.Method) + " " + shapeOf(pathOfURL(x.URL))
				if _, have := seen[key]; !have {
					seen[key] = ref
				}
			}
		}
	}
	return func(method, _, template string) (recording.SavedRef, bool) {
		ref, ok := seen[strings.ToUpper(method)+" "+shapeOf(template)]
		return ref, ok
	}
}

// savedRefOf is what a request's default version sends, as a recording compares it.
func savedRefOf(r model.Request) recording.SavedRef {
	v := r.Versions[defaultVersionIndex(r)]
	ref := recording.SavedRef{Path: r.Path, Name: r.Name, Label: v.Label, Body: v.Body.JSON, Query: map[string]string{}}
	for _, q := range v.Query {
		if !q.Disabled {
			ref.Query[q.Key] = q.Value
		}
	}
	return ref
}

func defaultVersionIndex(r model.Request) int {
	if r.Default != "" {
		if i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == r.Default }); i >= 0 {
			return i
		}
	}
	return 0
}

// noiseHeaders are headers a client adds by itself; recording them says nothing about the API.
func noiseHeader(name string) bool {
	n := strings.ToLower(name)
	switch n {
	case "user-agent", "accept", "accept-encoding", "accept-language", "connection", "cache-control", "pragma", "origin",
		"referer", "upgrade-insecure-requests", "dnt", "te", "priority":
		return true
	}
	return strings.HasPrefix(n, "sec-")
}

// MergeIncoming is what a request's version becomes when something that came in (a recorded call, an imported request)
// replaces what it sends. What came in owns the wire: the method, the address, the query and the body. You own the
// rest: the label, the name, the docs, the authentication, the variables you set, the headers you added, a credential
// you pointed at your own secret, and the address's base when it is a variable ({{env.base_url}}). takesDocs lets what came
// in replace the documentation too, when it has some: an imported description is the document's to update.
func MergeIncoming(old, recorded model.RequestVersion, takesDocs bool) model.RequestVersion {
	out := old
	if takesDocs && recorded.Docs != "" {
		out.Docs = recorded.Docs
	}
	out.Method = cmp.Or(recorded.Method, old.Method)
	out.URL = mergeURL(old.URL, recorded.URL)
	out.Query = slices.Clone(recorded.Query)
	out.Body = recorded.Body
	out.Headers = mergeHeaders(old.Headers, recorded.Headers)
	out.Variables = slices.Clone(old.Variables)
	for _, v := range recorded.Variables {
		if !slices.ContainsFunc(out.Variables, func(x model.KeyValue) bool { return x.Key == v.Key }) {
			out.Variables = append(out.Variables, v)
		}
	}
	return out
}

// mergeURL keeps the base of the address you have (a host, or a variable such as {{env.base_url}}) and takes the path from
// the recording: where a request is sent is yours, which path it asks for is what was recorded.
func mergeURL(old, recorded string) string {
	base := baseOfURL(old)
	if base == "" {
		return recorded
	}
	return base + pathOfURL(recorded)
}

// baseOfURL is the start of a request URL before its path: "{{env.base_url}}", or "https://api.test:8080"; blank when it
// has neither.
func baseOfURL(raw string) string {
	if rest, ok := strings.CutPrefix(raw, "{{"); ok {
		if name, _, found := strings.Cut(rest, "}}"); found {
			return "{{" + name + "}}"
		}
	}
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return ""
}

func mergeHeaders(old, recorded []model.KeyValue) []model.KeyValue {
	out := slices.Clone(old)
	for _, h := range recorded {
		if noiseHeader(h.Key) {
			continue
		}
		i := slices.IndexFunc(out, func(x model.KeyValue) bool { return strings.EqualFold(x.Key, h.Key) })
		switch {
		case i < 0:
			out = append(out, h)
		case !strings.HasPrefix(h.Value, "{{secret."):
			out[i].Value = h.Value
		}
	}
	return out
}

// DescribeMerge says in words what replacing old by merged changes, one line each, for the person to read first.
func DescribeMerge(old, merged model.RequestVersion) []string {
	var out []string
	if old.Method != merged.Method {
		out = append(out, fmt.Sprintf("method: %s → %s", old.Method, merged.Method))
	}
	if old.URL != merged.URL {
		out = append(out, fmt.Sprintf("address: %s → %s", old.URL, merged.URL))
	}
	out = append(out, describeRows("query", old.Query, merged.Query)...)
	out = append(out, describeRows("header", old.Headers, merged.Headers)...)
	out = append(out, describeRows("variable", old.Variables, merged.Variables)...)
	if old.Docs != merged.Docs {
		out = append(out, "docs are replaced")
	}
	if !reflect.DeepEqual(old.Body, merged.Body) {
		out = append(out, "body is replaced")
	}
	return out
}

func describeRows(what string, old, now []model.KeyValue) []string {
	var out []string
	for _, n := range now {
		i := slices.IndexFunc(old, func(x model.KeyValue) bool { return x.Key == n.Key })
		switch {
		case i < 0:
			out = append(out, fmt.Sprintf("%s %s is added", what, n.Key))
		case old[i].Value != n.Value:
			out = append(out, fmt.Sprintf("%s %s: %s → %s", what, n.Key, old[i].Value, n.Value))
		}
	}
	for _, o := range old {
		if !slices.ContainsFunc(now, func(x model.KeyValue) bool { return x.Key == o.Key }) {
			out = append(out, fmt.Sprintf("%s %s is removed", what, o.Key))
		}
	}
	return out
}

// ChangePreview says what each change would do, before anything is written: the request it changes and one line per
// thing that differs.
type ChangePreview struct {
	Request string
	Action  string
	Lines   []string
}

// PreviewChanges reads the requests the changes are for and says what they would do. Changes whose request does not
// exist yet (one this keep writes) have nothing to compare with and are left out.
func (w *Workspace) PreviewChanges(collection model.ID, changes []importers.Change) []ChangePreview {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	var out []ChangePreview
	for _, ch := range changes {
		lines := ChangePreview{Request: ch.Base, Action: ch.Action}
		i := -1
		if ok {
			i = slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.Path == ch.Base })
		}
		switch {
		case i < 0:
			continue // a request this keep writes: there is nothing of it to change
		case ch.Action == importers.ChangeOverwrite:
			r := c.Requests[i]
			lines.Request = r.Name
			lines.Lines = DescribeMerge(r.Versions[defaultVersionIndex(r)], MergeIncoming(r.Versions[defaultVersionIndex(r)], ch.Version, ch.TakesDocs))
		default:
			lines.Request = c.Requests[i].Name
		}
		out = append(out, lines)
	}
	return out
}

// nextLabel is the label for a version added to a request: one more than the largest whole number a label starts with.
func nextLabel(r model.Request) string {
	n := 0
	for _, v := range r.Versions {
		major, _, _ := strings.Cut(v.Label, ".")
		if m, err := strconv.Atoi(major); err == nil {
			n = max(n, m)
		}
	}
	if n == 0 {
		return "v" + strconv.Itoa(len(r.Versions)+1)
	}
	return strconv.Itoa(n + 1)
}

// applyChanges makes the changes of a recording to the requests the collection has now (which includes the ones the
// same keep has just written), and says what it did in kept. A change that cannot be made is a note, not an error.
func (w *Workspace) applyChanges(collection model.ID, changes []importers.Change, kept *AppliedChanges) {
	for _, ch := range changes {
		w.mu.RLock()
		c, ok := w.collection(collection)
		w.mu.RUnlock()
		i := -1
		if ok {
			i = slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.Path == ch.Base })
		}
		if i < 0 || len(c.Requests[i].Versions) == 0 {
			kept.Notes = append(kept.Notes, fmt.Sprintf("%s was not applied: the request %s is not in the collection", ch.Name, ch.Base))
			continue
		}
		r := c.Requests[i]
		t := RequestTarget{Collection: collection, Request: r.ID}
		d := defaultVersionIndex(r)
		switch ch.Action {
		case importers.ChangeOverwrite:
			next := slices.Clone(r.Versions)
			next[d] = MergeIncoming(r.Versions[d], ch.Version, ch.TakesDocs)
			after := r
			after.Versions = next
			if err := w.Requests().Save(t, after, SaveOptions{DropComments: true}); err != nil {
				kept.Notes = append(kept.Notes, fmt.Sprintf("%s did not replace %s: %v", ch.Name, r.Name, err))
				continue
			}
			kept.Overwritten = append(kept.Overwritten, ChangedBefore{Path: r.Path, Request: r})
		case importers.ChangeVersion:
			w.addVersion(t, r, ch, kept)
		case importers.ChangeScenario:
			w.addScenario(t, c, r, ch, kept)
		}
	}
}

func (w *Workspace) addVersion(t RequestTarget, r model.Request, ch importers.Change, kept *AppliedChanges) {
	v := ch.Version
	v.Label = nextLabel(r)
	v.Name = cmp.Or(ch.Title, sourceOf(ch)+" variant")
	after := r
	after.Versions = append(slices.Clone(r.Versions), v)
	if err := w.Requests().Save(t, after, SaveOptions{DropComments: true}); err != nil {
		kept.Notes = append(kept.Notes, fmt.Sprintf("%s was not added to %s as a version: %v", ch.Name, r.Name, err))
		return
	}
	kept.AddedVersions = append(kept.AddedVersions, AddedVersion{Path: r.Path, Label: v.Label})
}

// addScenario lays what the recorded call changes over the request's default version as a scenario; one that
// changes nothing, or that a scenario cannot hold, is kept as a version instead and the note says so.
func (w *Workspace) addScenario(t RequestTarget, c model.Collection, r model.Request, ch importers.Change, kept *AppliedChanges) {
	base := r.Versions[defaultVersionIndex(r)]
	edited := MergeIncoming(base, ch.Version, ch.TakesDocs)
	diff, err := w.Overlays().Diff(t, base.Label, edited)
	if err != nil || len(diff.Ops) == 0 || len(diff.Unsupported) > 0 {
		kept.Notes = append(kept.Notes, fmt.Sprintf("%s changes more than a scenario can hold, so it was added to %s as a version", ch.Name, r.Name))
		w.addVersion(t, r, ch, kept)
		return
	}
	name := scenarioName(c, r, cmp.Or(ch.Title, sourceOf(ch)+" variant"))
	if err := w.Overlays().Save(t, SaveOverlayInput{Name: name, Description: sourceOf(ch) + ": " + ch.Name, Base: base.Label, Edited: edited}, SaveOptions{DropComments: true}); err != nil {
		kept.Notes = append(kept.Notes, fmt.Sprintf("%s was not saved as a scenario (%v), so it was added to %s as a version", ch.Name, err, r.Name))
		w.addVersion(t, r, ch, kept)
		return
	}
	kept.Scenarios = append(kept.Scenarios, name)
}

// scenarioName is a name for a scenario from the title of the difference, one the request has no scenario of yet.
func scenarioName(c model.Collection, r model.Request, title string) string {
	base := importers.FileName(strings.ToLower(title))
	if base == "" {
		base = "variant"
	}
	for n, name := 2, base; ; n++ {
		i := slices.IndexFunc(c.Overlays, func(o model.Overlay) bool { return o.Name == name })
		if i < 0 || !slices.ContainsFunc(c.Overlays[i].Requests, func(p model.RequestOverlay) bool { return p.Request == r.ID }) {
			return name
		}
		name = base + "-" + strconv.Itoa(n)
	}
}

// UndoChanges puts back what applying changes replaced, and takes away the versions it added.
func (w *Workspace) UndoChanges(collection model.ID, kept AppliedChanges) error {
	for _, b := range kept.Overwritten {
		w.mu.RLock()
		c, ok := w.collection(collection)
		w.mu.RUnlock()
		i := -1
		if ok {
			i = slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.Path == b.Path })
		}
		if i < 0 {
			continue
		}
		if err := w.Requests().Save(RequestTarget{Collection: collection, Request: c.Requests[i].ID}, b.Request, SaveOptions{DropComments: true}); err != nil {
			return fmt.Errorf("putting back %s: %w", b.Path, err)
		}
	}
	for _, v := range kept.AddedVersions {
		w.mu.RLock()
		c, ok := w.collection(collection)
		w.mu.RUnlock()
		i := -1
		if ok {
			i = slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.Path == v.Path })
		}
		if i < 0 {
			continue
		}
		r := c.Requests[i]
		r.Versions = slices.DeleteFunc(slices.Clone(r.Versions), func(x model.RequestVersion) bool { return x.Label == v.Label })
		if err := w.Requests().Save(RequestTarget{Collection: collection, Request: r.ID}, r, SaveOptions{DropComments: true}); err != nil {
			return fmt.Errorf("taking the version %s away from %s: %w", v.Label, v.Path, err)
		}
	}
	return nil
}

// RequestPaths lists the paths of the requests a collection has, which a recording never takes for a request of its own.
func (w *Workspace) RequestPaths(collection model.ID) []string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	c, ok := w.collection(collection)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(c.Requests))
	for _, r := range c.Requests {
		out = append(out, r.Path)
	}
	return out
}

// sourceOf says where a change comes from, for what is said about it.
func sourceOf(ch importers.Change) string {
	return cmp.Or(ch.Source, importers.SourceImport)
}
