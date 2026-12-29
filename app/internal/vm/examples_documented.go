// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// DocumentedResponse is how many examples a plan makes for one documented response.
type DocumentedResponse struct {
	Status int    `json:"status"`
	Label  string `json:"label"` // as an example chip shows it
	Tone   string `json:"tone"`
	Count  int    `json:"count"`
}

// DocumentedPlan is what "one per documented response" makes, or made: an example for each response the API
// description documents, from the description's own example values.
type DocumentedPlan struct {
	// Examples is how many files are written, for Requests requests.
	Examples int `json:"examples"`
	Requests int `json:"requests"`
	// Kept counts the documented responses that already have an example, which stays as it is.
	Kept int `json:"kept"`
	// NoRequest counts the operations the description has that no request stands for: nothing is made for them.
	NoRequest int `json:"noRequest"`
	// Responses lists the statuses the examples are for, lowest first.
	Responses []DocumentedResponse `json:"responses"`
	// Problems are the collections whose description could not be read, each in a sentence.
	Problems []string `json:"problems"`
	// Summary says what the plan makes ("31 examples for 14 requests") and Which the responses ("200 x14, 404 x8"); Done
	// is the sentence for after they were made. With nothing to make, all three say every documented response has one.
	Summary string `json:"summary"`
	Which   string `json:"which"`
	Done    string `json:"done"`
}

// maxWhich is how many responses Which names before it says how many more there are.
const maxWhich = 6

// describedCollection is a collection that kept API descriptions.
type describedCollection struct {
	id    model.ID
	name  string
	specs []string
}

// described lists the collections of the overview that kept at least one API description, in the overview's order.
func (e *Examples) described(rows []flowi.RequestExamples) []describedCollection {
	var out []describedCollection
	seen := map[model.ID]bool{}
	for _, r := range rows {
		id := r.Target.Collection
		if seen[id] {
			continue
		}
		seen[id] = true
		if specs := e.be.SpecNames(id); len(specs) > 0 {
			out = append(out, describedCollection{id: id, name: r.Collection, specs: specs})
		}
	}
	return out
}

// planDocumented plans the examples of every kept description, and says what they come to. A response two
// descriptions both document is counted once.
func (e *Examples) planDocumented() (DocumentedPlan, []flowi.SpecMock) {
	plan := DocumentedPlan{Responses: []DocumentedResponse{}, Problems: []string{}}
	var mocks []flowi.SpecMock
	k := ExampleKindOf(ShapeHTTP)
	counts := map[int]int{}
	requests := map[string]bool{}
	written := map[string]bool{}
	for _, c := range e.described(e.be.ExamplesOverview()) {
		for _, name := range c.specs {
			m, err := e.be.PlanMockExamples(c.id, name)
			if err != nil {
				plan.Problems = append(plan.Problems, fmt.Sprintf("%s: %v", c.name, err))
				continue
			}
			fresh := m.Examples[:0:0]
			for _, ex := range m.Examples {
				key := string(c.id) + "/" + ex.File
				if written[key] {
					continue
				}
				written[key] = true
				fresh = append(fresh, ex)
				counts[ex.Status]++
				requests[string(c.id)+"/"+ex.Request] = true
			}
			plan.Examples += len(fresh)
			plan.Kept += len(m.Kept)
			plan.NoRequest += len(m.NoRequest)
			mocks = append(mocks, m)
		}
	}
	plan.Requests = len(requests)
	for status := range counts {
		o := k.OutcomeOf(k.KeyOf(status, ""))
		plan.Responses = append(plan.Responses, DocumentedResponse{Status: status, Label: o.Label, Tone: o.Tone, Count: counts[status]})
	}
	slices.SortFunc(plan.Responses, func(a, b DocumentedResponse) int { return a.Status - b.Status })
	plan.Summary, plan.Which, plan.Done = documentedWords(plan)
	return plan, mocks
}

// documentedWords is the plan in words.
func documentedWords(p DocumentedPlan) (summary, which, done string) {
	if p.Examples == 0 {
		none := "Every documented response already has an example"
		return none, "", none + "."
	}
	var parts []string
	for i, r := range p.Responses {
		if i == maxWhich {
			parts = append(parts, fmt.Sprintf("and %d more", len(p.Responses)-maxWhich))
			break
		}
		parts = append(parts, fmt.Sprintf("%d \u00d7%d", r.Status, r.Count))
	}
	which = strings.Join(parts, ", ")
	summary = plural(p.Examples, "example") + " for " + plural(p.Requests, "request")
	return summary, which, "Made " + summary + " (" + which + ")."
}

// PlanDocumented says what one example per documented response would make, and writes nothing.
//
// Before: the replayer's "Generate the N missing" made one example per request, the lowest success, so there was no 400
// or 404 to serve and a description's own example values were not used.
func (e *Examples) PlanDocumented() DocumentedPlan {
	plan, _ := e.planDocumented()
	return plan
}

// GenerateDocumented makes an example for each response the descriptions document that has none yet, and says what it
// made. It plans again as it goes: what the window showed when the menu opened is not trusted.
func (e *Examples) GenerateDocumented() (DocumentedPlan, error) {
	plan, mocks := e.planDocumented()
	for _, m := range mocks {
		if err := e.be.ApplyMockExamples(m); err != nil {
			return DocumentedPlan{Responses: []DocumentedResponse{}, Problems: plan.Problems}, err
		}
	}
	return plan, nil
}
