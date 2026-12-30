// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// The builder asks what a flow is for before how: look something up, change something, or wait for something to
// arrive. The goal decides the shape of the recipe around it: a change can be checked, a wait can be caused, a read
// can be run once for each row of a query or a data file. Database queries and messages are requests like any other
// here; they only differ in what they can do in a recipe.
//
// Before: the builder knew one shape, "the requests that supply values, then the goal", whatever the goal was.

// What a goal is for.
const (
	goalLook   = "look"   // read, and leave things as they are
	goalChange = "change" // create, update, remove or send
	goalWait   = "wait"   // a message that arrives
)

// What is chosen instead of a request for the check or the trigger.
const chosenNone = "none"

// chainConnection names the connection a recipe listens on.
const chainConnection = "watch"

// ChainOption is a request the builder offers for a place in the recipe.
type ChainOption struct {
	Request string   `json:"request"` // the path
	Node    string   `json:"node"`
	Name    string   `json:"name"`
	Method  string   `json:"method"`
	Chosen  bool     `json:"chosen"`
	Columns []string `json:"columns"` // for rows: what each row has, once it has been seen
}

// ChainGoal is a request a flow can be built to reach.
type ChainGoal struct {
	Request string `json:"request"` // the id
	Path    string `json:"path"`
	Node    string `json:"node"`
	Name    string `json:"name"`
	Method  string `json:"method"`
	Kind    string `json:"kind"`  // look, change or wait
	Group   string `json:"group"` // the thing it is about: "Orders"
}

// ChainEdit is a change Create makes to a request, shown before it is made.
type ChainEdit struct {
	Request string          `json:"request"`
	Name    string          `json:"name"`
	Lines   []ChainEditLine `json:"lines"`
	Blocked string          `json:"blocked"` // why it cannot be made now, "" when it can
	edit    vm.RequestEdit
}

// ChainEditLine is one line of a request as it is and as it will be.
type ChainEditLine struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// ChainLook is what sending a request to see what it returns found.
type ChainLook struct {
	Fields  int    `json:"fields"`  // how many fields its response has; 0 when nothing usable came back
	Problem string `json:"problem"` // why, "" when it went through
}

func goalKind(r model.Request, tokenURLs map[string]bool) string {
	v := analysis.DefaultVersionOf(r)
	switch {
	case v.Async != nil && v.Async.Send == nil:
		return goalWait
	case writesOf(r, tokenURLs) != "":
		return goalChange
	}
	return goalLook
}

// thingOf is the one thing a request is about, singular: "Cancel order" is "order". The folder's word wins where the
// name has it too, so "orders/order-paid" is about the order and not about "paid".
func thingOf(r model.Request) string {
	name, folder := analysis.ResourcesOf(r)
	if len(folder) > 0 && slices.Contains(name, folder[len(folder)-1]) {
		return folder[len(folder)-1]
	}
	if len(name) == 0 {
		if res := analysis.ResourceWords(analysis.ResourceOf(r)); len(res) > 0 {
			return res[len(res)-1]
		}
		return ""
	}
	return name[len(name)-1]
}

func chainOption(c model.Collection, r model.Request) ChainOption {
	return ChainOption{Request: r.Path, Node: analysis.RequestNode(c, r), Name: requestName(r), Method: vm.Verb(analysis.DefaultVersionOf(r)), Columns: []string{}}
}

// chainGoals lists the requests a flow can be built to reach, in the collection's order. Sign-ins are left out: the
// builder adds one wherever a recipe needs it.
func chainGoals(c model.Collection) []ChainGoal {
	tokenURLs := analysis.OAuthTokenURLs(c)
	out := []ChainGoal{}
	for _, r := range c.Requests {
		if len(r.Versions) == 0 || analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), tokenURLs) {
			continue
		}
		group := analysis.FolderLabel(r)
		group = group[strings.LastIndex(group, "/")+1:]
		if group == "" {
			if t := thingOf(r); t != "" {
				group = plural(t)
			} else {
				group = "Other"
			}
		}
		o := chainOption(c, r)
		out = append(out, ChainGoal{Request: string(r.ID), Path: r.Path, Node: o.Node, Name: o.Name, Method: o.Method, Kind: goalKind(r, tokenURLs), Group: capitalized(group)})
	}
	return out
}

func plural(word string) string {
	switch {
	case strings.HasSuffix(word, "y") && len(word) > 1 && !strings.ContainsRune("aeiou", rune(word[len(word)-2])):
		return word[:len(word)-1] + "ies"
	case strings.HasSuffix(word, "s") || strings.HasSuffix(word, "x") || strings.HasSuffix(word, "ch") || strings.HasSuffix(word, "sh"):
		return word + "es"
	}
	return word + "s"
}

func capitalized(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// checkOptions are the requests that could check a change: reads and waits about the same thing.
func checkOptions(c model.Collection, goal model.Request, tokenURLs map[string]bool) []model.Request {
	thing := thingOf(goal)
	var out []model.Request
	for _, r := range c.Requests {
		if r.Path == goal.Path || len(r.Versions) == 0 || analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), tokenURLs) {
			continue
		}
		if goalKind(r, tokenURLs) != goalChange && analysis.IsAbout(r, thing) {
			out = append(out, r)
		}
	}
	return out
}

// defaultCheck is the read that looks at what a change did: one that is given the id of the same thing. A delete gets
// none, because reading what was deleted answers "not found", which a step takes as a failure.
func defaultCheck(c model.Collection, goal model.Request, links analysis.Links, tokenURLs map[string]bool) string {
	v := analysis.DefaultVersionOf(goal)
	if goalKind(goal, tokenURLs) != goalChange || v.Async != nil || v.SQL() != nil || analysis.MethodOf(goal) == "DELETE" {
		return ""
	}
	thing := thingOf(goal)
	for _, r := range checkOptions(c, goal, tokenURLs) {
		if analysis.MethodOf(r) != "GET" {
			continue
		}
		takesID := slices.ContainsFunc(links.Inputs, func(li analysis.LinkInput) bool {
			return li.Request == r.Path && !analysis.IsTokenName(li.Name) && slices.Contains(analysis.ResourceWords(analysis.ThingOfKey(li.Name)), thing)
		})
		if takesID {
			return r.Path
		}
	}
	return ""
}

// triggerOptions are the requests that could cause what a goal waits for: the changes, those about the same thing first.
func triggerOptions(c model.Collection, goal model.Request, tokenURLs map[string]bool) []model.Request {
	thing := thingOf(goal)
	var same, other []model.Request
	for _, r := range c.Requests {
		if r.Path == goal.Path || len(r.Versions) == 0 || goalKind(r, tokenURLs) != goalChange {
			continue
		}
		if analysis.IsAbout(r, thing) {
			same = append(same, r)
		} else {
			other = append(other, r)
		}
	}
	return append(same, other...)
}

func defaultTrigger(c model.Collection, goal model.Request, tokenURLs map[string]bool) string {
	for _, r := range triggerOptions(c, goal, tokenURLs) {
		if analysis.IsAbout(r, thingOf(goal)) && analysis.RoleOf(r) == analysis.RoleCreate {
			return r.Path
		}
	}
	return ""
}

// rowsOf is the list in a request's response and what each of its rows has: "$.rows" with id, sku, qty. The list with
// the most columns is the one meant.
func rowsOf(facts analysis.Facts, request string) (list string, columns []string) {
	byList := map[string][]string{}
	var order []string
	for _, f := range facts.Fields {
		l, column, ok := analysis.ListField(f.Field)
		if f.Request != request || !ok {
			continue
		}
		if _, seen := byList[l]; !seen {
			order = append(order, l)
		}
		byList[l] = append(byList[l], column)
	}
	for _, l := range order {
		if len(byList[l]) > len(columns) {
			list, columns = l, byList[l]
		}
	}
	slices.Sort(columns)
	return list, columns
}

// rowOptionsOf are the requests whose rows a chain could run once for: reads that returned a list, and queries and
// list requests not sent yet.
func rowOptionsOf(c model.Collection, facts analysis.Facts, goal string, tokenURLs map[string]bool) []ChainOption {
	out := []ChainOption{}
	for _, r := range c.Requests {
		if r.Path == goal || len(r.Versions) == 0 || goalKind(r, tokenURLs) != goalLook || analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), tokenURLs) {
			continue
		}
		_, columns := rowsOf(facts, r.Path)
		unseenList := !facts.Seen[r.Path] && (analysis.DefaultVersionOf(r).SQL() != nil || slices.Contains(analysis.NameWords(analysis.RequestLabel(r)), "list"))
		if len(columns) == 0 && !unseenList {
			continue
		}
		o := chainOption(c, r)
		o.Columns = append(o.Columns, columns...)
		out = append(out, o)
	}
	return out
}

// chosenOr is the person's choice of a request for a place in the recipe, the builder's when they made none.
func chosenOr(choice, fallback string, byPath map[string]model.Request) string {
	switch {
	case choice == chosenNone:
		return ""
	case choice != "":
		if _, ok := byPath[choice]; ok {
			return choice
		}
	}
	return fallback
}

// recipeFor is what the walk works from for a goal and the dialog's choices.
func recipeFor(w chainWorld, goal model.Request, choices ChainChoices) chainInput {
	c := w.Collection
	byPath := requestsByPath(c)
	tokenURLs := analysis.OAuthTokenURLs(c)
	in := chainInput{Collection: c, Links: w.Links, Goal: goal.Path, Picks: choices.Picks, Cleanups: choices.Cleanups, Extras: choices.Extras, Defaults: choices.Inputs}
	switch goalKind(goal, tokenURLs) {
	case goalChange:
		if check := chosenOr(choices.Check, defaultCheck(c, goal, w.Links, tokenURLs), byPath); check != goal.Path {
			in.Check = check
		}
	case goalWait:
		if trigger := chosenOr(choices.Trigger, defaultTrigger(c, goal, tokenURLs), byPath); trigger != goal.Path {
			in.Trigger = trigger
		}
	}
	if each := chosenOr(choices.Each, "", byPath); each != goal.Path && each != "" {
		in.Each = each
		in.EachList, in.Columns = rowsOf(w.Facts, each)
	}
	applyShapes(&in, w, goal, choices)
	return in
}

// chainOf walks the recipe and adds what the dialog offers around it.
func chainOf(w chainWorld, goal model.Request, choices ChainChoices) Chain {
	in := recipeFor(w, goal, choices)
	chain := walkChain(in)
	c := w.Collection
	tokenURLs := analysis.OAuthTokenURLs(c)
	chain.Kind = goalKind(goal, tokenURLs)
	chain.Checks, chain.Triggers = []ChainOption{}, []ChainOption{}
	offer := func(list []model.Request, chosen string) []ChainOption {
		out := make([]ChainOption, 0, len(list))
		for _, r := range list {
			o := chainOption(c, r)
			o.Chosen = r.Path == chosen
			out = append(out, o)
		}
		return out
	}
	switch chain.Kind {
	case goalChange:
		chain.Checks = offer(checkOptions(c, goal, tokenURLs), in.Check)
	case goalWait:
		chain.Triggers = offer(triggerOptions(c, goal, tokenURLs), in.Trigger)
	}
	chain.Rows = rowOptionsOf(c, w.Facts, goal.Path, tokenURLs)
	for i := range chain.Rows {
		chain.Rows[i].Chosen = chain.Rows[i].Request == in.Each
	}
	if in.Each != "" && len(in.Columns) == 0 {
		chain.Choices++ // what a row holds is not known yet: no flow can be written to run over it
	}
	shapeSettings(w, goal, in, choices, &chain)
	shapesOf(w, goal, choices, &chain, len(chain.Rows))
	return chain
}

// choicesLeft says what still has to be settled before a flow can be written.
func choicesLeft(chain Chain) string {
	if chain.Poll != nil && chain.Poll.Value == "" {
		return "Say which value of " + chain.Poll.Field + " means it is ready."
	}
	for _, st := range chain.Steps {
		if st.Request == chain.Each && chain.Each != "" && chain.eachList == "" {
			return "Send " + st.Name + " once to see what its rows hold."
		}
	}
	for _, st := range chain.Steps {
		for _, in := range st.Inputs {
			if in.Choose && !in.follows && in.Chosen.Status == analysis.LinkUnseen {
				return "Send " + in.Chosen.Name + " once to see what it returns, or choose another source for " + in.Name + "."
			}
		}
	}
	for _, st := range chain.Steps {
		for _, in := range st.Inputs {
			if st.Cleanup && in.Chosen.Kind == chainFromStep && in.Chosen.Field == "" {
				return "Send " + in.Chosen.Name + " once to see what it returns: what has to be removed is not known yet."
			}
		}
	}
	return "Choose where " + countWords(chain.Choices, "value comes", "values come") + " from first."
}

// rowOptions are the columns of the current row an input could take.
func (w *chainWalk) rowOptions(request string, li analysis.LinkInput) []ChainSource {
	if w.in.Each == "" || request == w.in.Each || (li.Typed != nil && li.Typed.Token) {
		return nil
	}
	r := w.byPath[w.in.Each]
	out := []ChainSource{}
	for _, column := range w.in.Columns {
		out = append(out, ChainSource{Key: chainFromRow + "|" + column, Kind: chainFromRow, From: w.in.Each, Node: analysis.RequestNode(w.in.Collection, r),
			Field: column, Name: requestName(r), Reasons: []string{}})
	}
	return out
}

func inputThing(li analysis.LinkInput) string {
	if li.Typed != nil {
		return li.Typed.Thing
	}
	return analysis.ThingOfKey(li.Name)
}

// rowColumn is the column that supplies an input without being asked: one named like it, or the id of rows that are
// the same thing.
func (w *chainWalk) rowColumn(li analysis.LinkInput, ci ChainInput) (ChainSource, bool) {
	var id ChainSource
	for _, o := range ci.Options {
		if o.Kind != chainFromRow {
			continue
		}
		name := analysis.CompactName(o.Field)
		if name == analysis.CompactName(li.Name) || name == analysis.CompactName(inputThing(li))+"id" {
			return o, true
		}
		if name == "id" && analysis.IsAbout(w.byPath[w.in.Each], inputThing(li)) {
			id = o
		}
	}
	return id, id.Kind != ""
}

// preselect is what an input takes when the person has not chosen: the row's column when the chain runs for rows,
// else the rule of the links for a value read by name, else the rule for a typed value.
func (w *chainWalk) preselect(request string, li analysis.LinkInput, ci *ChainInput) {
	if row, ok := w.rowColumn(li, *ci); ok {
		ci.Chosen = row
		return
	}
	if li.Typed == nil {
		ci.Chosen, ci.Choose = defaultSource(li.State, ci.Options)
		return
	}
	keep := func() {
		ci.Chosen = ChainSource{Key: chainFromLiteral, Kind: chainFromLiteral, Reasons: []string{}}
		if !li.Typed.Token {
			ci.Value = li.Typed.Literal
		}
	}
	var facts, makes, finds, signs []ChainSource
	for _, o := range ci.Options {
		switch {
		case o.Kind != chainFromStep:
		case o.Status == analysis.LinkWired || o.Status == analysis.LinkConfirmed:
			facts = append(facts, o)
		case o.How == analysis.HowMake:
			makes = append(makes, o)
		case o.How == analysis.HowSign:
			signs = append(signs, o)
		default:
			finds = append(finds, o)
		}
	}
	// The thing the goal is about is worth making or looking for; another one it happens to name (the product of a new
	// order) stays as typed until a request that was seen supplies it.
	goal := w.byPath[w.in.Goal]
	main := request == w.in.Goal && slices.Contains(analysis.ResourceWords(li.Typed.Thing), thingOf(goal))
	spends := main && (analysis.RoleOf(goal) == analysis.RoleUpdate || analysis.RoleOf(goal) == analysis.RoleDelete) // it changes or removes one: better a new one than a real one
	switch {
	case len(facts) == 1:
		ci.Chosen = facts[0]
	case len(facts) > 1:
		ci.Choose = true
	case li.Typed.Token && len(signs) > 0:
		ci.Chosen = signs[0]
	case li.Typed.Token:
		keep()
	case spends && len(makes) > 0:
		ci.Chosen = makes[0]
	case len(finds) > 0:
		ci.Chosen = finds[0]
	case main && len(ci.Unseen) > 0:
		u := ci.Unseen[0]
		ci.Chosen = ChainSource{Key: stepKey(u.Request, ""), Kind: chainFromStep, From: u.Request, Node: u.Node, Status: analysis.LinkUnseen, Name: u.Name, How: analysis.HowFind, Reasons: []string{}}
		ci.Options = append([]ChainSource{ci.Chosen}, ci.Options...)
		ci.Choose = true
	default:
		keep()
	}
}

// placeFollowing places a request that comes after another one and is about the same record: the check of a change,
// or the wait for what a trigger causes. Its inputs take what that step's inputs take, else what that step returns.
// It pulls in no request of its own, apart from a sign-in.
func (w *chainWalk) placeFollowing(path, after string) {
	if _, done := w.steps[path]; done {
		return
	}
	r, ok := w.byPath[path]
	if !ok {
		return
	}
	step := &ChainStep{Request: path, Node: analysis.RequestNode(w.in.Collection, r), Name: requestName(r), Method: vm.Verb(analysis.DefaultVersionOf(r)), Inputs: []ChainInput{}, Goal: path == w.in.Goal}
	step.Writes = writesOf(r, w.tokenURLs)
	w.steps[path] = step
	for _, li := range sortedInputs(w.inputs[path]) {
		token := li.Typed != nil && li.Typed.Token
		ci := w.resolve(path, li, !token)
		if _, picked := w.pickFor(path, li.Name); !picked && !token {
			w.follow(li, after, &ci)
		}
		if ci.Chosen.Kind == chainFromStep {
			w.visit(ci.Chosen.From)
		}
		step.Inputs = append(step.Inputs, ci)
	}
	w.order = append(w.order, path)
}

func (w *chainWalk) follow(li analysis.LinkInput, after string, ci *ChainInput) {
	prev, ok := w.steps[after]
	if !ok {
		return
	}
	thing := inputThing(li)
	for _, in := range prev.Inputs {
		prevThing := analysis.ThingOfKey(in.Name)
		if in.typed != nil {
			prevThing = in.typed.Thing
		}
		if in.Token || in.Chosen.Kind == "" || thing == "" || !slices.Equal(analysis.ResourceWords(prevThing), analysis.ResourceWords(thing)) {
			continue
		}
		ci.Chosen, ci.Value, ci.Choose, ci.follows = in.Chosen, in.Value, in.Choose, true
		if !slices.ContainsFunc(ci.Options, func(o ChainSource) bool { return o.Key == in.Chosen.Key }) {
			ci.Options = append([]ChainSource{in.Chosen}, ci.Options...)
		}
		return
	}
	if i := slices.IndexFunc(ci.Options, func(o ChainSource) bool { return o.Kind == chainFromStep && o.From == after }); i >= 0 {
		ci.Chosen, ci.Value, ci.Choose = ci.Options[i], "", false
	}
}

// arrange puts the steps in the order the flow runs them and says what each is for: a listening step before whatever
// causes the message, and the steps that do not change from row to row before the ones that do.
func (w *chainWalk) arrange(out *Chain) {
	w.listen(out)
	if w.in.Each != "" {
		outer := map[string]bool{w.in.Each: true}
		for i := len(out.Steps) - 1; i >= 0; i-- { // sources come before what reads them, so one pass back is enough
			if st := out.Steps[i]; outer[st.Request] {
				for _, in := range st.Inputs {
					if in.Chosen.Kind == chainFromStep {
						outer[in.Chosen.From] = true
					}
				}
			}
		}
		for i := range out.Steps {
			st := &out.Steps[i]
			r := w.byPath[st.Request]
			st.Loop = !outer[st.Request] && !analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), w.tokenURLs)
		}
		rank := func(st ChainStep) int { // the sign-in, then what is read once, then what runs for each row
			r := w.byPath[st.Request]
			switch {
			case st.Loop:
				return 2
			case analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), w.tokenURLs):
				return 0
			}
			return 1
		}
		slices.SortStableFunc(out.Steps, func(a, b ChainStep) int { return rank(a) - rank(b) })
	}
	w.nameRoles(out)
}

// listen adds a step that starts listening before the request that causes the message, for a connection that can be
// kept open (WebSocket, event stream, MQTT 5, NATS): a message sent before anyone listens is gone. A queue keeps it.
func (w *chainWalk) listen(out *Chain) {
	receive, cause := w.in.Goal, w.in.Trigger
	if w.in.Check != "" {
		receive, cause = w.in.Check, w.in.Goal
	}
	if cause == "" || receive == "" {
		return
	}
	v := analysis.DefaultVersionOf(w.byPath[receive])
	if v.Async == nil || v.Async.Receive == nil {
		return
	}
	ri := slices.IndexFunc(out.Steps, func(s ChainStep) bool { return s.Request == receive })
	ci := slices.IndexFunc(out.Steps, func(s ChainStep) bool { return s.Request == cause })
	if ri < 0 || ci < 0 {
		return
	}
	if !v.Async.CanKeepOpen() {
		out.Notes = append(out.Notes, out.Steps[ri].Name+" starts waiting after "+out.Steps[ci].Name+" has run. A queue or log keeps the message until then; a topic with no subscriber does not.")
		return
	}
	// A channel named with the id the cause returns cannot be listened to before the cause has run.
	if slices.ContainsFunc(out.Steps[ri].Inputs, func(in ChainInput) bool { return in.Chosen.Kind == chainFromStep && in.Chosen.From == cause }) {
		out.Notes = append(out.Notes, out.Steps[ri].Name+" needs what "+out.Steps[ci].Name+" returns, so it can only listen afterwards: a message sent at once may be missed.")
		return
	}
	ids := map[string]bool{}
	for _, s := range out.Steps {
		ids[s.ID] = true
	}
	opening := out.Steps[ri]
	opening.ID, opening.Listen, opening.Goal, opening.Over = chainID("listen", ids), true, false, chainConnection
	opening.Writes = ""
	out.Steps[ri].Over = chainConnection
	out.Steps = slices.Insert(out.Steps, ci, opening)
}

// nameRoles says what each step is for.
func (w *chainWalk) nameRoles(out *Chain) {
	goal := w.byPath[w.in.Goal]
	verb := "use"
	if words := analysis.NameWords(analysis.RequestLabel(goal)); len(words) > 0 {
		if role, ok := analysis.VerbRole(words[0]); ok && (role == analysis.RoleUpdate || role == analysis.RoleDelete) {
			verb = words[0]
		}
	}
	how := map[string]ChainSource{} // request → how a later step reads it
	for _, st := range out.Steps {
		for _, in := range st.Inputs {
			if in.Chosen.Kind == chainFromStep {
				if _, ok := how[in.Chosen.From]; !ok {
					source := in.Chosen
					source.Field = inputThing(analysis.LinkInput{Name: in.Name, Typed: in.typed})
					how[in.Chosen.From] = source
				}
			}
		}
	}
	for i := range out.Steps {
		st := &out.Steps[i]
		r := w.byPath[st.Request]
		source := how[st.Request]
		switch {
		case st.Cleanup:
			st.Role = "Clean up"
		case st.Listen:
			st.Role = "Listen first"
		case st.Page:
			st.Role = "Read every page"
		case st.Request == w.in.Goal:
			st.Role = map[string]string{goalLook: "Read it", goalChange: "Write it", goalWait: "Receive it"}[goalKind(r, w.tokenURLs)]
		case st.Request == w.in.Each:
			st.Role = "Read the rows"
		case st.Request == w.in.Trigger:
			st.Role = "Make it happen"
		case st.Poll:
			st.Role = "Wait until it is ready"
		case st.Request == w.in.Check:
			st.Role = "Check it"
		case st.After:
			st.Role = map[string]string{analysis.RoleUpdate: "Change it", analysis.RoleRead: "Read it back"}[analysis.RoleOf(r)]
			if st.Role == "" {
				st.Role = "Then send"
			}
		case analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), w.tokenURLs):
			st.Role = "Sign in"
		case st.Extra:
			st.Role = "Also send"
		case source.How == analysis.HowMake || (source.Kind == chainFromStep && writesOf(r, w.tokenURLs) != ""):
			st.Role = "Make one to " + verb
		case source.Kind == chainFromStep && source.Field != "":
			article := "a "
			if strings.ContainsRune("aeiou", rune(source.Field[0])) {
				article = "an "
			}
			st.Role = "Find " + article + source.Field
		}
	}
}

// rowExpr reads a column of a row: item.sku, or item["unit price"] for a column a template cannot name.
func rowExpr(row, column string) string {
	for i, r := range column {
		if !unicode.IsLetter(r) && r != '_' && (i == 0 || !unicode.IsDigit(r)) {
			return row + "[" + fmt.Sprintf("%q", column) + "]"
		}
	}
	return row + "." + column
}

// firstRowOnly is the chain as a try sends it: the steps that run for each row run once, with the first one. Trying a
// change for every row of a file would make the change for every row.
func firstRowOnly(chain Chain) Chain {
	chain = flatShapes(chain)
	if chain.Each == "" || chain.eachList == "" {
		return chain
	}
	eachID := ""
	for _, s := range chain.Steps {
		if s.Request == chain.Each && !s.Listen {
			eachID = s.ID
		}
	}
	first := "nodes." + eachID + "." + bodyExpr(chain.eachList) + "[0]"
	out := chain
	out.Steps = slices.Clone(chain.Steps)
	for i := range out.Steps {
		st := &out.Steps[i]
		st.Loop = false
		st.Inputs = slices.Clone(st.Inputs)
		for j := range st.Inputs {
			if in := &st.Inputs[j]; in.Chosen.Kind == chainFromRow {
				in.Chosen.Kind = chainFromStep
				in.Expr = "{{" + rowExpr(first, in.Chosen.Field) + "}}"
			}
		}
	}
	return out
}

// chainEdits are the requests that have to read a typed value by name for the flow to give it one. A value the flow
// leaves as it is typed needs no change, and neither does a token: the step sets its own header.
func chainEdits(w chainWorld, chain Chain) []ChainEdit {
	byPath := requestsByPath(w.Collection)
	needed := map[string]map[string]bool{}
	var order []string
	for _, st := range chain.Steps {
		for _, in := range st.Inputs {
			if in.typed == nil || in.Token || in.Chosen.Kind == "" || keepsTyped(in) {
				continue
			}
			if needed[st.Request] == nil {
				needed[st.Request] = map[string]bool{}
				order = append(order, st.Request)
			}
			needed[st.Request][in.Name] = true
		}
	}
	out := []ChainEdit{}
	for _, path := range order {
		r := byPath[path]
		i := analysis.DefaultVersion(r)
		values := slices.DeleteFunc(analysis.TypedValuesOf(r, func(n string) bool { return w.Configured[n] }), func(t analysis.TypedValue) bool { return !needed[path][t.Name] })
		version, lines := analysis.ReadByName(r.Versions[i], values)
		if len(lines) == 0 {
			continue
		}
		changed := r
		changed.Versions = slices.Clone(r.Versions)
		changed.Versions[i] = version
		e := ChainEdit{Request: path, Name: requestName(r), Lines: []ChainEditLine{},
			edit: vm.RequestEdit{Target: flowi.RequestTarget{Collection: w.Collection.Manifest.ID, Request: r.ID}, Was: r, Now: changed}}
		for _, l := range lines {
			e.Lines = append(e.Lines, ChainEditLine(l))
		}
		if r.Edit != nil {
			e.Blocked = requestName(r) + " has changes that are not saved. Save or discard them first: the flow needs to change it."
		}
		out = append(out, e)
	}
	return out
}

// draftRequests are the requests of the edits as they would be written.
func draftRequests(edits []ChainEdit) []model.Request {
	var out []model.Request
	for _, e := range edits {
		out = append(out, e.edit.Now)
	}
	return out
}

func editsBlocked(edits []ChainEdit) string {
	for _, e := range edits {
		if e.Blocked != "" {
			return e.Blocked
		}
	}
	return ""
}

// learnedBodies are the response bodies seen by sending a request from the builder, so it can tell which field holds a
// value. They are kept in memory, as masked by the engine, for as long as the app runs.
type learnedBodies struct {
	mu     sync.Mutex
	bodies map[model.ID]map[string]any
}

func (l *learnedBodies) put(collection model.ID, request string, body any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.bodies == nil {
		l.bodies = map[model.ID]map[string]any{}
	}
	if l.bodies[collection] == nil {
		l.bodies[collection] = map[string]any{}
	}
	l.bodies[collection][request] = body
}

func (l *learnedBodies) of(collection model.ID) map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]any{}
	for k, v := range l.bodies[collection] {
		out[k] = v
	}
	return out
}

// ChainGoals lists what a flow of the collection can be built to reach.
func (s *CollectionService) ChainGoals(collection string) ([]ChainGoal, error) {
	c, ok := s.collectionOf(model.ID(collection))
	if !ok {
		return nil, fmt.Errorf("collection %q is not in the workspace", collection)
	}
	return chainGoals(c), nil
}
