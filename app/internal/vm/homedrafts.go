// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// The drafts are the try-out requests and flows of the Scratch collection: what has not been kept anywhere yet. Home
// lists them, and saves the requests into a collection.

// DraftItem is one try-out request or flow.
type DraftItem struct {
	Node  string
	Kind  string // JournalRequest or JournalFlow
	Verb  string // GET, MQTT …, or FLOW
	Title string
}

// DraftsOf lists what the Scratch collection c holds, requests first, each kind newest first.
func DraftsOf(c model.Collection) []DraftItem {
	var out []DraftItem
	requests := slices.Clone(c.Requests)
	slices.SortStableFunc(requests, func(a, b model.Request) int { return strings.Compare(string(b.ID), string(a.ID)) })
	for _, r := range requests {
		v := workingVersion(r)
		title := firstNonEmpty(r.Name, path.Base(r.Path))
		if unnamed(r) && v.URL != "" {
			title = addressName(v.URL)
		}
		out = append(out, DraftItem{Node: "r:" + string(c.Manifest.ID) + ":" + string(r.ID), Kind: JournalRequest, Verb: Verb(v), Title: title})
	}
	flows := slices.Clone(c.Flows)
	slices.SortStableFunc(flows, func(a, b model.Flow) int { return strings.Compare(string(b.ID), string(a.ID)) })
	for _, f := range flows {
		out = append(out, DraftItem{Node: "f:" + string(c.Manifest.ID) + ":" + string(f.ID), Kind: JournalFlow, Verb: "FLOW", Title: firstNonEmpty(f.Name, path.Base(f.Path))})
	}
	return out
}

// unnamed says a try-out request was never given a name: it still has the "untitled" it was made with, or none.
func unnamed(r model.Request) bool {
	return strings.HasPrefix(path.Base(r.Path), "untitled") && (r.Name == "" || strings.HasPrefix(r.Name, "untitled"))
}

// workingVersion is the version a request opens on, with its unsaved edit where it has one: a try-out request that was
// never saved holds what was typed only there.
func workingVersion(r model.Request) model.RequestVersion {
	if r.Edit != nil {
		return *r.Edit
	}
	if len(r.Versions) == 0 {
		return model.RequestVersion{}
	}
	return r.Versions[defaultIndex(r)]
}

// addressName names a try-out request after its address: without the scheme, and without the query, which can hold a key.
func addressName(url string) string {
	url, _, _ = strings.Cut(url, "?")
	return trimURLScheme(maskAddress(url))
}

var (
	hostPart = regexp.MustCompile(`[^.:]+`)
	pathPart = regexp.MustCompile(`[^/?&#]+`)
)

// maskAddress cuts a password and whatever looks like a credential out of an address one part at a time, so that the
// host and the plain words of the path still say which address it is.
//
// Before: the address was masked as one run of characters, and one id in its path left only "•••" of it.
func maskAddress(address string) string {
	scheme, rest, found := strings.Cut(model.RedactedTarget(address), "://")
	if !found {
		scheme, rest = "", scheme
	} else {
		scheme += "://"
	}
	host, tail := rest, ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host, tail = rest[:i], rest[i:]
	}
	return scheme + hostPart.ReplaceAllStringFunc(host, maskCredentials) + pathPart.ReplaceAllStringFunc(tail, maskCredentials)
}

// SaveDrafts keeps try-out requests in folder of collection to: each with its unsaved edit, and under a name made from
// its address where it has none of its own. One that cannot be saved stays where it is and fail hears why; the others
// still go. done runs once the tree shows the result.
func (ws *Workspace) SaveDrafts(targets []flowi.RequestTarget, to model.ID, folder string, done func(), fail func(error)) {
	var problems []error // written by the worker before create's callbacks run
	ws.create(func() (string, error) {
		taken := map[string]bool{}
		for _, c := range ws.b.Collections() {
			if c.Manifest.ID == to {
				for _, r := range c.Requests {
					taken[r.Path] = true
				}
			}
		}
		for _, t := range targets {
			if err := ws.saveDraft(t, to, folder, taken); err != nil {
				problems = append(problems, err)
			}
		}
		return "", nil
	}, func(string) {
		for _, err := range problems {
			fail(err)
		}
		if done != nil {
			done()
		}
	}, fail)
}

// saveDraft runs off the UI goroutine.
func (ws *Workspace) saveDraft(t flowi.RequestTarget, to model.ID, folder string, taken map[string]bool) error {
	c, r, ok := findRequest(ws.b.Collections(), t)
	if !ok {
		return nil // gone since it was listed
	}
	url := workingVersion(r).URL
	if r.Edit != nil {
		// Saving writes the edit into the file. An edit of a version that is gone cannot be: it travels with the move.
		if doc := NewRequest(ws.b, ws.w, c, r); doc.Dirty() {
			if err := ws.b.SaveRequest(t, doc.Draft(), false); err != nil {
				return err
			}
		}
	}
	base := path.Base(r.Path)
	name := firstNonEmpty(DefaultSavePath(base, url), base)
	dest := path.Join(folder, name)
	for i := 2; taken[dest]; i++ {
		dest = path.Join(folder, name+"-"+strconv.Itoa(i))
	}
	if _, err := ws.b.MoveRequest(t, to, dest); err != nil {
		return err
	}
	taken[dest] = true
	return nil
}
