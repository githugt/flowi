// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"time"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// SearchFieldView is a piece of text of a search entry that a word can match: "URL", "Step", "Headers".
type SearchFieldView struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// SearchEntryView is one thing "Find anything" can find. The window ranks and groups the list; see lib/find.ts.
type SearchEntryView struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"` // request, flow, environment, variable, auth or schedule
	Title       string            `json:"title"`
	Method      string            `json:"method,omitempty"`
	Type        string            `json:"type,omitempty"`
	Status      string            `json:"status,omitempty"`
	Tags        []string          `json:"tags"`
	Where       string            `json:"where,omitempty"`
	Detail      string            `json:"detail,omitempty"`
	Fields      []SearchFieldView `json:"fields"`
	Body        string            `json:"body,omitempty"`        // a request's body, credentials left out, for a word to find
	Uses        []string          `json:"uses"`                  // the variables, secrets, inputs and authentication it reads, for `uses:`
	Node        string            `json:"node,omitempty"`        // the tree row that opens it
	Screen      string            `json:"screen,omitempty"`      // or the screen, when it has no row
	ScreenLabel string            `json:"screenLabel,omitempty"` // that screen's tab title
}

// SearchIndex lists what the Cmd/Ctrl+K search looks through, built from the loaded workspace each time the box opens, so
// it is never out of date and nothing is kept. Names only: no variable, secret or token value is in it.
func (s *WorkspaceService) SearchIndex() []SearchEntryView {
	s.app.treeReady.wait()
	out := []SearchEntryView{}
	schedules := s.app.backend.Schedules() // off the actor: the library reads the schedule files
	var collections []model.Collection
	s.app.actor.Do(func() { collections = s.app.workspace.Collections() })
	var notebooks []vm.SearchEntry
	if s.app.notebooks != nil {
		for _, c := range collections { // off the actor: the library reads the notebook files
			list, _ := s.app.notebooks.NotebookList(c.Manifest.ID) // a collection whose folder cannot be read has none to show
			for _, n := range list {
				notebooks = append(notebooks, vm.NotebookEntry(c.Manifest.ID, c.Manifest.Name, n.Name, n.Title))
			}
		}
	}
	s.app.actor.Do(func() {
		for _, e := range append(s.app.workspace.SearchIndex(schedules), notebooks...) {
			v := SearchEntryView{
				ID: e.ID, Kind: e.Kind, Title: e.Title, Method: e.Method, Type: e.Type, Status: e.Status, Tags: e.Tags, Where: e.Where,
				Detail: e.Detail, Node: e.Node, Screen: e.Screen, ScreenLabel: e.ScreenLabel, Fields: []SearchFieldView{}, Body: e.Body, Uses: nonNil(e.Uses),
			}
			for _, f := range e.Fields {
				v.Fields = append(v.Fields, SearchFieldView{Label: f.Label, Text: f.Text})
			}
			out = append(out, emptyCollections(v))
		}
	})
	return out
}

// HistoryQueryView is what "Find anything" asks of the past: the words, and the `response:` and `last:` terms.
type HistoryQueryView struct {
	Words    []string `json:"words"`
	Response []string `json:"response"`
	Last     []string `json:"last"`
}

// HistoryHitView is a saved response or a run that the words found.
type HistoryHitView struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"` // response or run
	Title        string `json:"title"`
	Detail       string `json:"detail"`
	Status       string `json:"status"` // "404", "passed", "failed", "unfinished"
	Bad          bool   `json:"bad"`
	At           string `json:"at"` // when it was made, local time, "2026-10-22 03:00"; "" when unknown
	Snippet      string `json:"snippet"`
	SnippetLabel string `json:"snippetLabel"`
	Node         string `json:"node"` // the tree row of its request or flow
	Run          string `json:"run"`  // the run to open in the run inspector, "" for a response
}

// SearchHistory looks through the responses the sends saved and the saved runs of the flows, for the words and the
// `response:` and `last:` terms of the Find box. It reads files, so it runs off the actor; nothing is kept. A stretch of
// a body is shown around the word that matched, with anything that looks like a credential cut out.
func (s *WorkspaceService) SearchHistory(q HistoryQueryView) []HistoryHitView {
	s.app.treeReady.wait()
	b := s.app.backend
	hits := vm.SearchHistory(b, b.Collections(), vm.HistoryQuery{Words: q.Words, Response: q.Response, Last: q.Last}, time.Now())
	out := make([]HistoryHitView, 0, len(hits))
	for _, h := range hits {
		v := HistoryHitView{ID: h.ID, Kind: h.Kind, Title: h.Title, Detail: h.Detail, Status: h.Status, Bad: h.Bad, Snippet: h.Snippet, SnippetLabel: h.SnippetLabel, Node: h.Node, Run: h.Run}
		if !h.At.IsZero() {
			v.At = h.At.Local().Format(runClock)
		}
		out = append(out, v)
	}
	return out
}
