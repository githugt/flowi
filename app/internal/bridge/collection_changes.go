// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// reviewTimeout bounds one review: git runs a few short commands, and a collection that takes longer than this to
// read is not one to wait for in a footer.
const reviewTimeout = 30 * time.Second

// ReviewChangeView is one difference inside an item.
type ReviewChangeView struct {
	Section string `json:"section"`
	Version string `json:"version"`
	Label   string `json:"label"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Detail  string `json:"detail"`
}

// ReviewUserView is something that uses a changed item. Node is the tree row that opens it, "" when it has none.
type ReviewUserView struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Step string `json:"step"`
	Node string `json:"node"`
}

// ReviewImpactView is one thing a change does to the rest of the collection. Level is breaks, changes or info.
type ReviewImpactView struct {
	Level string           `json:"level"`
	Text  string           `json:"text"`
	Users []ReviewUserView `json:"users"`
}

// ReviewFindingView is text that looks like a credential; it never holds the text. Level is high or medium.
type ReviewFindingView struct {
	Level string `json:"level"`
	Where string `json:"where"`
	Why   string `json:"why"`
	Hint  string `json:"hint"`
	// Movable says "Move to secrets" can act on it: it is a row (a header, a query parameter, a form field or a variable) of a
	// request. Name, Version, List and Secret are what that call takes back; Secret is the name the secret would get.
	Movable bool   `json:"movable"`
	Name    string `json:"name"`
	Version string `json:"version"`
	List    string `json:"list"`
	Secret  string `json:"secret"`
}

// ReviewItemView is one request, flow, environment… that differs from the last commit.
type ReviewItemView struct {
	ID         string              `json:"id"` // the item's id, for the actions that name the request
	Kind       string              `json:"kind"`
	KindLabel  string              `json:"kindLabel"`
	State      string              `json:"state"` // added, modified, deleted or renamed
	StateLabel string              `json:"stateLabel"`
	Name       string              `json:"name"`
	File       string              `json:"file"`
	OldFile    string              `json:"oldFile"`
	Node       string              `json:"node"` // the tree row that opens it; "" for a deleted item or one with no row
	Summary    string              `json:"summary"`
	FormatOnly bool                `json:"formatOnly"`
	Problem    string              `json:"problem"`
	Changes    []ReviewChangeView  `json:"changes"`
	Impact     []ReviewImpactView  `json:"impact"`
	Secrets    []ReviewFindingView `json:"secrets"`
}

// ReviewGateView is a line of "before you commit". Level is ok, fail or info.
type ReviewGateView struct {
	Level  string `json:"level"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// ReviewView is the Changes screen of one collection. State is ok, not-repository, no-git or failed; Message says
// what is wrong in the last three.
type ReviewView struct {
	State      string           `json:"state"`
	Message    string           `json:"message"`
	Collection string           `json:"collection"`
	Headline   string           `json:"headline"`
	Unborn     bool             `json:"unborn"`
	Gates      []ReviewGateView `json:"gates"`
	Items      []ReviewItemView `json:"items"`
}

// ReviewBriefView is what the footer shows beside the branch: how many items differ from the last commit, and
// whether something in them needs a look before a commit.
type ReviewBriefView struct {
	State   string `json:"state"`
	Changed int    `json:"changed"`
	Secrets int    `json:"secrets"`
	Breaks  int    `json:"breaks"`
}

// Changes reviews the collection against the last git commit: what changed, in terms of requests, flows,
// environments and authentications; who uses it and what would break; which new text looks like a credential. It
// only reads. A collection in no repository, or a machine without git, comes back as a state with a message, not as an
// error, so the screen says so plainly.
func (s *CollectionService) Changes(collection string) ReviewView {
	id := model.ID(collection)
	report, err := s.review(id)
	m := vm.ReviewModel(report, err)
	// A draft has no folder to put under git: say what comes first.
	// Before: "Put its folder under git" for a collection with no folder, and no way named to give it one.
	if m.State == vm.ChangesNotRepository && s.isDraft(id) {
		m.Message = vm.ReviewDraftMessage
	}
	name := report.Collection
	if c, ok := s.collectionOf(id); ok && name == "" {
		name = c.Manifest.Name
	}
	return reviewViewOf(m, name, collection)
}

// ChangesBrief is the footer's count: Changes without the detail, and cheap when nothing changed.
func (s *CollectionService) ChangesBrief(collection string) ReviewBriefView {
	report, err := s.review(model.ID(collection))
	b := vm.BriefOf(report, err)
	return ReviewBriefView{State: b.State, Changed: b.Changed, Secrets: b.Secrets, Breaks: b.Breaks}
}

func (s *CollectionService) isDraft(id model.ID) (draft bool) {
	s.app.actor.Do(func() { draft = s.app.workspace.IsDraftCollection(id) })
	return draft
}

func (s *CollectionService) review(id model.ID) (changes.Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), reviewTimeout)
	defer cancel()
	return s.app.backend.ReviewChanges(ctx, id)
}

func reviewViewOf(m vm.ChangesModel, name, collection string) ReviewView {
	v := ReviewView{State: m.State, Message: m.Message, Collection: name, Headline: m.Headline, Unborn: m.Unborn,
		Gates: make([]ReviewGateView, 0, len(m.Gates)), Items: make([]ReviewItemView, 0, len(m.Items))}
	for _, g := range m.Gates {
		v.Gates = append(v.Gates, ReviewGateView{Level: g.Level, Title: g.Title, Detail: g.Detail})
	}
	for _, it := range m.Items {
		v.Items = append(v.Items, reviewItemView(it, collection))
	}
	return v
}

func reviewItemView(it changes.Item, collection string) ReviewItemView {
	out := ReviewItemView{ID: string(it.ID), Kind: string(it.Kind), KindLabel: vm.KindLabel(it.Kind), State: string(it.State), StateLabel: vm.StateLabel(it.State),
		Name: it.Name, File: it.File, OldFile: it.OldFile, Summary: it.Summary, FormatOnly: it.FormatOnly, Problem: it.Problem,
		Changes: make([]ReviewChangeView, 0, len(it.Changes)), Impact: make([]ReviewImpactView, 0, len(it.Impact)), Secrets: make([]ReviewFindingView, 0, len(it.Secrets))}
	if it.State != changes.Deleted {
		out.Node = itemNode(it.Kind, collection, it.ID)
	}
	for _, c := range it.Changes {
		out.Changes = append(out.Changes, ReviewChangeView{Section: c.Section, Version: c.Version, Label: c.Label, Before: c.Before, After: c.After, Detail: c.Detail})
	}
	for _, im := range it.Impact {
		iv := ReviewImpactView{Level: string(im.Level), Text: im.Text, Users: make([]ReviewUserView, 0, len(im.Users))}
		for _, u := range im.Users {
			iv.Users = append(iv.Users, ReviewUserView{Kind: u.Kind, Name: u.Name, Step: u.Step, Node: itemNode(changes.Kind(u.Kind), collection, u.ID)})
		}
		out.Impact = append(out.Impact, iv)
	}
	for _, f := range it.Secrets {
		out.Secrets = append(out.Secrets, ReviewFindingView{Level: string(f.Level), Where: f.Where, Why: f.Why, Hint: f.Hint,
			Movable: it.Kind == changes.KindRequest && it.State != changes.Deleted && f.List != "", Name: f.Name, Version: f.Version, List: f.List, Secret: f.SecretName})
	}
	return out
}

// itemNode is the tree row of a request or a flow ("r:<collection>:<id>", "f:<collection>:<id>"); "" for anything else.
func itemNode(kind changes.Kind, collection string, id model.ID) string {
	if id == "" {
		return ""
	}
	switch kind {
	case changes.KindRequest:
		return "r:" + collection + ":" + string(id)
	case changes.KindFlow:
		return "f:" + collection + ":" + string(id)
	}
	return ""
}

// SecretMovedView says what "Move to secrets" did.
type SecretMovedView struct {
	Secret      string `json:"secret"`
	Environment string `json:"environment"`
	Reference   string `json:"reference"` // what the request says now in place of the value
}

// MoveToSecret moves one flagged value of a request (a finding of Changes) into the vault, in the environment sends use,
// and makes the request read it as {{secret.name}}. It asks for nothing the review did not show, refuses what changed since
// (the value, the request's file) and says why, and it never stages, commits or reverts: the person commits when they
// choose. The window confirms before it calls this.
func (s *CollectionService) MoveToSecret(collection, request, version, list, name, secret string) (SecretMovedView, error) {
	var env string
	s.app.actor.Do(func() { env = s.app.workspace.SelectedEnv() })
	if env == "" {
		return SecretMovedView{}, errors.New("choose an environment first: the secret is kept for it")
	}
	got, err := s.app.backend.MoveValueToSecret(flowi.MoveToSecret{Collection: model.ID(collection), Request: model.ID(request),
		Version: version, List: list, Name: name, Secret: secret, Environment: env})
	if err != nil {
		return SecretMovedView{}, fmt.Errorf("moving %s to the secrets: %w", name, err)
	}
	return SecretMovedView{Secret: got.Secret, Environment: got.Environment, Reference: got.Reference}, nil
}
