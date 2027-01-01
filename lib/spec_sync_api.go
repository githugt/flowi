// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"

	"github.com/githugt/flowi/lib/internal/specdiff"
	"github.com/githugt/flowi/lib/internal/specimpact"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
)

// A kept OpenAPI description is the API as it was when it was imported. When its owner publishes a newer one, Sync says
// what changed, which of those changes break a caller, and which requests and flows of the collection a change reaches,
// and prepares the re-import that brings the requests up to date. It writes nothing: the plan it returns is written by
// ApplySync once a person has looked at the changes and said yes.

// ErrSyncNotConfirmed is returned by ApplySync when it was not told that the changes were looked at.
var ErrSyncNotConfirmed = errors.New("a sync is only written once it is confirmed")

// Severities of a SpecChange.
const (
	SpecBreaking = specdiff.Breaking // a caller written for the old description can stop working
	SpecSafe     = specdiff.Safe     // it can keep working as it is
	SpecInfo     = specdiff.Info     // worth knowing, never a break: a deprecation
)

// SpecChange is one thing that differs between the kept description and the new one.
type SpecChange struct {
	Kind      string // "param_now_required", "response_field_removed", …
	Severity  string // SpecBreaking, SpecSafe or SpecInfo
	Operation string // "GET /pets/{id}"
	ID        string // the operationId, when there is one
	Part      string // operation, param, body, response or security
	Name      string // the parameter ("query:limit"), the response status or media
	Field     string // the body or response field, "items[].price"
	From, To  string // what it was and is, where that is one value
	Text      string // a sentence for a person
}

// SpecHit is one place in the collection a change reaches.
type SpecHit struct {
	Change    int // the index of the change in SpecSync.Changes
	Request   string
	RequestID model.ID
	Version   string
	// Flow, Node and Hook name the step that runs the request or reads its response; all empty when the request itself is
	// the one reached.
	Flow string
	Node string
	Hook string
	Via  string // how, in a sentence
	// Certain is false when what is written cannot say: a value is a {{template}}.
	Certain bool
}

// SpecSync is what bringing a kept description up to date would do. Nothing in it has been written.
type SpecSync struct {
	Name       string
	Collection model.ID
	// FromVersion and ToVersion are the info.version of the kept description and of the new one, as each writes it. Either
	// is "" when that description gives none, so a caller that shows "1.0 → 1.1" shows it only when both are known.
	FromVersion string
	ToVersion   string
	Changes     []SpecChange
	Breaking    int
	Safe        int
	Info        int
	Hits        []SpecHit
	// Requests and Flows are the paths of those a breaking change reaches, sorted.
	Requests []string
	Flows    []string
	// Plan is what ApplySync writes: the new description, and the requests updated from it with what was edited kept.
	Plan ImportPlan
}

// Title is the name of the description with its version, for a heading: "petstore 1.0 → 1.1" when the version changed,
// "petstore 1.0" when it did not, and only "petstore" when either description gives none, as an arrow from or to nothing
// says nothing.
func (s SpecSync) Title() string {
	switch {
	case s.FromVersion == "" || s.ToVersion == "":
		return s.Name
	case s.FromVersion == s.ToVersion:
		return s.Name + " " + s.FromVersion
	}
	return s.Name + " " + s.FromVersion + " → " + s.ToVersion
}

// Sync compares the kept description called name with next, a newer version of it, and says what that does to the
// collection's requests and flows. The kept overlays and the edits Flowi saved apply to both, so only what the new
// description itself changed is reported. An empty name is the only description the collection keeps. Either side can be
// a Swagger 2.0 description: it is converted in memory to compare, as the importer does, and nothing on disk changes.
func (fa Specs) Sync(collection model.ID, name string, next []byte) (SpecSync, error) {
	w := fa.w

	root, err := w.collectionRoot(collection)
	if err != nil {
		return SpecSync{}, err
	}
	kept, err := keptForImpact(root, name) // no name is the one the collection keeps
	if err != nil {
		return SpecSync{}, err
	}
	name = kept.Name
	m, err := w.keptMatch(collection, name)
	if err != nil {
		return SpecSync{}, err
	}
	oldData, err := m.overlaid(m.editActions())
	if err != nil {
		return SpecSync{}, err
	}
	newData, err := m.overlaidOn(next, m.editActions())
	if err != nil {
		return SpecSync{}, err
	}
	before, err := parseSurface(oldData, "the kept description")
	if err != nil {
		return SpecSync{}, err
	}
	after, err := parseSurface(newData, "the new description")
	if err != nil {
		return SpecSync{}, err
	}
	changes := specdiff.Diff(before, after)

	// The plan is the one Specs.PreviewUpdate makes, so what a sync writes is what updating the description writes.
	plan, err := fa.PreviewUpdate(collection, name, next)
	if err != nil {
		return SpecSync{}, err
	}

	w.mu.RLock()
	hits := specimpact.Find(w.collections, collection, changes)
	w.mu.RUnlock()

	out := SpecSync{Name: name, Collection: collection, Plan: plan, FromVersion: specdiff.Version(oldData), ToVersion: specdiff.Version(newData)}
	out.Breaking, out.Safe, out.Info = specdiff.Counts(changes)
	for _, c := range changes {
		out.Changes = append(out.Changes, SpecChange{Kind: c.Kind, Severity: c.Severity, Operation: c.Operation, ID: c.ID, Part: c.Part,
			Name: c.Name, Field: c.Field, From: c.From, To: c.To, Text: c.Text})
	}
	var breaking []specimpact.Hit
	for _, h := range hits {
		out.Hits = append(out.Hits, SpecHit{Change: h.Change, Request: h.Request, RequestID: h.RequestID, Version: h.Version,
			Flow: h.Flow, Node: h.Node, Hook: h.Hook, Via: h.Via, Certain: h.Certain})
		if changes[h.Change].Severity == specdiff.Breaking {
			breaking = append(breaking, h)
		}
	}
	out.Requests, out.Flows = specimpact.Requests(breaking), specimpact.Flows(breaking)
	return out, nil
}

func parseSurface(data []byte, what string) (specdiff.Surface, error) {
	converted, err := openapi.ToOpenAPI3(data) // a Swagger 2.0 description is compared as the OpenAPI 3 one the importer makes of it
	if err != nil {
		return specdiff.Surface{}, fmt.Errorf("%s: %w", what, err)
	}
	s, err := specdiff.Parse(converted)
	if err != nil {
		return specdiff.Surface{}, fmt.Errorf("%s: %w", what, err)
	}
	return s, nil
}

// ApplySync writes the plan of a sync: the new description is kept and the requests are brought up to date, keeping
// what a person edited in them. It needs confirmed to be true, which is how a caller says the changes were shown and
// accepted; without it nothing is written and the error is ErrSyncNotConfirmed.
func (fa Specs) ApplySync(s SpecSync, confirmed bool) error {
	if !confirmed {
		return ErrSyncNotConfirmed
	}
	return fa.w.Imports().Apply(s.Plan, ApplyOptions{Overwrite: true})
}
