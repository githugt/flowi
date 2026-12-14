// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// IdeaView is a feature the person has not used yet.
type IdeaView struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Why    string `json:"why"`
	Action string `json:"action"`
	Label  string `json:"label"`
}

// HomeView is what the home page shows about the workspace: counts of what is set up, and the features that are
// not used yet.
type HomeView struct {
	Collections  int        `json:"collections"`
	Requests     int        `json:"requests"`
	HTTP         int        `json:"http"`
	Messaging    int        `json:"messaging"`
	GRPC         int        `json:"grpc"`
	Datasets     int        `json:"datasets"`
	Flows        int        `json:"flows"`
	Environments int        `json:"environments"`
	SecretVars   int        `json:"secretVars"`
	Schedules    int        `json:"schedules"`
	Blueprints   int        `json:"blueprints"`
	Overlays     int        `json:"overlays"`
	WithHooks    int        `json:"withHooks"`
	TracingOn    bool       `json:"tracingOn"`
	Ideas        []IdeaView `json:"ideas"`
	// Drafts are the try-out requests and flows: kept in no collection, so not in the counts above.
	Drafts []DraftView `json:"drafts"`
}

// DraftView is a try-out request or flow.
type DraftView struct {
	Node  string `json:"node"`
	Kind  string `json:"kind"` // request or flow
	Verb  string `json:"verb"`
	Title string `json:"title"`
}

// Home counts the workspace as it is now. The page asks again when the workspace changes.
func (s *WelcomeService) Home() HomeView {
	var v HomeView
	// The library is read here, off the actor. Before: Collections (twice) and Schedules ran inside actor.Do.
	a := s.app
	cols, schedules := a.backend.Collections(), a.backend.Schedules()
	s.app.actor.Do(func() {
		setup := vm.SetupOf(cols, a.workspace.IsScratch, a.workspace.Environment(), schedules)
		setup.TracingOn = a.tracing.vm.View().Running
		v = homeViewOf(setup)
		for _, c := range cols {
			if !a.workspace.IsScratch(c) {
				continue
			}
			for _, d := range vm.DraftsOf(a.requests.withOpenEdits(c)) {
				v.Drafts = append(v.Drafts, DraftView{Node: d.Node, Kind: d.Kind, Verb: d.Verb, Title: d.Title})
			}
		}
	})
	return v
}

// withOpenEdits is c with what is typed in its open requests: an edit reaches the disk only when the autosave fires.
func (s *RequestService) withOpenEdits(c model.Collection) model.Collection {
	c.Requests = slices.Clone(c.Requests)
	for i, r := range c.Requests {
		if o, ok := s.reqs["r:"+string(c.Manifest.ID)+":"+string(r.ID)]; ok && o.req.Dirty() {
			current := o.req.Current()
			c.Requests[i].Edit = &current
		}
	}
	return c
}

func homeViewOf(s vm.Setup) HomeView {
	v := HomeView{
		Collections: s.Collections, Requests: s.Requests, HTTP: s.HTTP, Messaging: s.Messaging, GRPC: s.GRPC, Datasets: s.Datasets,
		Flows: s.Flows, Environments: s.Environments, SecretVars: s.SecretVars, Schedules: s.Schedules, Blueprints: s.Blueprints,
		Overlays: s.Overlays, WithHooks: s.WithHooks, TracingOn: s.TracingOn, Ideas: []IdeaView{}, Drafts: []DraftView{},
	}
	for _, i := range vm.SuggestFeatures(s) {
		v.Ideas = append(v.Ideas, IdeaView{ID: i.ID, Title: i.Title, Why: i.Why, Action: i.Action, Label: i.Label})
	}
	return v
}
