// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// ChainChoices is what the chain builder's dialog has decided so far; the plan is worked out again from it each time.
type ChainChoices struct {
	Picks    []ChainPick       `json:"picks"`    // where an input comes from, where the person chose
	Cleanups []string          `json:"cleanups"` // the cleanup requests to add, by path
	Extras   []string          `json:"extras"`   // related requests to send before the goal, by path (see relatedRequests)
	Inputs   map[string]string `json:"inputs"`   // what each value the flow asks for starts with
	Name     string            `json:"name"`     // the flow's name and path; "" for the one the builder suggests
}

// ChainPlan is the dialog's whole picture: the chain, the flow it would write and what stands in the way.
type ChainPlan struct {
	Chain          Chain  `json:"chain"`
	Collection     string `json:"collection"`
	CollectionName string `json:"collectionName"`
	Environment    string `json:"environment"` // where a run would send: the selected environment, "" when none
	Name           string `json:"name"`        // the flow's name and path as it would be written
	File           string `json:"file"`        // where it would be written, relative to the collection
	Source         string `json:"source"`      // the flow as it would be written, as the flow's code view shows it
	// Problems are what validation finds in the flow as it stands, and what the writer would refuse.
	Problems []string `json:"problems"`
	// Blocked is why the flow cannot be created yet, "" when it can.
	Blocked string `json:"blocked"`
}

// chainWorld is everything the plan reads, gathered so the plan itself is plain data.
type chainWorld struct {
	Collection model.Collection
	Links      PageLinks
	Environ    string
	HasShapes  bool // some response shape is stored: without any, every link is a blank
}

// chainWorldOf reads what the links are worked out from, as the Schemas tab does: the stored schemas, the responses
// stored with the requests as sent, what people decided, and the names an environment already gives.
func (s *CollectionService) chainWorldOf(collection, request string) (chainWorld, model.Request, error) {
	c, ok := s.collectionOf(model.ID(collection))
	if !ok {
		return chainWorld{}, model.Request{}, fmt.Errorf("collection %q is not in the workspace", collection)
	}
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return string(r.ID) == request })
	if i < 0 {
		return chainWorld{}, model.Request{}, fmt.Errorf("request %q is not in %s", request, c.Manifest.Name)
	}
	in := pageInput{Collection: c, Schemas: s.storedSchemas(c)}
	if records, err := s.app.backend.StoredRecords(c.Manifest.ID); err == nil {
		in.Records = records
	}
	if decisions, err := s.app.backend.LinkDecisions(c.Manifest.ID); err == nil {
		in.Decisions = decisions
	}
	in.Workspace = s.app.backend.Environments()
	if own, _, err := s.app.backend.CollectionEnvironments(c.Manifest.ID); err == nil {
		in.Own = own
	}
	links := linksOf(linksInput{Collection: c, Schemas: in.Schemas, Decisions: in.Decisions, Configured: configuredNames(in), Records: in.Records})
	w := chainWorld{Collection: c, Links: links, HasShapes: len(in.Schemas) > 0}
	s.app.actor.Do(func() { w.Environ = s.app.workspace.SelectedEnv() })
	return w, c.Requests[i], nil
}

// PlanChain works out the flow that reaches a request, from the links the Schemas tab shows, and what choices the
// dialog has made: which requests to send, where every input comes from, which steps change data, and the flow as it
// would be written. Nothing is written.
func (s *CollectionService) PlanChain(collection, request string, choices ChainChoices) (ChainPlan, error) {
	w, goal, err := s.chainWorldOf(collection, request)
	if err != nil {
		return ChainPlan{}, err
	}
	plan, _ := s.planChain(w, goal, choices)
	return plan, nil
}

// planChain is PlanChain over what was read, with the flow too.
func (s *CollectionService) planChain(w chainWorld, goal model.Request, choices ChainChoices) (ChainPlan, model.Flow) {
	c := w.Collection
	name := strings.TrimSpace(choices.Name)
	if name == "" {
		name = suggestedChainName(c, goal)
	}
	chain := walkChain(chainInput{Collection: c, Links: w.Links, Goal: goal.Path, Picks: choices.Picks, Cleanups: choices.Cleanups, Extras: choices.Extras, Defaults: choices.Inputs})
	if !w.HasShapes {
		chain.Notes = append(chain.Notes, "Flowi has seen no responses from this collection yet, so it cannot tell which request supplies a value. Send the requests once and it will.")
	}
	flow := chainFlow(c, chain, name)
	plan := ChainPlan{Chain: chain, Collection: string(c.Manifest.ID), CollectionName: c.Manifest.Name, Environment: w.Environ, Name: name, Problems: []string{}}
	switch {
	case chain.Choices > 0:
		plan.Blocked = "Choose where " + countWords(chain.Choices, "value comes", "values come") + " from first."
	case len(chain.Steps) == 0:
		plan.Blocked = "There is nothing to build: that request is not in the collection."
	}
	preview, err := s.app.backend.PreviewNewFlow(c.Manifest.ID, name, flow)
	if err != nil {
		plan.Blocked = cmp.Or(plan.Blocked, vm.ErrorText(err))
		return plan, flow
	}
	plan.File, plan.Source = preview.File, preview.Text.Flow
	for _, d := range preview.Problems {
		if d.Severity == diag.SeverityError || d.Severity == diag.SeverityWarning {
			msg, _ := diag.English().Message(d)
			plan.Problems = append(plan.Problems, msg)
		}
	}
	return plan, flow
}

// CreateChain writes the flow PlanChain shows, through the same writer every flow goes through, and opens it. A flow
// with an input still waiting for a choice, or a name already taken, is refused with the reason.
//
// The values the flow takes from earlier steps are written as `with` entries on the steps that read them, which makes
// each one a wired link (Schemas tab): a guess the person accepted here is a fact once the flow exists, so no separate
// link decision is written for it.
func (s *CollectionService) CreateChain(collection, request string, choices ChainChoices) error {
	w, goal, err := s.chainWorldOf(collection, request)
	if err != nil {
		return err
	}
	plan, flow := s.planChain(w, goal, choices)
	if plan.Blocked != "" {
		return errors.New(plan.Blocked)
	}
	s.app.actor.Do(func() {
		s.app.workspace.CreateFlowBuilt(w.Collection.Manifest.ID, plan.Name, flow,
			func(node string) { s.app.emit("open", node) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
	return nil
}

// chainFlow is the flow the chain stands for: a request step per request, in order, each with the values it takes from
// earlier steps (and from the flow's own inputs) as `with` entries.
func chainFlow(c model.Collection, chain Chain, name string) model.Flow {
	byPath := map[string]model.Request{}
	for _, r := range c.Requests {
		byPath[r.Path] = r
	}
	f := model.Flow{Meta: model.Meta{Name: name, Description: chainDescription(chain)}}
	for _, fi := range chain.FlowInputs {
		f.Inputs = append(f.Inputs, model.Input{Name: fi.Name, Default: fi.Default})
	}
	for _, step := range chain.Steps {
		r := byPath[step.Request]
		call := &model.RequestCall{Request: model.Ref{ID: r.ID, Path: r.Path}}
		for _, in := range step.Inputs {
			if in.Expr != "" {
				call.With = append(call.With, model.KeyValue{Key: in.Name, Value: in.Expr})
			}
		}
		f.Nodes = append(f.Nodes, model.Node{ID: step.ID, Type: "request", Request: call})
	}
	return f
}

// chainDescription says what the flow is for and where it came from, for whoever reads the file in git.
func chainDescription(chain Chain) string {
	ids := make([]string, 0, len(chain.Steps))
	for _, s := range chain.Steps {
		ids = append(ids, s.ID)
	}
	return "Reaches " + chain.Goal + ": " + strings.Join(ids, " → ") + ". Built by Flowi from the links between the requests."
}

// suggestedChainName is "reach-" and the request's last name, with a number after it when a flow has that name already.
func suggestedChainName(c model.Collection, goal model.Request) string {
	base := "reach-" + goal.Path[strings.LastIndex(goal.Path, "/")+1:]
	taken := func(n string) bool {
		return slices.ContainsFunc(c.Flows, func(f model.Flow) bool { return f.Path == n })
	}
	if !taken(base) {
		return base
	}
	for n := 2; ; n++ {
		if next := fmt.Sprintf("%s-%d", base, n); !taken(next) {
			return next
		}
	}
}
