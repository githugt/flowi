// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// ChainRelated is a request whose name says it belongs with the goal, offered as a step to add before it.
type ChainRelated struct {
	Request string `json:"request"` // the path
	Node    string `json:"node"`
	Name    string `json:"name"`
	Method  string `json:"method"`
	Role    string `json:"role"`   // create, read or update: what its name says it does to the resource
	Score   int    `json:"score"`  // how well the names match; the list is ordered by it
	Reason  string `json:"reason"` // "same resource: order"
	Chosen  bool   `json:"chosen"` // it is a step of the chain now
	Writes  bool   `json:"writes"` // sending it changes data
}

// relatedRequests names the requests the analysis finds to be about what the goal is about (analysis.RelatedRequests).
func relatedRequests(c model.Collection, goal model.Request, inChain map[string]bool, chosen []string) []ChainRelated {
	byPath := requestsByPath(c)
	out := []ChainRelated{}
	for _, rel := range analysis.RelatedRequests(c, goal, inChain, chosen, writesRule) {
		r := byPath[rel.Request]
		out = append(out, ChainRelated{Request: rel.Request, Node: analysis.RequestNode(c, r), Name: requestName(r), Method: vm.Verb(analysis.DefaultVersionOf(r)),
			Role: rel.Role, Score: rel.Score, Reason: rel.Reason, Chosen: rel.Chosen, Writes: rel.Writes})
	}
	return out
}
