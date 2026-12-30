// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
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
	Each     string            `json:"each"`     // run once for each row of this request, by path; "" for a single run
	Check    string            `json:"check"`    // what checks a change: a request by path, "none", or "" for the builder's pick
	Trigger  string            `json:"trigger"`  // what causes what is waited for: a request by path, "none", or ""
	Shape    string            `json:"shape"`    // how it runs: "" once, "pages" or "poll" (each is Each); see collection_chain_shapes.go
	Cover    string            `json:"cover"`    // what surrounds it: "", "child" (its parent first) or "lifecycle" (create, read, update, delete)
	PageIn   string            `json:"pageIn"`   // for pages: the input that says which page; "" for the builder's pick
	PageStop string            `json:"pageStop"` // for pages: the field of the answer that says it was the last; "none" to stop on an empty page, "" for the builder's pick
	PollOn   string            `json:"pollOn"`   // for poll: the field of the answer to look at; "" for the builder's pick
	PollIs   string            `json:"pollIs"`   // for poll: the value that means ready; "" for the builder's pick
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
	// Edits are the requests Create changes besides writing the flow: a value typed into one is read by name instead.
	Edits []ChainEdit `json:"edits"`
}

// chainWorld is everything the plan reads, gathered so the plan itself is plain data.
type chainWorld struct {
	Collection model.Collection
	Links      analysis.Links
	Environ    string
	Facts      analysis.Facts
	Configured map[string]bool // names an environment or the collection already gives a value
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
	configured := configuredNames(in)
	decisions := linkDecisionsOf(in.Decisions)
	links := analysis.ComputeLinks(analysis.LinksInput{Collection: c, Schemas: in.Schemas, Decisions: decisions, Configured: configured, Records: in.Records})
	facts := analysis.FactsOf(c, in.Schemas, in.Records, s.learned.of(c.Manifest.ID))
	w := chainWorld{Collection: c, Links: analysis.WithTypedInputs(c, links, facts, decisions, configured, writesRule), Facts: facts, Configured: configured}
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
	chain := chainOf(w, goal, choices)
	flow := chainFlow(c, chain, name)
	plan := ChainPlan{Chain: chain, Collection: string(c.Manifest.ID), CollectionName: c.Manifest.Name, Environment: w.Environ, Name: name, Problems: []string{}, Edits: chainEdits(w, chain)}
	switch {
	case chain.Choices > 0:
		plan.Blocked = choicesLeft(chain)
	case len(chain.Steps) == 0:
		plan.Blocked = "There is nothing to build: that request is not in the collection."
	default:
		plan.Blocked = editsBlocked(plan.Edits)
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
	edits := make([]vm.RequestEdit, len(plan.Edits))
	for i, e := range plan.Edits {
		edits[i] = e.edit
	}
	s.app.actor.Do(func() {
		s.app.workspace.CreateFlowBuilt(w.Collection.Manifest.ID, plan.Name, flow, edits,
			func(node string) { s.app.emit("open", node) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
	return nil
}

// chainFlow is the flow the chain stands for: a request step per request, in order, each with the values it takes from
// earlier steps (and from the flow's own inputs) as `with` entries. A token typed into a header is replaced by the
// step's own header. The steps that run for each row go into a batch over the rows.
//
// A cleanup is a Clean up step right after what it reads, so the run removes what was made when it ends, passed or
// not, and the resource ledger lists what it could not remove.
//
// Before: a cleanup was one more request step at the end. A step that failed on the way skipped it, and the ledger
// never heard of what was left behind.
func chainFlow(c model.Collection, chain Chain, name string) model.Flow {
	return buildChain(c, chain, name, true)
}

// buildChain is chainFlow; with cleanupSteps false a cleanup stays a request step where the chain has it, which a try
// needs: it shows each one's result and can send them alone after a failure.
func buildChain(c model.Collection, chain Chain, name string, cleanupSteps bool) model.Flow {
	byPath := requestsByPath(c)
	f := model.Flow{Meta: model.Meta{Name: name, Description: chainDescription(chain)}}
	for _, fi := range chain.FlowInputs {
		f.Inputs = append(f.Inputs, model.Input{Name: fi.Name, Default: fi.Default})
	}
	var after map[string][]model.Node
	var loop []model.Node
	if cleanupSteps {
		after = cleanupsAfter(byPath, chain)
		loop = after[loopStart]
	}
	ids := map[string]bool{}
	eachID := ""
	for _, step := range chain.Steps {
		ids[step.ID] = true
		if step.Request == chain.Each && !step.Listen {
			eachID = step.ID
		}
		if cleanupSteps && step.Cleanup {
			continue // placed after the step it reads
		}
		node := chainNode(byPath[step.Request], step)
		switch {
		case step.Loop:
			loop = append(loop, node)
		case step.Page && chain.Pages != nil:
			f.Nodes = append(f.Nodes, pagesNodes(pagesSpecOf(chain), node, ids)...)
		case step.Poll && chain.Poll != nil:
			f.Nodes = append(f.Nodes, pollNode(pollSpec{Request: chain.Poll.Request, Field: chain.Poll.Field, Value: chain.Poll.Value}, node, ids))
		default:
			f.Nodes = append(f.Nodes, node)
		}
		if step.Loop {
			loop = append(loop, after[step.ID]...)
		} else {
			f.Nodes = append(f.Nodes, after[step.ID]...)
		}
	}
	if len(loop) > 0 {
		over := "{{nodes." + eachID + "." + bodyExpr(chain.eachList) + "}}"
		f.Nodes = append(f.Nodes, model.Node{ID: chainID("each_row", ids), Type: "batch", Params: []model.Field{{Key: "over", Value: over}}, Body: loop})
	}
	return f
}

func chainNode(r model.Request, step ChainStep) model.Node {
	call := &model.RequestCall{Request: model.Ref{ID: r.ID, Path: r.Path}}
	switch {
	case step.Listen:
		call.Open, call.Listen = step.Over, true
	case step.Over != "":
		call.Over, call.Close = step.Over, true
	}
	for _, in := range step.Inputs {
		if in.Expr == "" || keepsTyped(in) {
			continue
		}
		if in.Token {
			call.Headers = append(call.Headers, model.KeyValue{Key: "Authorization", Value: in.typed.Scheme + " " + in.Expr})
			continue
		}
		call.With = append(call.With, model.KeyValue{Key: in.Name, Value: in.Expr})
	}
	return model.Node{ID: step.ID, Type: "request", Request: call}
}

// loopStart is where cleanupsAfter puts a removal that runs for each row and reads nothing a step in the loop made.
const loopStart = ""

// cleanupsAfter is the chain's cleanups as Clean up steps, by the id of the step each one follows: the latest of the
// step whose write it undoes and the steps it reads. A step registers its removal as soon as it can, so a later
// failure does not lose it. Those after one step are in reverse chain order, as a run removes the last registered first.
func cleanupsAfter(byPath map[string]model.Request, chain Chain) map[string][]model.Node {
	out := map[string][]model.Node{}
	for _, step := range chain.Steps {
		if !step.Cleanup {
			continue
		}
		reads := map[string]bool{}
		perRow := false
		for _, in := range step.Inputs {
			switch in.Chosen.Kind {
			case chainFromStep:
				reads[in.Chosen.From] = true
			case chainFromRow:
				perRow = true
			}
		}
		anchor, inLoop := loopStart, false
		for _, s := range chain.Steps {
			if !s.Cleanup && (s.ID == step.Undoes || reads[s.Request]) {
				anchor, inLoop = s.ID, s.Loop
			}
		}
		if perRow && !inLoop {
			anchor = loopStart
		}
		out[anchor] = append([]model.Node{cleanupNode(byPath[step.Request], step)}, out[anchor]...)
	}
	return out
}

// cleanupNode is the Clean up step for a cleanup of the chain: the same values and headers a request step would send.
func cleanupNode(r model.Request, step ChainStep) model.Node {
	call := chainNode(r, step).Request
	n := model.Node{ID: step.ID, Type: "cleanup", Params: []model.Field{{Key: "request", Value: r.Path}}}
	for _, p := range []struct {
		key  string
		rows []model.KeyValue
	}{{"with", call.With}, {"headers", call.Headers}} {
		if len(p.rows) == 0 {
			continue
		}
		fields := make([]model.Field, len(p.rows))
		for i, kv := range p.rows {
			fields[i] = model.Field{Key: kv.Key, Value: kv.Value}
		}
		n.Params = append(n.Params, model.Field{Key: p.key, Value: fields})
	}
	return n
}

// keepsTyped says an input stays as the request has it written, so the flow says nothing about it.
func keepsTyped(in ChainInput) bool {
	return in.typed != nil && in.Chosen.Kind == chainFromLiteral && (in.Value == in.typed.Literal || in.Value == "")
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
