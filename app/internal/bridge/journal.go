// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// JournalEntryView is one send or flow run of the Home page's journal.
type JournalEntryView struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // request or flow
	Day    string `json:"day"`  // the heading it stands under: "Today", "Yesterday", "Saturday", "2 December"
	Time   string `json:"time"` // local time, "15:42"
	Verb   string `json:"verb"`
	Title  string `json:"title"`
	Where  string `json:"where"`
	Status string `json:"status"`
	Level  string `json:"level"`  // ok, warn or fail
	Reason string `json:"reason"` // why it went wrong; "" when it did not
	Node   string `json:"node"`   // the tree row of the request or flow
	Run    string `json:"run"`    // the run to open in the run inspector, "" for a send
	// Address is what a send asked for ("" for a flow); Took is how long it went for.
	Address string `json:"address"`
	Took    string `json:"took"`
	// Steps is how each step of a flow run went: "ok", "bad" or "no". Empty (not absent) for a send.
	Steps []string `json:"steps"`
}

// JournalView is what was sent and run, newest first. Entries is empty (not absent) when nothing has been.
type JournalView struct {
	Entries []JournalEntryView `json:"entries"`
}

// Journal reads what was sent and run. This session's sends come from the history it holds; saved responses and run
// reports are read off the actor, so the window stays free.
func (s *WelcomeService) Journal() JournalView {
	s.app.treeReady.wait()
	b := s.app.backend
	cols := b.Collections()
	var sent []vm.Exchange
	drafts := map[model.ID]bool{}
	s.app.actor.Do(func() {
		sent = slices.Clone(s.app.history.Items())
		for _, c := range cols {
			drafts[c.Manifest.ID] = s.app.workspace.IsScratch(c) // an unsaved collection has a name of its own
		}
	})
	now := time.Now()
	v := JournalView{Entries: []JournalEntryView{}}
	for _, e := range vm.Journal(b, cols, drafts, sent, now) {
		v.Entries = append(v.Entries, JournalEntryView{ID: e.ID, Kind: e.Kind, Day: vm.JournalDay(e.At, now), Time: e.At.Local().Format("15:04"),
			Verb: e.Verb, Title: e.Title, Where: e.Where, Status: e.Status, Level: e.Level, Reason: e.Reason, Node: e.Node, Run: e.Run,
			Address: e.Address, Took: vm.RunTookText(e.Took), Steps: append([]string{}, e.Steps...)})
	}
	return v
}

// SaveDrafts keeps try-out requests (tree rows) in the collection or request folder a row stands for, each with its
// unsaved edit and under a name made from its address. The window closes their tabs first, as for a move.
func (s *WorkspaceService) SaveDrafts(nodes []string, row string) {
	s.app.actor.Do(func() {
		ws := s.app.workspace
		refuse := func(text string) { s.app.emit("notice", Notice{Level: "error", Text: text}) }
		to, folder, ok := moveDestination(ws, row)
		if c, found := ws.Collection(to); !ok || !found || ws.IsScratch(c) {
			refuse("Choose a collection or a folder to keep them in, or make a new collection.")
			return
		}
		var targets []flowi.RequestTarget
		for _, node := range nodes {
			if n := ws.Node(node); n.Kind == vm.NodeRequest {
				targets = append(targets, flowi.RequestTarget{Collection: n.Collection, Request: n.Request})
			}
		}
		ws.SaveDrafts(targets, to, folder,
			func() { s.app.emit("notice", Notice{Level: "info", Text: "Saved."}) },
			func(err error) { refuse(vm.ErrorText(err)) })
	})
}

// pasteKindURL is the kind of text that is only an address.
const pasteKindURL = "url"

// NewScratchFrom makes a try-out request from what was typed or pasted on the Home page and asks the window to open
// it. kind is url, curl or http. It returns the secret variables the request refers to in place of credentials in the
// text, so the window can say where to give them their values. Text that cannot be read makes nothing.
func (s *WorkspaceService) NewScratchFrom(kind, text string) ([]string, error) {
	var from model.RequestVersion
	var held []importers.Held
	secrets := []string{}
	if kind == pasteKindURL {
		from.URL = strings.TrimSpace(text)
		if from.URL == "" {
			return secrets, ErrPasteNoRequest
		}
	} else {
		pasted, err := firstPastedRequest(kind, text)
		if err != nil {
			return secrets, err
		}
		from, held = pasted.version, pasted.held
		secrets = append(secrets, s.app.requests.PastedSecrets(kind, text)...)
	}
	s.app.actor.Do(func() {
		fail := func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) }
		s.app.workspace.NewScratchRequest(func(node string) {
			if _, err := s.app.requests.open(node); err != nil {
				fail(err)
				return
			}
			o := s.app.requests.reqs[node]
			s.app.pasted.Keep(held, from, func(kept model.RequestVersion) {
				o.req.Edit(func(v *model.RequestVersion) {
					if kind == pasteKindURL {
						v.URL = kept.URL
						return
					}
					v.Method, v.URL, v.Query, v.Headers, v.Body = kept.Method, kept.URL, kept.Query, kept.Headers, kept.Body
				})
			})
			s.app.emit("open", node)
		}, fail)
	})
	return secrets, nil
}
