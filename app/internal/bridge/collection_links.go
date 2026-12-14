// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// PageLinkSource is one place an input's value could come from: a body field of another request's response.
type PageLinkSource struct {
	From    string   `json:"from"` // the request
	Node    string   `json:"node"`
	Field   string   `json:"field"`  // $.id
	Type    string   `json:"type"`   // string or number
	Status  string   `json:"status"` // wired, confirmed or suggested
	Band    string   `json:"band"`   // strong, likely or weak, for a suggestion only
	Reasons []string `json:"reasons"`
	Flows   []string `json:"flows"` // for a wired one: the flows that feed it so
}

// PageLinkInput is one value a request reads that has to come from outside it, and where it could come from.
type PageLinkInput struct {
	Request    string           `json:"request"`
	Node       string           `json:"node"`
	Name       string           `json:"name"`
	Where      []string         `json:"where"` // url, query page, header X …
	State      string           `json:"state"`
	Candidates []PageLinkSource `json:"candidates"`
	Rejected   []PageLinkSource `json:"rejected"` // suggestions a person said no to, kept so the answer can be taken back
}

// PageLinkStale is a decision that no longer matches what the collection holds: the request, the input or the field it
// names is gone. It is kept, not dropped, so the person sees it.
type PageLinkStale struct {
	Request  string `json:"request"`
	Input    string `json:"input"`
	From     string `json:"from"`
	Field    string `json:"field"`
	Rejected bool   `json:"rejected"`
	Why      string `json:"why"`
}

// PageLinks is where the inputs of the requests could come from. Wired and confirmed are facts; suggested is a guess,
// and a guess feeds nothing: not a run, not an export, not a flow.
type PageLinks struct {
	Inputs []PageLinkInput `json:"inputs"`
	Stale  []PageLinkStale `json:"stale"`
}

// pageLinksOf is the Schemas tab's view of the links the analysis worked out. The chain builder's own fields (the typed
// value, the requests worth sending) stay with the analysis.
func pageLinksOf(l analysis.Links) PageLinks {
	out := PageLinks{Inputs: make([]PageLinkInput, 0, len(l.Inputs)), Stale: make([]PageLinkStale, 0, len(l.Stale))}
	for _, in := range l.Inputs {
		out.Inputs = append(out.Inputs, PageLinkInput{Request: in.Request, Node: in.Node, Name: in.Name, Where: in.Where, State: in.State,
			Candidates: pageLinkSourcesOf(in.Candidates), Rejected: pageLinkSourcesOf(in.Rejected)})
	}
	for _, s := range l.Stale {
		out.Stale = append(out.Stale, PageLinkStale{Request: s.Request, Input: s.Input, From: s.From, Field: s.Field, Rejected: s.Rejected, Why: s.Why})
	}
	return out
}

func pageLinkSourcesOf(in []analysis.LinkSource) []PageLinkSource {
	out := make([]PageLinkSource, 0, len(in))
	for _, s := range in {
		out = append(out, PageLinkSource{From: s.From, Node: s.Node, Field: s.Field, Type: s.Type, Status: s.Status, Band: s.Band, Reasons: s.Reasons, Flows: s.Flows})
	}
	return out
}

// linkDecisionsOf hands the people's decisions to the analysis.
func linkDecisionsOf(in []flowi.LinkDecision) []analysis.LinkDecision {
	out := make([]analysis.LinkDecision, 0, len(in))
	for _, d := range in {
		out = append(out, analysis.LinkDecision{Request: d.Request, Input: d.Input, From: d.From, Field: d.Field, Rejected: d.Rejected})
	}
	return out
}

// schemasWithLinks is the Schemas tab: what is stored, and where the inputs of the requests could come from.
func schemasWithLinks(in pageInput) PageSchemas {
	out := pageSchemasOf(analysis.InventoryOfSchemas(in.Collection, in.Schemas))
	out.Links = pageLinksOf(analysis.ComputeLinks(analysis.LinksInput{Collection: in.Collection, Schemas: in.Schemas, Decisions: linkDecisionsOf(in.Decisions), Configured: configuredNames(in), Records: in.Records}))
	return out
}

// configuredNames are the names an environment or the collection already gives a value: an input read under one of
// them needs no source.
func configuredNames(in pageInput) map[string]bool {
	out := map[string]bool{}
	for _, kv := range in.Collection.Manifest.Variables {
		out[kv.Key] = true
	}
	for _, envs := range [][]model.Environment{in.Workspace, in.Own, in.Collection.Environments} {
		for _, e := range envs {
			for _, v := range e.Vars {
				out[v.Name] = true
			}
		}
	}
	return out
}

// DecideLink records a person's word about where an input comes from: confirmed, or rejected so it is not suggested
// again. It changes nothing a run or an export does.
func (s *CollectionService) DecideLink(collection, request, input, from, field string, rejected bool) error {
	d := flowi.LinkDecision{Request: request, Input: input, From: from, Field: field, Rejected: rejected}
	if err := s.app.backend.DecideLink(model.ID(collection), d); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	return nil
}

// ForgetLinkDecision takes a decision back.
func (s *CollectionService) ForgetLinkDecision(collection, request, input, from, field string) error {
	d := flowi.LinkDecision{Request: request, Input: input, From: from, Field: field}
	if err := s.app.backend.ForgetLinkDecision(model.ID(collection), d); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	return nil
}
