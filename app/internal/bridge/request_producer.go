// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// MissingFrom is the request whose response gives a missing value.
type MissingFrom struct {
	Node   string `json:"node"` // its row in the tree
	Name   string `json:"name"`
	Shared bool   `json:"shared"` // it already keeps the value where this request reads it
	Keep   string `json:"keep"`   // where it has to keep the value for this request to read it
}

// givenBy is the request that takes name from its response for the request self of c, with the collection it is in.
type givenBy struct {
	in     model.Collection
	p      vm.Producer
	shared bool   // it keeps the value where self reads it
	keep   string // where it has to, for that
}

// givenTo looks in c, and for a draft in the other collections too: the one sent last is meant. Call it on the actor.
func (s *RequestService) givenTo(node string, c model.Collection, self model.ID, name string) (givenBy, bool) {
	if p, ok := vm.ProducerOf(c, name, self); ok {
		return givenBy{in: c, p: p, shared: p.Shared(), keep: model.KeepCollection}, true
	}
	if !s.app.workspace.InScratch(node) {
		return givenBy{}, false
	}
	var recent []flowi.RequestTarget
	for _, ex := range s.app.history.Items() {
		recent = append(recent, ex.Target)
	}
	in, p, ok := vm.ProducerElsewhere(s.app.workspace.Collections(), name, c.Manifest.ID, recent)
	return givenBy{in: in, p: p, shared: p.Keep == model.KeepGlobal, keep: model.KeepGlobal}, ok
}

// producerOf is where the missing variable could come from. Only a value read by its bare name can: a kept value is
// neither {{env.x}} nor {{secret.x}}. Call it on the actor.
func (s *RequestService) producerOf(node string, c model.Collection, self model.ID, v MissingVar) *MissingFrom {
	root, _, _ := strings.Cut(v.Expr, ".")
	if v.Name == "" || v.Secret || root == "env" || root == "secret" {
		return nil
	}
	g, ok := s.givenTo(node, c, self, v.Name)
	if !ok {
		return nil
	}
	name := g.p.Request.Name
	if name == "" {
		name = g.p.Request.Path
	}
	return &MissingFrom{Node: "r:" + string(g.in.Manifest.ID) + ":" + string(g.p.Request.ID), Name: name, Shared: g.shared, Keep: g.keep}
}

// SetProducerKeep says where the request at node keeps the value name it takes from its response, and answers where it
// kept it before, so that can be put back. A request open with unsaved changes gets the change in them; otherwise it is
// saved to its file.
func (s *RequestService) SetProducerKeep(node, name, keep string) (string, error) {
	var (
		before string
		err    error
		save   func() error
	)
	s.app.actor.Do(func() {
		if o, ok := s.reqs[node]; ok && o.req.Dirty() {
			i := slices.IndexFunc(o.req.Current().Extract, func(e model.Extraction) bool { return e.Name == name })
			if i < 0 {
				err = fmt.Errorf("the version open in its tab does not take %s from the response", name)
				return
			}
			before = o.req.Current().Extract[i].Keep
			o.req.Edit(func(v *model.RequestVersion) { v.Extract = vm.WithKeep(v.Extract, name, keep) })
			return
		}
		n := s.app.workspace.Node(node)
		c, ok := s.app.workspace.Collection(n.Collection)
		i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == n.Request })
		if !ok || i < 0 {
			err = errors.New("that request is not in the workspace any more")
			return
		}
		r := c.Requests[i]
		r.Versions = slices.Clone(r.Versions)
		found := false
		for j := range r.Versions {
			if k := slices.IndexFunc(r.Versions[j].Extract, func(e model.Extraction) bool { return e.Name == name }); k >= 0 {
				before, found = r.Versions[j].Extract[k].Keep, true
				r.Versions[j].Extract = vm.WithKeep(r.Versions[j].Extract, name, keep)
			}
		}
		if !found {
			err = fmt.Errorf("the request does not take %s from its response any more", name)
			return
		}
		save = func() error {
			return s.app.backend.SaveRequest(flowi.RequestTarget{Collection: c.Manifest.ID, Request: r.ID}, r, false)
		}
	})
	if err != nil || save == nil {
		return before, err
	}
	if err := save(); err != nil { // off the actor: it writes the file
		if vm.IsDropsComments(err) {
			return before, errors.New("the request file has comments that saving would remove: open the request and set where the value is kept there")
		}
		return before, errors.New(vm.ErrorText(err))
	}
	s.app.actor.Do(s.app.workspace.Load)
	return before, nil
}

// SendAfter sends the request at producer and, when that passed, the one at node.
func (s *RequestService) SendAfter(producer, node string) error {
	if _, err := s.Open(producer); err != nil {
		return errors.New("the request that gives the value could not be opened: " + vm.ErrorText(err))
	}
	s.app.actor.Do(func() {
		p, ok := s.reqs[producer]
		if !ok {
			return
		}
		name := p.req.Draft().Name
		s.app.send.Send(p.req, vm.SendOptions{Hooks: vm.HooksAll, Then: func(passed bool) { // on the actor
			o, ok := s.reqs[node]
			switch {
			case !ok: // its tab was closed while the other one ran
			case !passed:
				s.app.emit("notice", Notice{Level: "error", Text: name + " did not pass, so " + o.req.Draft().Name + " was not sent. Open " + name + " to see its answer."})
			default:
				s.sendAsking(node, o, vm.HooksAll)
			}
		}})
	})
	return nil
}
