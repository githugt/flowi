// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"unicode"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// The chain builder walks the links the Schemas tab already works out (linksOf) back from a request: to send it the
// request needs values (an id, a token), other requests' responses can supply them, and those requests need values in
// turn. The result is the ordered list of requests to send, with where each input of each one comes from.
//
// Before: the knowledge of where an input comes from fed nothing. Reaching a request that needs an order id meant
// sending login, then create-order, copying the id into a variable by hand, and only then sending it.

// The kinds of source an input of a step can have.
const (
	chainFromStep    = "step"    // a field of an earlier step's response
	chainFromFlow    = "flow"    // a value the flow asks for, with a default
	chainFromLiteral = "literal" // a value typed in
	chainFromRow     = "row"     // a column of the row the run is on (see Chain.Each)
	chainFromPage    = "page"    // the page the walk through the pages is on (see Chain.Pages)
)

// maxChainSteps bounds the walk. A collection whose links lead through more requests than this is not a chain a person
// reads in a dialog, and the bound keeps a link graph with many cycles from running long.
const maxChainSteps = 24

// ChainPick is a person's choice of where one input of one step comes from. Without one, the walk picks (see
// defaultSource).
type ChainPick struct {
	Request string `json:"request"` // the path of the request that reads the input
	Input   string `json:"input"`
	Source  string `json:"source"` // step, row, flow or literal
	From    string `json:"from"`   // for step: the request whose response supplies it, by path
	Field   string `json:"field"`  // for step: the body field, as $.a.b; for row: the column
	Value   string `json:"value"`  // for literal: what is written into the flow
}

// ChainSource is one place an input of a step can take its value from.
type ChainSource struct {
	Key     string   `json:"key"` // tells the options of an input apart: "step|orders/create|$.id", "flow", "literal"
	Kind    string   `json:"kind"`
	From    string   `json:"from"` // for step: the request, by path
	Node    string   `json:"node"` // for step: the tree row that opens it
	Field   string   `json:"field"`
	Status  string   `json:"status"` // for step: wired, confirmed, seen, suggested, assumed or unseen
	Name    string   `json:"name"`   // for step and row: the request's name
	How     string   `json:"how"`    // for step: make, find or sign
	Band    string   `json:"band"`   // for a suggestion: strong, likely or weak
	Reasons []string `json:"reasons"`
}

// ChainInput is one value a step reads and where the chain gets it from.
type ChainInput struct {
	Name    string        `json:"name"`
	Where   []string      `json:"where"`
	State   string        `json:"state"`   // what the links say about it as a whole: wired, confirmed, suggested, ambiguous, disagree, nothing
	Options []ChainSource `json:"options"` // every source that can be chosen: the real candidates, then the flow and a typed value
	Chosen  ChainSource   `json:"chosen"`  // Kind is "" while the input waits for a choice
	Choose  bool          `json:"choose"`  // several sources fit and none is a fact: the person decides, nothing is picked for them
	Guess   bool          `json:"guess"`   // the chosen source is a suggestion from names and shapes, not a fact
	Value   string        `json:"value"`   // for a typed value
	Expr    string        `json:"expr"`    // what the flow writes for it ({{nodes.create.body.id}}); "" while it waits for a choice
	Typed   string        `json:"typed"`   // the value typed into the request, "" for one read by name; a token is masked
	Token   bool          `json:"token"`   // it is a bearer token: the flow sets the header on its own step
	Unseen  []ChainOption `json:"unseen"`  // requests that could supply it once they have been sent
	typed   *analysis.TypedInput
	follows bool // it takes whatever an earlier step's input takes, so it is not a choice of its own
}

// ChainStep is one request of the chain.
type ChainStep struct {
	ID      string       `json:"id"` // the step's id in the flow; safe to use in {{nodes.<id>.…}}
	Request string       `json:"request"`
	Node    string       `json:"node"`
	Name    string       `json:"name"`
	Method  string       `json:"method"`
	Writes  string       `json:"writes"` // how it changes data ("POST"), "" for a read
	Goal    bool         `json:"goal"`
	Extra   bool         `json:"extra"`   // a related request the person added before the goal (see relatedRequests)
	Cleanup bool         `json:"cleanup"` // a step added after the goal to undo what an earlier one wrote
	Undoes  string       `json:"undoes"`  // for a cleanup: the id of the step whose write it undoes
	Inputs  []ChainInput `json:"inputs"`
	Role    string       `json:"role"`   // what the step is for, in words: "Sign in", "Find an order", "Check it"
	Loop    bool         `json:"loop"`   // it runs once for each row
	Poll    bool         `json:"poll"`   // it is asked again until what it returns says ready (see Chain.Poll)
	Page    bool         `json:"page"`   // it is asked for page after page (see Chain.Pages)
	After   bool         `json:"after"`  // a step after the goal that the person's choice of cover added (see ChainChoices.Cover)
	Listen  bool         `json:"listen"` // it only starts listening; a later step waits on the same connection
	Over    string       `json:"over"`   // the connection a listening step opens and its waiting step reads
}

// ChainFlowInput is a value no request can supply, which the flow asks for and gives a default.
type ChainFlowInput struct {
	Name    string   `json:"name"`
	Steps   []string `json:"steps"`   // the requests that read it
	Default string   `json:"default"` // what a run starts with
}

// ChainCleanup is a request that could undo what a step of the chain writes: it reads the id that step's response
// makes.
type ChainCleanup struct {
	Request string `json:"request"`
	Node    string `json:"node"`
	Method  string `json:"method"`
	Undoes  string `json:"undoes"`  // the request whose write it undoes, by path
	Chosen  bool   `json:"chosen"`  // it is in the chain now
	Reasons string `json:"reasons"` // why it fits: which input reads what the writer makes
}

// Chain is the request to reach and what it takes to reach it.
type Chain struct {
	Goal       string           `json:"goal"` // the path of the request to reach
	Steps      []ChainStep      `json:"steps"`
	FlowInputs []ChainFlowInput `json:"flowInputs"`
	Cleanups   []ChainCleanup   `json:"cleanups"`
	Related    []ChainRelated   `json:"related"` // requests whose names say they belong with the goal, to add as steps before it
	Writes     []string         `json:"writes"`  // the ids of the steps that change data (the cleanup steps too)
	Guesses    int              `json:"guesses"` // inputs fed from a suggestion
	Choices    int              `json:"choices"` // inputs that wait for a choice: a flow cannot be written until there are none
	Notes      []string         `json:"notes"`
	Kind       string           `json:"kind"`     // what the goal is for: look, change or wait
	Checks     []ChainOption    `json:"checks"`   // for a change: requests that could check it
	Triggers   []ChainOption    `json:"triggers"` // for a wait: requests that could cause what is waited for
	Rows       []ChainOption    `json:"rows"`     // requests whose rows the chain could run once for
	Each       string           `json:"each"`     // the request whose rows it runs once for, "" for a single run
	Shapes     []ChainShape     `json:"shapes"`   // the ways to lay the flow out that this request suggests, best first (collection_chain_shapes.go)
	Pages      *ChainPages      `json:"pages"`    // for the walk through pages: what it asks and when it stops
	Poll       *ChainPoll       `json:"poll"`     // for the wait until ready: what it looks at and what it waits for
	eachList   string           // the field of its response that holds the rows: $.rows
	pagesList  string           // for the walk through pages: the field of the answer that holds the rows
}

// chainInput is what the walk works from.
type chainInput struct {
	Collection model.Collection
	Links      analysis.Links
	Goal       string // the path of the request to reach
	Picks      []ChainPick
	Cleanups   []string          // the paths of the cleanup requests the person chose
	Extras     []string          // the paths of related requests the person added to send before the goal, whatever the links say
	Defaults   map[string]string // what the flow's inputs start with, by name
	Each       string            // the request whose rows the chain runs once for, "" for a single run
	EachList   string            // the field of its response that holds the rows
	Columns    []string          // what each row has
	Trigger    string            // for a goal that waits: the request that causes what it waits for
	Check      string            // the request that checks the goal, sent after it
	Before     []string          // requests a surrounding shape sends before the goal: its parent, or the create of a whole life
	After      []string          // requests sent after the check, in this order (the update of a whole life)
	CleanAll   bool              // every cleanup the chain offers is added
	Poll       *pollSpec         // the check is asked until it says ready
	Pages      *pagesSpec        // the goal is asked for page after page
}

// chainWalk is the state of one walk.
type chainWalk struct {
	in      chainInput
	byPath  map[string]model.Request
	inputs  map[string][]analysis.LinkInput // request path → what it reads
	steps   map[string]*ChainStep
	order   []string
	stack   []string
	capped  bool
	flowIns map[string]*ChainFlowInput
	flowSeq []string
	// tokenURLs are the addresses the collection's own OAuth 2.0 authentications fetch their tokens from: a request
	// sent there is a token source the app already knows, so it signs in and writes no data.
	tokenURLs map[string]bool
}

// walkChain works out the requests to send, in order, to reach in.Goal, and where every input of every one comes from.
//
// For each input it takes the sources the links name. A source that is a fact (a flow already feeds it from there, or a
// person confirmed it) is used. Suggestions are used when one is clearly best and not weak. Where several facts or
// several equally good suggestions fit, nothing is picked: the input is a choice for the person, and the chain stays
// short of it until they make it. An input nothing supplies becomes a value the flow asks for. A request that is
// already on the way back is never offered as a source, so the chain cannot loop.
func walkChain(in chainInput) Chain {
	w := &chainWalk{in: in, byPath: map[string]model.Request{}, inputs: map[string][]analysis.LinkInput{}, steps: map[string]*ChainStep{}, flowIns: map[string]*ChainFlowInput{}}
	for _, r := range in.Collection.Requests {
		w.byPath[r.Path] = r
	}
	for _, li := range in.Links.Inputs {
		w.inputs[li.Request] = append(w.inputs[li.Request], li)
	}
	w.tokenURLs = analysis.OAuthTokenURLs(in.Collection)
	out := Chain{Goal: in.Goal, Steps: []ChainStep{}, FlowInputs: []ChainFlowInput{}, Cleanups: []ChainCleanup{}, Related: []ChainRelated{}, Writes: []string{}, Notes: []string{}}
	if _, ok := w.byPath[in.Goal]; !ok {
		out.Notes = append(out.Notes, "that request is not in the collection")
		return out
	}
	// The related requests the person added go first, each after what it needs itself. The goal is on the stack while
	// they are placed, so none of them takes the goal as a source and pulls it in ahead of itself.
	extras := analysis.OrderedExtras(in.Collection, in.Goal, in.Extras)
	w.stack = []string{in.Goal}
	for _, path := range extras {
		w.visit(path)
		if st, ok := w.steps[path]; ok {
			st.Extra = true
		}
	}
	for _, path := range in.Before {
		w.visit(path)
	}
	if in.Each != "" {
		w.visit(in.Each)
	}
	if in.Trigger != "" {
		w.visit(in.Trigger)
	}
	w.stack = nil
	if in.Trigger != "" {
		w.placeFollowing(in.Goal, in.Trigger)
	} else {
		w.visit(in.Goal)
	}
	if in.Check != "" {
		w.placeFollowing(in.Check, in.Goal)
		if st, ok := w.steps[in.Check]; ok && in.Poll != nil {
			st.Poll = true
		}
	}
	prev := in.Goal
	if in.Check != "" {
		prev = in.Check
	}
	for _, path := range in.After {
		w.placeFollowing(path, prev)
		if st, ok := w.steps[path]; ok {
			st.After = true
		}
		prev = path
	}
	ids := w.assignIDs()
	w.pageInputStep()
	w.addCleanups(&out, ids)
	for _, path := range w.order {
		out.Steps = append(out.Steps, *w.steps[path])
	}
	w.finish(&out, ids)
	inChain := map[string]bool{}
	for _, st := range out.Steps {
		inChain[st.Request] = true
	}
	out.Related = relatedRequests(in.Collection, w.byPath[in.Goal], inChain, extras)
	out.Each, out.eachList = in.Each, in.EachList
	w.arrange(&out)
	if w.capped {
		out.Notes = append(out.Notes, "The chain is cut short: it would take more than "+strconv.Itoa(maxChainSteps)+" requests to reach this one.")
	}
	return out
}

// visit places a request after everything that supplies its inputs: sources first, the request last.
func (w *chainWalk) visit(path string) {
	if _, done := w.steps[path]; done {
		return
	}
	if len(w.steps) >= maxChainSteps {
		w.capped = true
		return
	}
	r := w.byPath[path]
	step := &ChainStep{Request: path, Node: analysis.RequestNode(w.in.Collection, r), Name: requestName(r), Method: vm.Verb(analysis.DefaultVersionOf(r)), Inputs: []ChainInput{}, Goal: path == w.in.Goal}
	step.Writes = writesOf(r, w.tokenURLs)
	w.steps[path] = step // placed before its sources are visited, so a source that reads the same request is seen as a loop
	w.stack = append(w.stack, path)
	for _, li := range sortedInputs(w.inputs[path]) {
		ci := w.resolve(path, li, false)
		if ci.Chosen.Kind == chainFromStep {
			w.visit(ci.Chosen.From)
			if _, placed := w.steps[ci.Chosen.From]; !placed { // the walk was cut short before it: the flow asks for the value
				ci.Chosen, ci.Guess = ChainSource{Key: chainFromFlow, Kind: chainFromFlow, Reasons: []string{}}, false
			}
		}
		step.Inputs = append(step.Inputs, ci)
	}
	w.stack = w.stack[:len(w.stack)-1]
	w.order = append(w.order, path)
}

// resolve says where one input of one step comes from. inChainOnly limits the sources to requests already in the
// chain, for a cleanup step that must not pull new requests in, and that makes nothing another one could read.
func (w *chainWalk) resolve(request string, li analysis.LinkInput, inChainOnly bool) ChainInput {
	ci := ChainInput{Name: li.Name, Where: li.Where, State: li.State, Options: []ChainSource{}, Unseen: []ChainOption{}, typed: li.Typed}
	if li.Typed != nil {
		ci.Typed, ci.Token = li.Typed.Literal, li.Typed.Token
		if ci.Token {
			ci.Typed = maskedValue // a token typed into a header is a credential: it is never sent to the window
		}
	}
	for _, p := range li.Unseen {
		if r, ok := w.byPath[p]; ok && w.offers(request, analysis.LinkSource{From: p}, inChainOnly) {
			ci.Unseen = append(ci.Unseen, chainOption(w.in.Collection, r))
		}
	}
	ci.Options = append(ci.Options, w.rowOptions(request, li)...)
	for _, c := range li.Candidates {
		if !w.offers(request, c, inChainOnly) {
			continue
		}
		ci.Options = append(ci.Options, ChainSource{Key: stepKey(c.From, c.Field), Kind: chainFromStep, From: c.From, Node: c.Node, Field: c.Field, Status: c.Status, Band: c.Band, Reasons: c.Reasons,
			Name: requestName(w.byPath[c.From]), How: c.How})
	}
	ci.Options = append(ci.Options, ChainSource{Key: chainFromFlow, Kind: chainFromFlow, Reasons: []string{}}, ChainSource{Key: chainFromLiteral, Kind: chainFromLiteral, Reasons: []string{}})
	pick, picked := w.pickFor(request, li.Name)
	switch {
	case picked && pick.Source == chainFromLiteral:
		ci.Chosen, ci.Value = ChainSource{Key: chainFromLiteral, Kind: chainFromLiteral, Reasons: []string{}}, pick.Value
		if ci.Value == "" && li.Typed != nil && !li.Typed.Token {
			ci.Value = li.Typed.Literal
		}
	case picked && pick.Source == chainFromFlow:
		ci.Chosen = ChainSource{Key: chainFromFlow, Kind: chainFromFlow, Reasons: []string{}}
	case picked && pick.Source == chainFromStep && w.optionOf(ci.Options, pick) >= 0:
		ci.Chosen = ci.Options[w.optionOf(ci.Options, pick)]
	case picked && pick.Source == chainFromRow && slices.ContainsFunc(ci.Options, func(o ChainSource) bool { return o.Kind == chainFromRow && o.Field == pick.Field }):
		ci.Chosen = ci.Options[slices.IndexFunc(ci.Options, func(o ChainSource) bool { return o.Kind == chainFromRow && o.Field == pick.Field })]
	default:
		w.preselect(request, li, &ci)
	}
	ci.Guess = ci.Chosen.Kind == chainFromStep && ci.Chosen.Status == analysis.LinkSuggested
	return ci
}

// offers says whether a candidate can be a source of the request's input: not the request itself, not one that is
// already on the way back to the goal (it would loop), and, for a cleanup, not one that is not in the chain.
func (w *chainWalk) offers(request string, c analysis.LinkSource, inChainOnly bool) bool {
	if _, ok := w.byPath[c.From]; !ok || c.From == request || slices.Contains(w.stack, c.From) {
		return false
	}
	if inChainOnly {
		step, in := w.steps[c.From]
		return in && !step.Cleanup
	}
	return true
}

func (w *chainWalk) pickFor(request, input string) (ChainPick, bool) {
	i := slices.IndexFunc(w.in.Picks, func(p ChainPick) bool { return p.Request == request && p.Input == input })
	if i < 0 {
		return ChainPick{}, false
	}
	return w.in.Picks[i], true
}

func (w *chainWalk) optionOf(options []ChainSource, p ChainPick) int {
	return slices.IndexFunc(options, func(o ChainSource) bool { return o.Kind == chainFromStep && o.From == p.From && o.Field == p.Field })
}

// defaultSource is what an input takes when the person has not chosen. Facts (wired by a flow, confirmed by a person)
// come first: one is used, and several different ones are a choice. Then suggestions: the best is used when nothing
// else fits about as well and it is not weak (a weak one rests on a common name such as id alone); when several fit,
// it is a choice. With nothing left, the flow asks for the value.
func defaultSource(state string, options []ChainSource) (src ChainSource, choose bool) {
	var facts, guesses []ChainSource
	for _, o := range options {
		switch {
		case o.Kind == chainFromStep && (o.Status == analysis.LinkWired || o.Status == analysis.LinkConfirmed):
			facts = append(facts, o)
		case o.Kind == chainFromStep:
			guesses = append(guesses, o)
		}
	}
	switch {
	case len(facts) == 1:
		return facts[0], false
	case len(facts) > 1:
		return ChainSource{}, true
	case len(guesses) > 0 && state == analysis.InputAmbiguous:
		return ChainSource{}, true
	case len(guesses) > 0 && guesses[0].Band != "weak":
		return guesses[0], false
	}
	return ChainSource{Key: chainFromFlow, Kind: chainFromFlow, Reasons: []string{}}, false
}

// assignIDs gives every step an id that a template can read ({{nodes.create_order.body.id}}: a hyphen would be read as
// a minus), different from every other.
func (w *chainWalk) assignIDs() map[string]string {
	ids := map[string]string{}
	taken := map[string]bool{}
	for _, path := range w.order {
		id := chainID(path, taken)
		taken[id] = true
		ids[path] = id
		w.steps[path].ID = id
	}
	return ids
}

// addCleanups offers, for each step that writes, the requests that delete what it makes, and adds the ones the person
// chose after the goal, last write undone first.
func (w *chainWalk) addCleanups(out *Chain, ids map[string]string) {
	var chosen []ChainCleanup
	for _, path := range w.order {
		writer := w.steps[path]
		if writer.Writes == "" || writer.Method == "DELETE" {
			continue
		}
		for _, c := range w.cleanupsFor(path) {
			c.Chosen = w.in.CleanAll || slices.Contains(w.in.Cleanups, c.Request)
			if _, inChain := w.steps[c.Request]; inChain && !c.Chosen {
				continue // already a step of the chain (the goal itself, say): nothing to offer
			}
			if slices.ContainsFunc(out.Cleanups, func(o ChainCleanup) bool { return o.Request == c.Request }) {
				continue // it undoes two writes: offered once
			}
			out.Cleanups = append(out.Cleanups, c)
			if c.Chosen {
				chosen = append(chosen, c)
			}
		}
	}
	for i := len(chosen) - 1; i >= 0; i-- {
		w.placeCleanup(chosen[i], ids)
	}
}

// cleanupsFor lists the DELETE requests that read, in their URL, something the request at path makes. A fact and a
// guess are both offered: the person chooses whether to add the step.
func (w *chainWalk) cleanupsFor(writer string) []ChainCleanup {
	var out []ChainCleanup
	for _, r := range w.in.Collection.Requests {
		if r.Path == writer || analysis.MethodOf(r) != "DELETE" {
			continue
		}
		for _, li := range w.inputs[r.Path] {
			// Only an input in the URL names the thing deleted. A token the writer made (login's) feeds the delete as
			// well, and deleting does not undo signing in.
			if !slices.Contains(li.Where, "url") {
				continue
			}
			i := slices.IndexFunc(li.Candidates, func(c analysis.LinkSource) bool { return c.From == writer })
			if i < 0 {
				continue
			}
			c := li.Candidates[i]
			out = append(out, ChainCleanup{Request: r.Path, Node: analysis.RequestNode(w.in.Collection, r), Method: analysis.MethodOf(r), Undoes: writer,
				Reasons: "it reads " + li.Name + ", which " + writer + " returns as " + fieldWords(c.Field)})
			break
		}
	}
	return out
}

// placeCleanup adds a cleanup request as a step. Its inputs may come only from steps the chain already has, from the
// flow or from a typed value: a cleanup must not send a request of its own.
func (w *chainWalk) placeCleanup(c ChainCleanup, ids map[string]string) {
	if _, in := w.steps[c.Request]; in {
		return
	}
	r := w.byPath[c.Request]
	step := &ChainStep{Request: c.Request, Node: c.Node, Name: requestName(r), Method: c.Method, Writes: writesOf(r, w.tokenURLs), Cleanup: true, Inputs: []ChainInput{}}
	step.ID = chainID(c.Request, takenIDs(ids))
	ids[c.Request] = step.ID
	step.Undoes = ids[c.Undoes]
	w.steps[c.Request] = step
	for _, li := range sortedInputs(w.inputs[c.Request]) {
		ci := w.resolve(c.Request, li, true)
		if _, picked := w.pickFor(c.Request, li.Name); !picked {
			undoneFirst(&ci, li, c.Undoes)
		}
		step.Inputs = append(step.Inputs, ci)
	}
	w.order = append(w.order, c.Request)
}

// undoneFirst makes the step a cleanup undoes the source of what it removes, when the person has not picked one: the
// cleanup was offered because it reads that from there, so it is not a question. For an input in the URL, which names
// the thing removed, this beats the flow's own input or a typed value; when another step is a known source and the
// link to the undone step is only a weak guess, the person is asked.
//
// Before: with a weak link the removal took the flow's input, whose default is the sample id typed in the request, and
// removed that record instead of the one the run had made.
func undoneFirst(ci *ChainInput, li analysis.LinkInput, writer string) {
	i := slices.IndexFunc(ci.Options, func(o ChainSource) bool { return o.Kind == chainFromStep && o.From == writer })
	names := slices.Contains(li.Where, "url") && !ci.Token
	if i < 0 || !ci.Choose && (!names || ci.Chosen.From == writer) {
		return
	}
	known := ci.Chosen.Kind == chainFromStep && (ci.Chosen.Status == analysis.LinkWired || ci.Chosen.Status == analysis.LinkConfirmed)
	if !ci.Choose && known && ci.Options[i].Band == "weak" {
		ci.Chosen, ci.Choose, ci.Guess = ChainSource{}, true, false
		return
	}
	ci.Chosen, ci.Choose = ci.Options[i], false
	ci.Guess = ci.Chosen.Status == analysis.LinkSuggested
}

func takenIDs(ids map[string]string) map[string]bool {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// finish writes each input's expression, now that every step has its id, and totals what the dialog counts.
func (w *chainWalk) finish(out *Chain, ids map[string]string) {
	for si := range out.Steps {
		step := &out.Steps[si]
		for ii := range step.Inputs {
			in := &step.Inputs[ii]
			switch in.Chosen.Kind {
			case chainFromStep:
				in.Expr = "{{" + fieldExpr(ids[in.Chosen.From], in.Chosen.Field) + "}}"
			case chainFromFlow:
				in.Expr = "{{inputs." + in.Name + "}}"
				fallback := ""
				if in.typed != nil && !in.typed.Token { // a token is never written into a file as a default
					fallback = in.typed.Literal
				}
				w.askFlow(in.Name, step.Request, fallback)
			case chainFromLiteral:
				in.Expr = in.Value
			case chainFromRow:
				in.Expr = "{{" + rowExpr("item", in.Chosen.Field) + "}}"
			case chainFromPage:
				in.Expr = "{{vars." + w.in.Pages.Var + "}}"
			}
			if in.Chosen.Kind == chainFromStep && in.Chosen.Field == "" {
				in.Expr = "" // which field holds it is not known until that request has been sent
			}
			// A cleanup sent without what it removes would remove whatever the request has typed in it.
			unknown := step.Cleanup && in.Chosen.Kind == chainFromStep && in.Chosen.Field == ""
			if (in.Choose || unknown) && !in.follows {
				out.Choices++
			}
			if in.Guess {
				out.Guesses++
			}
		}
		if step.Writes != "" {
			out.Writes = append(out.Writes, step.ID)
		}
	}
	for _, name := range w.flowSeq {
		fi := *w.flowIns[name]
		if d, ok := w.in.Defaults[name]; ok {
			fi.Default = d
		}
		out.FlowInputs = append(out.FlowInputs, fi)
	}
}

// askFlow notes that the flow has to ask for a value, and which request wants it.
func (w *chainWalk) askFlow(name, request, fallback string) {
	fi, ok := w.flowIns[name]
	if !ok {
		fi = &ChainFlowInput{Name: name, Steps: []string{}, Default: fallback}
		w.flowIns[name] = fi
		w.flowSeq = append(w.flowSeq, name)
	}
	if !slices.Contains(fi.Steps, request) {
		fi.Steps = append(fi.Steps, request)
	}
}

// bodyExpr is a response body field ($.a.b, or $.items[].id for the items of a list) as a template reads it from a
// step's output: body.a.b, body.items[0].id. A list is read at its first item.
func bodyExpr(field string) string {
	return "body" + strings.ReplaceAll(strings.TrimPrefix(field, "$"), "[]", "[0]")
}

// fieldExpr is how a template reads a source field of a step's output. A body field is body.a.b; a header is
// headers.Name (a step's headers are keyed as the server sent them), and the Location header is cut to its last part,
// which is the id of what was made: /orders/o_17 gives o_17.
func fieldExpr(node, field string) string {
	name, isHeader := strings.CutPrefix(field, analysis.HeaderPrefix)
	if !isHeader {
		return "nodes." + node + "." + bodyExpr(field)
	}
	name = textproto.CanonicalMIMEHeaderKey(name)
	ref := "nodes." + node + ".headers"
	if strings.ContainsFunc(name, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		ref += `["` + name + `"]`
	} else {
		ref += "." + name
	}
	if field == analysis.LocationField {
		return `last(split(` + ref + `, "/"))`
	}
	return ref
}

// fieldWords names a source field for a sentence: $.id as is, a header as "the Location header".
func fieldWords(field string) string {
	if field == analysis.LocationField {
		return "its Location header"
	}
	if name, ok := strings.CutPrefix(field, analysis.HeaderPrefix); ok {
		return "the " + name + " header"
	}
	return field
}

func stepKey(from, field string) string { return chainFromStep + "|" + from + "|" + field }

// sortedInputs orders what a request reads by name, so the same collection always gives the same chain.
func sortedInputs(in []analysis.LinkInput) []analysis.LinkInput {
	out := slices.Clone(in)
	slices.SortStableFunc(out, func(a, b analysis.LinkInput) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// requestName is how the chain names a request: its name, else its path.
func requestName(r model.Request) string {
	if r.Name != "" {
		return r.Name
	}
	return r.Path
}

// writesRule is the library's rule for how sending a request changes data, which the analysis takes as a parameter.
func writesRule(v model.RequestVersion) (string, bool) { return flowi.WritesOf(v) }

// writesOf says how sending the request changes data, "" for a read: the library's rule, except that a sign-in is not a
// write of data (analysis.RequestWrites).
func writesOf(r model.Request, tokenURLs map[string]bool) string {
	return analysis.RequestWrites(r, tokenURLs, writesRule)
}

func requestsByPath(c model.Collection) map[string]model.Request {
	out := map[string]model.Request{}
	for _, r := range c.Requests {
		out[r.Path] = r
	}
	return out
}

// chainID makes a step id out of a request path: its last part, with every character a template cannot read in a
// name turned into an underscore, and a number after it when another step has it already.
func chainID(path string, taken map[string]bool) string {
	base := path[strings.LastIndex(path, "/")+1:]
	var b strings.Builder
	for _, r := range base {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	id := strings.Trim(b.String(), "_")
	if id == "" || unicode.IsDigit(rune(id[0])) {
		id = "step_" + id
	}
	if !taken[id] {
		return id
	}
	for n := 2; ; n++ {
		if next := id + "_" + strconv.Itoa(n); !taken[next] {
			return next
		}
	}
}
