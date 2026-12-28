// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
)

// KeptRecording says what Keep wrote.
type KeptRecording struct {
	Requests int // new requests; one whose path was taken is left as it is and not counted
	Examples int
	Flows    int
	Paths    []string // the request paths written, for an undo

	// AppliedChanges are the requests whose version a recording replaced, as they were; the versions it added; the
	// scenarios it made; and a note for what could not be done as chosen.
	AppliedChanges
}

// KeepRecording writes what a recording session kept (see serve/recording) into a collection: its new requests, their
// examples and the flow. A request whose path the collection already has is left alone.
func (w *Workspace) KeepRecording(collection model.ID, res importers.Result, changes ...importers.Change) (KeptRecording, error) {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return KeptRecording{}, errors.New("the collection to keep the recording in is not loaded")
	}
	have := map[string]bool{}
	for _, r := range c.Requests {
		have[r.Path] = true
	}
	plan, err := w.planResult(c, res)
	if err != nil {
		return KeptRecording{}, fmt.Errorf("planning the recording: %w", err)
	}
	if err := w.Imports().Apply(plan, ApplyOptions{SkipExisting: true}); err != nil {
		return KeptRecording{}, fmt.Errorf("saving the recording: %w", err)
	}
	var kept KeptRecording
	w.mu.RLock()
	c, _ = w.collection(collection)
	w.mu.RUnlock()
	for _, want := range res.Requests {
		if have[want.Path] {
			continue
		}
		for _, r := range c.Requests {
			if r.Path == want.Path {
				kept.Requests++
				kept.Paths = append(kept.Paths, r.Path)
				w.noteOrigin(collection, activityRequest, r.ID, OriginRecorded, "recorder: "+want.Versions[0].Method+" "+want.Name)
			}
		}
	}
	kept.Examples, kept.Flows = len(res.Examples), len(res.Flows)
	w.applyChanges(collection, changes, &kept.AppliedChanges)
	return kept, nil
}

// KnownEndpoints returns a func that says whether a collection already has a request for an endpoint: the same method
// and a path that reads the same, where a variable stands for any one segment. The host is not compared, because a
// request usually takes it from an environment.
func (w *Workspace) KnownEndpoints(collection model.ID) func(method, host, template string) bool {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return func(string, string, string) bool { return false }
	}
	seen := map[string]bool{}
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			seen[strings.ToUpper(v.Method)+" "+shapeOf(pathOfURL(v.URL))] = true
		}
	}
	return func(method, _, template string) bool {
		return seen[strings.ToUpper(method)+" "+shapeOf(template)]
	}
}

// pathOfURL is the path of a request URL, which may start with a variable ("{{env.base_url}}/orders") instead of a host.
func pathOfURL(raw string) string {
	if rest, ok := strings.CutPrefix(raw, "{{"); ok {
		if _, after, found := strings.Cut(rest, "}}"); found {
			raw = after
		}
	} else if u, err := url.Parse(raw); err == nil && u.Host != "" {
		raw = u.Path
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	return raw
}

// shapeOf is a path with every segment that holds a variable as "*", so /orders/{{id}} and /orders/{{order_id}} are one.
func shapeOf(p string) string {
	segs := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range segs {
		if strings.Contains(s, "{{") {
			segs[i] = "*"
		}
	}
	return "/" + strings.Join(segs, "/")
}
