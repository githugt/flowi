// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"

	"github.com/githugt/flowi/app/internal/vm"
)

// The states of a candidate source.
const (
	linkWired     = "wired"     // a flow really feeds the input from that field
	linkConfirmed = "confirmed" // a person said so
	linkSuggested = "suggested" // the names and shapes fit; nothing has confirmed it
)

// The states an input as a whole can be in.
const (
	inputDisagree  = "disagree"  // flows feed it from different places
	inputAmbiguous = "ambiguous" // several suggestions fit about as well
	inputWired     = "wired"
	inputConfirmed = "confirmed"
	inputSuggested = "suggested"
	inputNothing   = "nothing" // nothing is known to produce it
)

// isGenericField says whether a field name is one that turns up in nearly every response, so matching one alone says little.
func isGenericField(f string) bool {
	switch f {
	case "id", "uuid", "name", "data", "value", "type", "status", "code", "key", "total", "count", "message", "result", "items":
		return true
	}
	return false
}

// maxSuggestions is how many suggestions an input shows. More than a few is noise.
const maxSuggestions = 3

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
	how     string   // for the chain builder: whether it makes the thing, finds one or signs in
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
	typed      *typedInput      // for the chain builder: the input is a value typed into the request, not a name it reads
	unseen     []string         // for the chain builder: requests that could supply it once they have been sent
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

// linksInput is what the links are worked out from.
type linksInput struct {
	Collection model.Collection
	Schemas    []schemaInput
	Decisions  []flowi.LinkDecision
	Configured map[string]bool // names an environment or the collection already gives a value
	Records    []engine.Record // the responses stored for the collection's requests, with the requests as sent
}

// sourceField is a scalar field of a response that a request's input could be filled from.
type sourceField struct {
	request string
	node    string
	field   string // $.a.b
	name    string // the last part, as written
	typ     string
}

// wiredSource is a field a flow feeds an input from.
type wiredSource struct {
	from, field string
	flows       []string
}

// guess is a suggestion with the score it was ranked by.
type guess struct {
	source PageLinkSource
	score  int
}

// linksOf works out, for each input a request reads, where its value could come from: flows that feed it (wired), what
// a person confirmed, and suggestions from names and shapes, with the reasons.
//
// Before: nothing said where an input's value came from, so a request reading {{orderId}} could not be checked against
// the response that makes it, and a collection with no flows had no answer at all.
func linksOf(in linksInput) PageLinks {
	c := in.Collection
	out := PageLinks{Inputs: []PageLinkInput{}, Stale: []PageLinkStale{}}
	byPath := map[string]model.Request{}
	for _, r := range c.Requests {
		byPath[r.Path] = r
	}
	values, recorded := storedValuesOf(in.Records)
	sources := withRecordedFields(c, sourceFieldsOf(in.Schemas), recorded)
	wired := wiredLinks(c, byPath)
	exists := map[[2]string]bool{} // request, input
	index := map[[2]string]int{}   // request, input → position in out.Inputs
	for _, r := range c.Requests {
		if len(r.Versions) == 0 {
			continue
		}
		v := r.Versions[pageDefaultVersion(r)]
		for _, ri := range analysis.RequestInputs(r.File, v) {
			if in.Configured[ri.Name] {
				continue
			}
			key := [2]string{r.Path, ri.Name}
			i, ok := index[key]
			if !ok {
				i = len(out.Inputs)
				index[key] = i
				exists[key] = true
				out.Inputs = append(out.Inputs, PageLinkInput{Request: r.Path, Node: linkRequestNode(c, r), Name: ri.Name, Where: []string{}, Candidates: []PageLinkSource{}, Rejected: []PageLinkSource{}})
			}
			if !slices.Contains(out.Inputs[i].Where, ri.Where) {
				out.Inputs[i].Where = append(out.Inputs[i].Where, ri.Where)
			}
		}
	}
	for i := range out.Inputs {
		li := &out.Inputs[i]
		taken := map[[2]string]bool{}
		for _, w := range wired[[2]string{li.Request, li.Name}] {
			taken[[2]string{w.from, w.field}] = true
			li.Candidates = append(li.Candidates, PageLinkSource{From: w.from, Node: linkRequestNode(c, byPath[w.from]), Field: w.field, Type: fieldType(sources, w.from, w.field),
				Status: linkWired, Reasons: []string{"a flow feeds it from here"}, Flows: w.flows})
		}
		for _, d := range in.Decisions {
			if d.Request != li.Request || d.Input != li.Name {
				continue
			}
			if d.Rejected {
				li.Rejected = append(li.Rejected, PageLinkSource{From: d.From, Node: linkRequestNode(c, byPath[d.From]), Field: d.Field, Type: fieldType(sources, d.From, d.Field), Status: "rejected", Reasons: []string{"rejected by a person"}, Flows: []string{}})
				taken[[2]string{d.From, d.Field}] = true
				continue
			}
			if !taken[[2]string{d.From, d.Field}] {
				taken[[2]string{d.From, d.Field}] = true
				li.Candidates = append(li.Candidates, PageLinkSource{From: d.From, Node: linkRequestNode(c, byPath[d.From]), Field: d.Field, Type: fieldType(sources, d.From, d.Field),
					Status: linkConfirmed, Reasons: []string{"confirmed by a person"}, Flows: []string{}})
			}
		}
		var guesses []guess
		target := byPath[li.Request]
		seen := evidenceFor(in.Records, values, target, *li)
		for _, s := range sources {
			if s.request == li.Request || taken[[2]string{s.request, s.field}] {
				continue
			}
			if score, reasons := scoreLink(li.Name, target, s, byPath[s.request], seen[[2]string{s.request, s.field}]); score > 0 {
				guesses = append(guesses, guess{score: score, source: PageLinkSource{From: s.request, Node: s.node, Field: s.field, Type: s.typ,
					Status: linkSuggested, Band: bandOf(score), Reasons: reasons, Flows: []string{}}})
			}
		}
		sort.SliceStable(guesses, func(a, b int) bool {
			if guesses[a].score != guesses[b].score {
				return guesses[a].score > guesses[b].score
			}
			return guesses[a].source.From+guesses[a].source.Field < guesses[b].source.From+guesses[b].source.Field
		})
		ambiguous := len(guesses) >= 2 && guesses[0].score >= 3 && guesses[0].score-guesses[1].score <= 1
		for i := 0; i < len(guesses) && i < maxSuggestions; i++ {
			li.Candidates = append(li.Candidates, guesses[i].source)
		}
		li.State = inputStateOf(li.Candidates, ambiguous)
	}
	fields := map[[2]string]bool{}
	for _, s := range sources {
		fields[[2]string{s.request, s.field}] = true
	}
	for _, d := range in.Decisions {
		why := ""
		switch {
		case !exists[[2]string{d.Request, d.Input}]:
			why = "the request no longer reads this input"
		case !fields[[2]string{d.From, d.Field}]:
			why = "that response field is no longer in the stored schemas"
		}
		if why != "" {
			out.Stale = append(out.Stale, PageLinkStale{Request: d.Request, Input: d.Input, From: d.From, Field: d.Field, Rejected: d.Rejected, Why: why})
		}
	}
	rank := map[string]int{inputDisagree: 0, inputAmbiguous: 1, inputSuggested: 2, inputNothing: 3, inputWired: 4, inputConfirmed: 5}
	sort.SliceStable(out.Inputs, func(a, b int) bool {
		x, y := out.Inputs[a], out.Inputs[b]
		if rank[x.State] != rank[y.State] {
			return rank[x.State] < rank[y.State]
		}
		return x.Request+"\x00"+x.Name < y.Request+"\x00"+y.Name
	})
	return out
}

func linkRequestNode(c model.Collection, r model.Request) string {
	return "r:" + string(c.Manifest.ID) + ":" + string(r.ID)
}

// inputStateOf says what an input's candidates add up to: flows that feed it from different places are a finding of
// their own, several fitting suggestions are ambiguous (and never picked for the person), and no candidate at all is
// nothing known to produce it.
func inputStateOf(cands []PageLinkSource, ambiguous bool) string {
	wired := map[string]bool{}
	confirmed, suggested := false, false
	for _, c := range cands {
		switch c.Status {
		case linkWired:
			wired[c.From+"\x00"+c.Field] = true
		case linkConfirmed:
			confirmed = true
		default:
			suggested = true
		}
	}
	switch {
	case len(wired) > 1:
		return inputDisagree
	case len(wired) == 1:
		return inputWired
	case confirmed:
		return inputConfirmed
	case suggested && ambiguous:
		return inputAmbiguous
	case suggested:
		return inputSuggested
	}
	return inputNothing
}

func fieldType(sources []sourceField, request, field string) string {
	for _, s := range sources {
		if s.request == request && s.field == field {
			return s.typ
		}
	}
	return ""
}

// sourceFieldsOf lists the scalar fields of the success responses (2xx) in the stored schemas: what an input could be
// filled from.
func sourceFieldsOf(in []schemaInput) []sourceField {
	var out []sourceField
	for _, s := range in {
		if s.Part.Kind != "response" || s.Part.Status < 200 || s.Part.Status > 299 {
			continue
		}
		walkLeaves(s.Schema, "$", func(path, name, typ string) {
			if !slices.ContainsFunc(out, func(f sourceField) bool { return f.request == s.Request && f.field == path }) {
				out = append(out, sourceField{request: s.Request, node: s.Node, field: path, name: name, typ: typ})
			}
		})
	}
	return out
}

// walkLeaves visits every scalar property of s with its path ($.a.b, [] for the items of a list), its name and type.
func walkLeaves(s map[string]any, path string, visit func(path, name, typ string)) {
	if items, ok := s["items"].(map[string]any); ok {
		walkLeaves(items, path+"[]", visit)
	}
	props, _ := s["properties"].(map[string]any)
	for _, name := range sortedKeys(props) {
		sub, _ := props[name].(map[string]any)
		switch t := typeKey(sub); {
		case t == "string" || t == "number" || t == "boolean" || t == "number|string" || t == "string|number":
			visit(path+"."+name, name, t)
		case sub != nil:
			walkLeaves(sub, path+"."+name, visit)
		}
	}
}

// wiredLinks finds, for each input of a request, the response fields flows feed it from: a step that calls the request
// with an input set from another step's output ({{nodes.create.body.id}}, or a value that step extracted by name).
func wiredLinks(c model.Collection, byPath map[string]model.Request) map[[2]string][]wiredSource {
	byID := map[model.ID]model.Request{}
	for _, r := range c.Requests {
		byID[r.ID] = r
	}
	resolve := func(ref model.Ref) (model.Request, bool) {
		if ref.Collection != "" {
			return model.Request{}, false
		}
		if r, ok := byID[ref.ID]; ok {
			return r, true
		}
		r, ok := byPath[ref.Path]
		return r, ok
	}
	out := map[[2]string][]wiredSource{}
	for _, f := range c.Flows {
		label := pageFlowLabel(f)
		requests := map[string]model.Request{} // node id → the request it calls
		var steps []model.Node
		var walk func(nodes []model.Node)
		walk = func(nodes []model.Node) {
			for _, n := range nodes {
				if n.Request != nil {
					if r, ok := resolve(n.Request.Request); ok && n.ID != "" {
						requests[n.ID] = r
					}
					steps = append(steps, n)
				}
				for _, children := range n.Children() {
					walk(children)
				}
			}
		}
		walk(f.Nodes)
		for _, n := range steps {
			target, ok := resolve(n.Request.Request)
			if !ok {
				continue
			}
			for _, kv := range n.Request.With {
				refs, err := template.References(kv.Value, false)
				if err != nil {
					continue
				}
				for _, ref := range refs {
					if len(ref.Path) < 3 || ref.Path[0] != "nodes" {
						continue
					}
					producer, ok := requests[ref.Path[1]]
					if !ok {
						continue
					}
					field := producedField(producer, ref.Path[2:])
					if field == "" {
						continue
					}
					key := [2]string{target.Path, kv.Key}
					i := slices.IndexFunc(out[key], func(w wiredSource) bool { return w.from == producer.Path && w.field == field })
					if i < 0 {
						out[key] = append(out[key], wiredSource{from: producer.Path, field: field})
						i = len(out[key]) - 1
					}
					if !slices.Contains(out[key][i].flows, label) {
						out[key][i].flows = append(out[key][i].flows, label)
					}
				}
			}
		}
	}
	for _, list := range out {
		for i := range list {
			slices.Sort(list[i].flows)
		}
	}
	return out
}

// producedField is the response body field a read of a step's output comes down to: body.a.b is $.a.b, and a name the
// request extracts from its body is that extraction's path. "" for anything else (a header, the status).
func producedField(producer model.Request, rest []string) string {
	if len(producer.Versions) == 0 {
		return ""
	}
	if rest[0] == "body" {
		return bodyPath(rest[1:])
	}
	v := producer.Versions[pageDefaultVersion(producer)]
	for _, e := range v.Extract {
		if e.Name == rest[0] && e.From == "body" {
			return bodyPath(strings.Split(strings.TrimPrefix(strings.TrimPrefix(e.Path, "$"), "."), "."))
		}
	}
	return ""
}

// bodyPath writes steps of a body path as $.a.b, with [] for an index.
func bodyPath(steps []string) string {
	out := "$"
	for _, s := range steps {
		if s == "" {
			continue
		}
		if _, err := strconv.Atoi(s); err == nil {
			out += "[]"
			continue
		}
		out += "." + s
	}
	if out == "$" {
		return ""
	}
	return out
}

// scoreLink says how well a response field fits as the source of an input, with the reasons. Either the name fits or a
// stored value was seen in both places for anything to be suggested; the resource and the verb only add to it.
func scoreLink(input string, target model.Request, s sourceField, source model.Request, seen bool) (int, []string) {
	n, f := normalName(input), normalName(s.name)
	resource := resourceOf(source)
	score := 0
	var reasons []string
	switch {
	case n == f && !isGenericField(f):
		score, reasons = 3, []string{"the name matches: " + s.name}
	case n == f:
		score, reasons = 1, []string{"only a common name matches (" + s.name + ")"}
	case (f == "id" || f == "uuid") && resource != "" && n == resource+f:
		score, reasons = 3, []string{"its resource, " + resource + ", returns " + s.name}
	case len(f) >= 4 && !isGenericField(f) && strings.HasSuffix(n, f):
		score, reasons = 2, []string{"the name ends with " + s.name}
	}
	if seen {
		score += evidencePoints
		reasons = append(reasons, "a value it was sent with turned up in a stored response of this request")
	}
	if score == 0 {
		return 0, nil
	}
	if tr, inPath := inputResource(target, input); tr != "" && tr == resource {
		score++
		reasons = append(reasons, "same resource: "+resource)
		if inPath && methodOf(source) == "POST" {
			score++
			reasons = append(reasons, "POST creates what this request reads")
		}
	}
	return score, reasons
}

func bandOf(score int) string {
	switch {
	case score >= 5:
		return "strong"
	case score >= 3:
		return "likely"
	}
	return "weak"
}

// normalName reduces userId, user_id and UserID to one form.
func normalName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func methodOf(r model.Request) string {
	if len(r.Versions) == 0 {
		return ""
	}
	return strings.ToUpper(r.Versions[pageDefaultVersion(r)].Method)
}

// resourceOf is what a request is about, from its URL: the last part of the path that is not itself a parameter,
// singular and normalised (/v1/orders/{{id}} is "order").
func resourceOf(r model.Request) string {
	if len(r.Versions) == 0 {
		return ""
	}
	segments := strings.Split(pageURLPath(r.Versions[pageDefaultVersion(r)].URL), "/")
	for i := len(segments) - 1; i >= 0; i-- {
		s := segments[i]
		if s == "" || strings.ContainsAny(s, "{}:") {
			continue
		}
		return singularName(s)
	}
	return ""
}

// schemasWithLinks is the Schemas tab: what is stored, and where the inputs of the requests could come from.
func schemasWithLinks(in pageInput) PageSchemas {
	out := schemasOf(in.Collection, in.Schemas)
	out.Links = linksOf(linksInput{Collection: in.Collection, Schemas: in.Schemas, Decisions: in.Decisions, Configured: configuredNames(in), Records: in.Records})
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

// inputResource is what the target request's input is about, and whether it sits in the path: the part of the path just
// before the placeholder that reads it (/orders/{{orderId}}/pay is "order", not "pay"), else what the request is about.
func inputResource(target model.Request, input string) (resource string, inPath bool) {
	if len(target.Versions) == 0 {
		return "", false
	}
	segments := strings.Split(pageURLPath(target.Versions[pageDefaultVersion(target)].URL), "/")
	for i, seg := range segments {
		if !strings.ContainsAny(seg, "{:") || !strings.Contains(strings.ToLower(seg), strings.ToLower(input)) {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if segments[j] != "" && !strings.ContainsAny(segments[j], "{}:") {
				return singularName(segments[j]), true
			}
		}
		return "", true
	}
	return resourceOf(target), false
}

// singularName is a path segment as one thing: orders is "order", categories "category".
func singularName(s string) string {
	n := normalName(s)
	switch {
	case strings.HasSuffix(n, "ies") && len(n) > 3:
		return n[:len(n)-3] + "y"
	case strings.HasSuffix(n, "s") && !strings.HasSuffix(n, "ss") && len(n) > 1:
		return n[:len(n)-1]
	}
	return n
}
