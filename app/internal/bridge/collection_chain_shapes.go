// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

// A flow is more than the requests that reach one request. The builder offers a few shapes for what goes around it, each
// only when the collection's own requests suggest it, in two groups so the dialog stays short:
//
//   - how it runs: once (the default), once for each row of a list (Each), asking page after page until the last
//     (pages), or asking again until what comes back says it is ready (poll);
//   - what surrounds it: on its own (the default), with its parent made first and removed after (child), or the whole
//     life of the thing, from make to remove (lifecycle).
//
// Each shape is worked out from names, the schemas and what was seen come back, ranked best, likely or possible, and the
// dialog shows the best first. A shape is a choice the person makes; nothing is applied for them.
//
// Before: the builder had one shape, "the requests that supply values, then the goal", with a check and a cleanup around it.

// The groups of shapes and the ids of the ones that are not simply a choice of another request.
const (
	groupRun   = "run"
	groupCover = "cover"

	shapeEach      = "each"
	shapePages     = "pages"
	shapePoll      = "poll"
	coverChild     = "child"
	coverLifecycle = "lifecycle"
)

// How well a shape fits what the collection shows.
const (
	fitBest     = "best"
	fitLikely   = "likely"
	fitPossible = "possible"
)

// maxPages and maxPolls bound what a flow written by the builder does on its own.
const (
	maxPages = 20
	maxPolls = 10
)

// How an input says which page to ask for.
const (
	pageNumber = "number" // page=3
	pageOffset = "offset" // offset=40
	pageCursor = "cursor" // cursor=<what the last answer gave>
)

// How a field of an answer says there is no more.
const (
	stopFlag  = "flag"  // has_more: false
	stopNext  = "next"  // next: null
	stopEmpty = "empty" // a page with nothing in it
)

// ChainShape is one way to lay the flow out, offered because the collection suggests it.
type ChainShape struct {
	ID     string `json:"id"`     // each, pages, poll, child or lifecycle
	Group  string `json:"group"`  // run or cover
	Title  string `json:"title"`  // "Walk through every page"
	About  string `json:"about"`  // what it does to the flow, in a sentence made of what the collection shows
	Fit    string `json:"fit"`    // best, likely or possible
	Chosen bool   `json:"chosen"` // the flow has this shape now
}

// ChainStop is how an answer says it was the last page.
type ChainStop struct {
	Field string `json:"field"` // $.next; "" for a page that comes back empty
	Kind  string `json:"kind"`  // flag, next or empty
	Text  string `json:"text"`  // "next is empty"
}

// ChainPages is what the walk through the pages asks and when it stops.
type ChainPages struct {
	Inputs []string    `json:"inputs"` // the inputs that could say which page
	Input  string      `json:"input"`
	Style  string      `json:"style"` // number, offset or cursor
	Stops  []ChainStop `json:"stops"`
	Stop   ChainStop   `json:"stop"`
	Max    int         `json:"max"`
}

// ChainPoll is what the wait until ready looks at and what it waits for.
type ChainPoll struct {
	Request string   `json:"request"` // the read that is asked again
	Fields  []string `json:"fields"`  // the fields of its answer that look like a state
	Field   string   `json:"field"`
	Values  []string `json:"values"` // what that field has been seen to be
	Value   string   `json:"value"`  // what means ready; "" while it is not known
	Max     int      `json:"max"`
}

// pagesSpec and pollSpec are what the walk works from.
type pagesSpec struct {
	Input, Var, Style string
	Stop              ChainStop
	List              string // the field of the answer that holds the rows
}

type pollSpec struct {
	Request, Field, Value string
}

// ---------------------------------------------------------------------------------------------------------------------
// What the collection shows

// pagingStyle says how an input called this asks for a page, "" for an input that does not.
func pagingStyle(name string) string {
	switch analysis.NormalName(name) {
	case "page", "pagenumber", "pageno", "pagenum":
		return pageNumber
	case "offset", "skip":
		return pageOffset
	case "cursor", "after", "pagetoken", "nextpagetoken", "nexttoken", "startingafter", "continuationtoken", "pagecursor":
		return pageCursor
	}
	return ""
}

// stopKind says whether a field of an answer says there is more to come, and how.
func stopKind(name string) string {
	switch analysis.NormalName(name) {
	case "hasmore", "hasnext", "hasnextpage", "more", "morepages", "istruncated", "truncated":
		return stopFlag
	case "next", "nextcursor", "nextpage", "nextpagetoken", "nexttoken", "nextpageurl", "nextlink", "nexturl", "endcursor":
		return stopNext
	}
	return ""
}

// stateName says whether a field looks like the state of a thing: status, state, phase, ready, done.
func stateName(name string) bool {
	n := analysis.NormalName(name)
	switch n {
	case "status", "state", "phase", "stage", "ready", "done", "completed", "finished", "processing":
		return true
	}
	return len(n) > 5 && (strings.HasSuffix(n, "status") || strings.HasSuffix(n, "state"))
}

// readyWords are values that mean a thing is finished, best first; pendingWords mean it is not yet.
func readyWords() []string {
	return []string{"done", "complete", "completed", "ready", "succeeded", "success", "successful", "finished", "processed", "active", "available", "approved", "settled", "paid", "shipped", "delivered"}
}

func pendingWords() []string {
	return []string{"pending", "processing", "queued", "running", "creating", "inprogress", "started", "submitted", "waiting", "provisioning", "building", "new"}
}

// shallow says whether a response field is one a flow can read without walking a list: $.status, $.meta.next.
func shallow(field string) bool {
	return !strings.Contains(field, "[]") && strings.Count(field, ".") <= 2
}

type pagingInput struct{ name, style string }

type pagesFacts struct {
	inputs []pagingInput
	stops  []ChainStop
	list   string // the field that holds the rows; "" while they have not been seen
}

// pagesFactsOf finds how the goal asks for a page and what its answers say about the last one.
func pagesFactsOf(w chainWorld, goal model.Request) pagesFacts {
	var out pagesFacts
	for _, li := range sortedInputs(w.Links.Inputs) {
		if li.Request == goal.Path && pagingStyle(li.Name) != "" {
			out.inputs = append(out.inputs, pagingInput{li.Name, pagingStyle(li.Name)})
		}
	}
	out.list, _ = rowsOf(w.Facts, goal.Path)
	for _, f := range w.Facts.Fields {
		if f.Request != goal.Path || !shallow(f.Field) {
			continue
		}
		switch stopKind(f.Name) {
		case stopFlag:
			out.stops = append(out.stops, ChainStop{Field: f.Field, Kind: stopFlag, Text: f.Name + " is false"})
		case stopNext:
			out.stops = append(out.stops, ChainStop{Field: f.Field, Kind: stopNext, Text: f.Name + " is empty"})
		}
	}
	slices.SortStableFunc(out.stops, func(a, b ChainStop) int { return strings.Compare(a.Field, b.Field) })
	return out
}

// stopsFor are the ways the last page can be told for an input that asks for pages that way: a cursor has to be given
// back, so only a field that holds one will do; a page number or an offset also stops on a page with nothing in it.
func (p pagesFacts) stopsFor(style string) []ChainStop {
	var out []ChainStop
	for _, s := range p.stops {
		if style != pageCursor || s.Kind == stopNext {
			out = append(out, s)
		}
	}
	if style != pageCursor && p.list != "" {
		out = append(out, ChainStop{Kind: stopEmpty, Text: "a page comes back empty"})
	}
	return out
}

// spec settles what the person chose, falling back on the best fit; ok is false when nothing can walk the pages.
func (p pagesFacts) spec(in, stop string) (pagesSpec, ChainPages, bool) {
	if len(p.inputs) == 0 {
		return pagesSpec{}, ChainPages{}, false
	}
	pick := p.inputs[0]
	if i := slices.IndexFunc(p.inputs, func(x pagingInput) bool { return x.name == in }); i >= 0 {
		pick = p.inputs[i]
	} else if i := slices.IndexFunc(p.inputs, func(x pagingInput) bool { return len(p.stopsFor(x.style)) > 0 }); i >= 0 {
		pick = p.inputs[i]
	}
	stops := p.stopsFor(pick.style)
	if len(stops) == 0 {
		return pagesSpec{}, ChainPages{}, false
	}
	chosen := stops[0]
	if stop == chosenNone {
		if i := slices.IndexFunc(stops, func(s ChainStop) bool { return s.Kind == stopEmpty }); i >= 0 {
			chosen = stops[i]
		}
	} else if i := slices.IndexFunc(stops, func(s ChainStop) bool { return s.Field == stop && stop != "" }); i >= 0 {
		chosen = stops[i]
	}
	names := make([]string, len(p.inputs))
	for i, x := range p.inputs {
		names[i] = x.name
	}
	spec := pagesSpec{Input: pick.name, Var: varName(pick.name), Style: pick.style, Stop: chosen, List: p.list}
	return spec, ChainPages{Inputs: names, Input: pick.name, Style: pick.style, Stops: stops, Stop: chosen, Max: maxPages}, true
}

// varName is an input's name as a flow variable a template can read.
func varName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

type pollFacts struct {
	read   model.Request
	fields []string
	values map[string][]string
}

// pollFactsOf finds the read that says how far a change has got and the field of its answer that looks like a state.
func pollFactsOf(w chainWorld, goal model.Request, check string) (pollFacts, bool) {
	c := w.Collection
	byPath := requestsByPath(c)
	tokenURLs := analysis.OAuthTokenURLs(c)
	if goalKind(goal, tokenURLs) != goalChange {
		return pollFacts{}, false
	}
	path := chosenOr(check, defaultCheck(c, goal, w.Links, tokenURLs), byPath)
	if path == "" {
		for _, r := range checkOptions(c, goal, tokenURLs) {
			if analysis.MethodOf(r) == "GET" {
				path = r.Path
				break
			}
		}
	}
	read, ok := byPath[path]
	if !ok || path == goal.Path {
		return pollFacts{}, false
	}
	out := pollFacts{read: read, values: map[string][]string{}}
	for _, f := range w.Facts.Fields {
		if f.Request != path || !shallow(f.Field) || !stateName(f.Name) || slices.Contains(out.fields, f.Field) {
			continue
		}
		out.fields = append(out.fields, f.Field)
		seen := map[string]bool{}
		for _, v := range f.Enum {
			seen[v] = true
		}
		for v := range w.Facts.Values[[2]string{path, f.Field}] {
			seen[v] = true
		}
		delete(seen, "")
		out.values[f.Field] = slices.Sorted(mapsKeys(seen))
	}
	return out, len(out.fields) > 0
}

func mapsKeys(m map[string]bool) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func hasWord(values, words []string) (string, bool) {
	for _, word := range words {
		for _, v := range values {
			if analysis.NormalName(v) == word {
				return v, true
			}
		}
	}
	return "", false
}

// spec settles the field and the value that means ready from what the person chose and what was seen.
func (p pollFacts) spec(field, value string) (pollSpec, ChainPoll) {
	f := p.fields[0]
	if slices.Contains(p.fields, field) {
		f = field
	}
	values := p.values[f]
	if value == "" {
		value, _ = hasWord(values, readyWords())
	}
	return pollSpec{Request: p.read.Path, Field: f, Value: value}, ChainPoll{Request: p.read.Path, Fields: p.fields, Field: f, Values: values, Value: value, Max: maxPolls}
}

// fit says how likely the wait is: both a pending and a ready value seen is a state that moves.
func (p pollFacts) fit() string {
	values := p.values[p.fields[0]]
	_, pending := hasWord(values, pendingWords())
	_, ready := hasWord(values, readyWords())
	switch {
	case pending && ready:
		return fitBest
	case ready || pending:
		return fitLikely
	}
	return fitPossible
}

// coverFacts are the requests a surrounding shape adds.
type coverFacts struct {
	parent, parentThing string // the request that makes the parent, and what the parent is
	life                lifeFacts
	lived               bool // the goal is about one thing: it makes one, or reads an id of one
}

type lifeFacts struct {
	create, read, update, remove string // by path; "" when the collection has none
}

// coverFactsOf finds the parent a nested request needs and the other requests about the same thing.
func coverFactsOf(w chainWorld, goal model.Request) coverFacts {
	c := w.Collection
	tokenURLs := analysis.OAuthTokenURLs(c)
	var out coverFacts
	own := analysis.ResourceOf(goal)
	for _, li := range sortedInputs(w.Links.Inputs) {
		if li.Request != goal.Path || !slices.Contains(li.Where, "url") || analysis.IsTokenName(li.Name) {
			continue
		}
		parent, inPath := analysis.InputResource(goal, li.Name)
		if !inPath || parent == "" || parent == own {
			continue
		}
		for _, cand := range li.Candidates {
			r, ok := requestsByPath(c)[cand.From]
			if ok && analysis.RoleOf(r) == analysis.RoleCreate && analysis.IsAbout(r, parent) && analysis.MethodOf(r) == "POST" {
				out.parent, out.parentThing = r.Path, parent
				break
			}
		}
		if out.parent == "" {
			for _, r := range c.Requests {
				if r.Path != goal.Path && len(r.Versions) > 0 && analysis.RoleOf(r) == analysis.RoleCreate && analysis.IsAbout(r, parent) && analysis.MethodOf(r) == "POST" &&
					!analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), tokenURLs) {
					out.parent, out.parentThing = r.Path, parent
					break
				}
			}
		}
		if out.parent != "" {
			break
		}
	}
	thing := thingOf(goal)
	if thing == "" {
		return out
	}
	// A request takes the id of one thing when a value in its path names a resource that is its own (not a paging value
	// in the query, which is in the URL too).
	takesID := func(path string) bool {
		r, ok := requestsByPath(c)[path]
		return ok && slices.ContainsFunc(w.Links.Inputs, func(li analysis.LinkInput) bool {
			if li.Request != path || !slices.Contains(li.Where, "url") || analysis.IsTokenName(li.Name) {
				return false
			}
			_, inPath := analysis.InputResource(r, li.Name)
			return inPath
		})
	}
	out.lived = analysis.RoleOf(goal) == analysis.RoleCreate || takesID(goal.Path)
	// A request that reads the id of one thing is the read, change or removal of it; a list or a bare POST is not.
	pick := func(role string, methods ...string) string {
		for _, m := range methods {
			for _, r := range c.Requests {
				if r.Path == goal.Path || len(r.Versions) == 0 || analysis.RoleOf(r) != role || !analysis.IsAbout(r, thing) || analysis.MethodOf(r) != m ||
					analysis.LooksLikeSignIn(r, analysis.DefaultVersionOf(r), tokenURLs) {
					continue
				}
				// A create makes a thing from nothing; a request that takes an id of one is a child's create, not this thing's.
				if takesID(r.Path) == (role != analysis.RoleCreate) {
					return r.Path
				}
			}
		}
		return ""
	}
	out.life = lifeFacts{create: pick(analysis.RoleCreate, "POST"), read: pick(analysis.RoleRead, "GET"), update: pick(analysis.RoleUpdate, "PUT", "PATCH", "POST"), remove: pick(analysis.RoleDelete, "DELETE")}
	return out
}

// lifeShape says what the whole life of the thing adds around the goal: what the goal is not, in the order a thing lives.
func (l lifeFacts) around(goal model.Request) (before, check string, after []string, remove string) {
	role := analysis.RoleOf(goal)
	if role != analysis.RoleCreate {
		before = l.create
	}
	if role == analysis.RoleCreate || role == analysis.RoleUpdate {
		check = l.read
	}
	if role == analysis.RoleCreate || role == analysis.RoleRead {
		if l.update != "" {
			after = append(after, l.update)
		}
	}
	if role != analysis.RoleDelete {
		remove = l.remove
	}
	return before, check, after, remove
}

// worth says whether the whole life adds at least two steps of its own: with one, a check or a cleanup says it already.
func (l lifeFacts) worth(goal model.Request) bool {
	before, check, after, remove := l.around(goal)
	n := len(after)
	for _, s := range []string{before, check, remove} {
		if s != "" {
			n++
		}
	}
	return n >= 2
}

// ---------------------------------------------------------------------------------------------------------------------
// Applying a shape

// applyShapes turns the shape the person chose into what the walk works from: requests to send first, after, the checks
// and cleanups, or the pages and the wait. A shape the collection no longer suggests changes nothing.
func applyShapes(in *chainInput, w chainWorld, goal model.Request, choices ChainChoices) {
	switch choices.Cover {
	case coverChild:
		if cf := coverFactsOf(w, goal); cf.parent != "" {
			in.Before = append(slices.Clone(in.Before), cf.parent)
			in.CleanAll = true
		}
	case coverLifecycle:
		cf := coverFactsOf(w, goal)
		before, check, after, remove := cf.life.around(goal)
		if cf.lived && cf.life.worth(goal) {
			if before != "" {
				in.Before = append(slices.Clone(in.Before), before)
			}
			if check != "" && in.Check == "" && choices.Check != chosenNone && goalKind(goal, analysis.OAuthTokenURLs(w.Collection)) == goalChange {
				in.Check = check
			}
			in.After = slices.DeleteFunc(slices.Clone(after), func(p string) bool { return p == in.Check })
			in.CleanAll = remove != ""
		}
	}
	switch choices.Shape {
	case shapePages:
		if goalKind(goal, analysis.OAuthTokenURLs(w.Collection)) != goalLook {
			return
		}
		if spec, _, ok := pagesFactsOf(w, goal).spec(choices.PageIn, choices.PageStop); ok {
			in.Pages, in.Each = &spec, ""
		}
	case shapePoll:
		if pf, ok := pollFactsOf(w, goal, choices.Check); ok {
			spec, _ := pf.spec(choices.PollOn, choices.PollIs)
			in.Poll, in.Each, in.Check = &spec, "", spec.Request
		}
	}
}

// shapesOf lists the shapes the goal suggests, best first within each group, with what the flow has now marked chosen.
func shapesOf(w chainWorld, goal model.Request, choices ChainChoices, chain *Chain, rows int) {
	var out []ChainShape
	tokenURLs := analysis.OAuthTokenURLs(w.Collection)
	kind := goalKind(goal, tokenURLs)
	name := requestName(goal)
	if rows > 0 {
		out = append(out, ChainShape{ID: shapeEach, Group: groupRun, Title: "Once for each row", About: "Send it once for each row of a list a request returns, or of a data file.", Fit: fitPossible, Chosen: chain.Each != ""})
	}
	if kind == goalLook {
		pf := pagesFactsOf(w, goal)
		if _, page, ok := pf.spec(choices.PageIn, choices.PageStop); ok {
			fit := fitLikely
			if slices.ContainsFunc(page.Stops, func(s ChainStop) bool { return s.Kind != stopEmpty }) {
				fit = fitBest
			}
			out = append(out, ChainShape{ID: shapePages, Group: groupRun, Title: "Every page", Fit: fit, Chosen: chain.Pages != nil,
				About: name + " asks for a page with " + page.Input + "; send it for page after page until " + page.Stop.Text + "."})
		}
	}
	if pf, ok := pollFactsOf(w, goal, choices.Check); ok {
		out = append(out, ChainShape{ID: shapePoll, Group: groupRun, Title: "Until it is ready", Fit: pf.fit(), Chosen: chain.Poll != nil,
			About: "Ask " + requestName(pf.read) + " again, every couple of seconds, until " + pf.fields[0][strings.LastIndex(pf.fields[0], ".")+1:] + " says it is ready."})
	}
	cf := coverFactsOf(w, goal)
	if cf.parent != "" {
		out = append(out, ChainShape{ID: coverChild, Group: groupCover, Title: "With its " + cf.parentThing, Fit: fitBest, Chosen: choices.Cover == coverChild,
			About: "Make the " + cf.parentThing + " first with " + requestName(requestsByPath(w.Collection)[cf.parent]) + ", then remove what was made when the run ends."})
	}
	if cf.lived && cf.life.worth(goal) {
		fit := fitPossible
		if kind == goalChange {
			fit = fitLikely
		}
		out = append(out, ChainShape{ID: coverLifecycle, Group: groupCover, Title: "Its whole life", Fit: fit, Chosen: choices.Cover == coverLifecycle,
			About: lifeAbout(w.Collection, cf.life, goal)})
	}
	rank := map[string]int{fitBest: 0, fitLikely: 1, fitPossible: 2}
	slices.SortStableFunc(out, func(a, b ChainShape) int {
		if a.Group != b.Group {
			return strings.Compare(b.Group, a.Group) // run before cover
		}
		return rank[a.Fit] - rank[b.Fit]
	})
	chain.Shapes = out
	if out == nil {
		chain.Shapes = []ChainShape{}
	}
}

// lifeAbout says in order what the whole life sends: "Make it, change it, read it back, remove it."
func lifeAbout(c model.Collection, l lifeFacts, goal model.Request) string {
	before, check, after, remove := l.around(goal)
	by := requestsByPath(c)
	var parts []string
	add := func(verb, path string) {
		if path != "" {
			parts = append(parts, verb+" with "+requestName(by[path]))
		}
	}
	add("make it", before)
	parts = append(parts, "your request")
	add("read it back", check)
	for _, p := range after {
		add("change it", p)
	}
	add("remove it", remove)
	return capitalized(strings.Join(parts, ", ")) + "."
}

// pollChain and pagesChain say what the chosen shapes ask, for the dialog's settings of them.
func shapeSettings(w chainWorld, goal model.Request, in chainInput, choices ChainChoices, chain *Chain) {
	if in.Pages != nil {
		if _, page, ok := pagesFactsOf(w, goal).spec(choices.PageIn, choices.PageStop); ok {
			chain.Pages, chain.pagesList = &page, in.Pages.List
		}
	}
	if in.Poll != nil {
		if pf, ok := pollFactsOf(w, goal, choices.Check); ok {
			_, poll := pf.spec(choices.PollOn, choices.PollIs)
			chain.Poll = &poll
			if poll.Value == "" {
				chain.Choices++ // which value means ready is not known: no flow can be written to wait for it
			}
		}
	}
}

// ---------------------------------------------------------------------------------------------------------------------
// In the walk and in the flow

// pagesSpecOf is the walk through the pages as the finished chain says it.
func pagesSpecOf(chain Chain) pagesSpec {
	p := chain.Pages
	return pagesSpec{Input: p.Input, Var: varName(p.Input), Style: p.Style, Stop: p.Stop, List: chain.pagesList}
}

// pagingInput makes the goal's paging input take what the walk through the pages is on, not a value the flow asks for.
func (w *chainWalk) pageInputStep() {
	p := w.in.Pages
	if p == nil {
		return
	}
	st, ok := w.steps[w.in.Goal]
	if !ok {
		return
	}
	st.Page = true
	for i := range st.Inputs {
		if st.Inputs[i].Name != p.Input {
			continue
		}
		page := ChainSource{Key: chainFromPage, Kind: chainFromPage, Reasons: []string{}}
		in := &st.Inputs[i]
		in.Options = append([]ChainSource{page}, in.Options...)
		in.Chosen, in.Choose, in.Guess, in.follows = page, false, false, true
	}
}

// pageStart is what a page input starts with: the first page, the first row, no cursor yet.
func pageStart(style string) string {
	switch style {
	case pageNumber:
		return "1"
	case pageOffset:
		return "0"
	}
	return `""`
}

// pageNext is what the input is set to after each page.
func pageNext(p pagesSpec, id string) string {
	switch p.Style {
	case pageNumber:
		return "vars." + p.Var + " + 1"
	case pageOffset:
		return "vars." + p.Var + " + len(nodes." + id + "." + bodyExpr(p.List) + ")"
	}
	return "nodes." + id + "." + bodyExpr(p.Stop.Field)
}

// pageUntil is the condition that ends the walk after a page.
func pageUntil(p pagesSpec, id string) string {
	switch p.Stop.Kind {
	case stopFlag:
		return "nodes." + id + "." + bodyExpr(p.Stop.Field) + " == false"
	case stopNext:
		return "nodes." + id + "." + bodyExpr(p.Stop.Field) + " == empty"
	}
	return "len(nodes." + id + "." + bodyExpr(p.List) + ") == 0"
}

func setNode(id, name, value string) model.Node {
	return model.Node{ID: id, Type: "set", Values: []model.SetValue{{Name: name, Value: "{{" + value + "}}"}}}
}

// pagesNodes is the goal asked for page after page: the start, then a loop whose body asks for a page and moves on, until
// the answer says it was the last or the pages run out.
func pagesNodes(p pagesSpec, node model.Node, ids map[string]bool) []model.Node {
	start := chainID("first_page", ids)
	ids[start] = true
	loop := chainID("each_page", ids)
	ids[loop] = true
	move := chainID("next_page", ids)
	ids[move] = true
	return []model.Node{
		setNode(start, p.Var, pageStart(p.Style)),
		{ID: loop, Type: "run_till", Params: []model.Field{{Key: "until", Value: pageUntil(p, node.ID)}, {Key: "max", Value: int64(maxPages)}},
			Body: []model.Node{node, setNode(move, p.Var, pageNext(p, node.ID))}},
	}
}

// pollNode is the read asked again until a field of the answer is the value that means ready.
func pollNode(p pollSpec, node model.Node, ids map[string]bool) model.Node {
	id := chainID("wait_until_ready", ids)
	ids[id] = true
	return model.Node{ID: id, Type: "run_till", Params: []model.Field{
		{Key: "until", Value: "nodes." + node.ID + "." + bodyExpr(p.Field) + " == " + literalOf(p.Value)},
		{Key: "max", Value: int64(maxPolls)}, {Key: "interval", Value: "2s"},
	}, Body: []model.Node{node}}
}

// literalOf writes a value the way an expression reads it: a number or a truth as it is, text in quotes.
func literalOf(v string) string {
	if v == "true" || v == "false" {
		return v
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil {
		return v
	}
	return strconv.Quote(v)
}

// flatShapes is the chain as a try sends it: a walk through pages asks for the first page, a wait asks once. Trying
// a wait that polls, or every page of a list, would make the try as long as the real run.
func flatShapes(chain Chain) Chain {
	if chain.Pages == nil && chain.Poll == nil {
		return chain
	}
	out := chain
	out.Steps = slices.Clone(chain.Steps)
	for i := range out.Steps {
		st := &out.Steps[i]
		st.Poll = false
		if !st.Page {
			continue
		}
		st.Page = false
		st.Inputs = slices.Clone(st.Inputs)
		for j := range st.Inputs {
			if in := &st.Inputs[j]; in.Chosen.Kind == chainFromPage {
				in.Chosen.Kind = chainFromLiteral
				in.Expr = pageStartExpr(chain)
			}
		}
	}
	return out
}

// pageStartExpr is what the first page's input is written as when the pages are not walked.
func pageStartExpr(chain Chain) string {
	if chain.Pages != nil && chain.Pages.Style == pageCursor {
		return ""
	}
	if chain.Pages != nil && chain.Pages.Style == pageOffset {
		return "0"
	}
	return "1"
}
