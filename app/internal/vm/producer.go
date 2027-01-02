// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// Producer is a request whose response gives a value another request lacks.
type Producer struct {
	Request model.Request
	Version string // the one a send of it uses
	Keep    string // where it keeps the value now (model.Keep…); "" or model.KeepRequest is not seen by other requests
}

// Shared says whether other requests read the value once it was taken.
func (p Producer) Shared() bool { return p.Keep == model.KeepCollection || p.Keep == model.KeepGlobal }

// ProducerOf is the request of c, other than not, that takes name from its response. One that already keeps it for
// others is preferred to the first that takes it.
func ProducerOf(c model.Collection, name string, not model.ID) (Producer, bool) {
	var found Producer
	ok := false
	for _, r := range c.Requests {
		v, has := versionFor(r, "", "")
		if !has || r.ID == not {
			continue
		}
		i := slices.IndexFunc(v.Extract, func(e model.Extraction) bool { return e.Name == name })
		if i < 0 {
			continue
		}
		p := Producer{Request: r, Version: v.Label, Keep: v.Extract[i].Keep}
		if p.Shared() {
			return p, true
		}
		if !ok {
			found, ok = p, true
		}
	}
	return found, ok
}

// ProducerElsewhere looks outside the collection own for a request that takes name from its response, for a request
// that has no collection of its own yet (a draft). Only a value kept for every collection reaches it. A request that
// keeps it so already comes first, then the one sent last (recent is newest first), then the first found.
//
// Before: a new request reading {{token}} was never told which request gives it.
func ProducerElsewhere(cs []model.Collection, name string, own model.ID, recent []flowi.RequestTarget) (model.Collection, Producer, bool) {
	var (
		in    model.Collection
		found Producer
	)
	best := len(recent) + 1
	for _, c := range cs {
		if c.Manifest.ID == own {
			continue
		}
		for _, r := range c.Requests {
			v, has := versionFor(r, "", "")
			if !has {
				continue
			}
			i := slices.IndexFunc(v.Extract, func(e model.Extraction) bool { return e.Name == name })
			if i < 0 {
				continue
			}
			rank := slices.IndexFunc(recent, func(t flowi.RequestTarget) bool { return t.Collection == c.Manifest.ID && t.Request == r.ID })
			switch {
			case v.Extract[i].Keep == model.KeepGlobal:
				rank = -1
			case rank < 0:
				rank = len(recent)
			}
			if rank < best {
				in, found, best = c, Producer{Request: r, Version: v.Label, Keep: v.Extract[i].Keep}, rank
			}
		}
	}
	return in, found, best <= len(recent)
}

// WithKeep is the extractions with the one of name kept in keep.
func WithKeep(extract []model.Extraction, name, keep string) []model.Extraction {
	out := slices.Clone(extract)
	for i := range out {
		if out[i].Name == name {
			out[i].Keep = keep
		}
	}
	return out
}
