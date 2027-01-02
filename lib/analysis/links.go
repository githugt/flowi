// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// The states of a candidate source.
const (
	LinkWired     = "wired"     // a flow really feeds the input from that field
	LinkConfirmed = "confirmed" // a person said so
	LinkSuggested = "suggested" // the names and shapes fit; nothing has confirmed it
)

// The states an input as a whole can be in.
const (
	InputDisagree  = "disagree"  // flows feed it from different places
	InputAmbiguous = "ambiguous" // several suggestions fit about as well
	InputWired     = "wired"
	InputConfirmed = "confirmed"
	InputSuggested = "suggested"
	InputNothing   = "nothing" // nothing is known to produce it
)

// maxSuggestions is how many suggestions an input shows. More than a few is noise.
const maxSuggestions = 3

// LinkSource is one place an input's value could come from: a body field of another request's response.
type LinkSource struct {
	From    string // the request
	Node    string
	Field   string // $.id
	Type    string // string or number
	Status  string // wired, confirmed or suggested
	Band    string // strong, likely or weak, for a suggestion only
	Reasons []string
	Flows   []string // for a wired one: the flows that feed it so
	How     string   // for a typed value: whether it makes the thing, finds one or signs in (see SourcesFor)
}

// LinkInput is one value a request reads that has to come from outside it, and where it could come from.
type LinkInput struct {
	Request    string
	Node       string
	Name       string
	Where      []string // url, query page, header X …
	State      string
	Candidates []LinkSource
	Rejected   []LinkSource // suggestions a person said no to, kept so the answer can be taken back
	Typed      *TypedInput  // set when the input is a value typed into the request, not a name it reads
	Unseen     []string     // requests that could supply it once they have been sent
}

// LinkStale is a decision that no longer matches what the collection holds: the request, the input or the field it
// names is gone. It is kept, not dropped, so the person sees it.
type LinkStale struct {
	Request  string
	Input    string
	From     string
	Field    string
	Rejected bool
	Why      string
}

// Links is where the inputs of the requests could come from. Wired and confirmed are facts; suggested is a guess,
// and a guess feeds nothing: not a run, not an export, not a flow.
type Links struct {
	Inputs []LinkInput
	Stale  []LinkStale
}

// LinksInput is what the links are worked out from.
type LinksInput struct {
	Collection model.Collection
	Schemas    []StoredSchema
	Decisions  []LinkDecision
	Configured map[string]bool // names an environment or the collection already gives a value
	Records    []engine.Record // the responses stored for the collection's requests, with the requests as sent
}

// DeclaredFlowPrefix is where the OpenAPI importer writes the flows it makes from the links an API description declares
// between its operations.
const DeclaredFlowPrefix = "suggested/"

// wiredReason says why a wired source is trusted: a flow does it, and when every such flow is one the importer made from
// the API description's own links, the description says so.
func wiredReason(flows []string) string {
	if len(flows) > 0 && !slices.ContainsFunc(flows, func(f string) bool { return !strings.HasPrefix(f, DeclaredFlowPrefix) }) {
		return "the API description declares this link"
	}
	return "a flow feeds it from here"
}

// WiredSource is a field a flow feeds an input from.
type WiredSource struct {
	from, field string
	flows       []string
}

// guess is a suggestion with the score it was ranked by.
type guess struct {
	source LinkSource
	score  int
}

// ComputeLinks works out, for each input a request reads, where its value could come from: flows that feed it (wired), what
// a person confirmed, and suggestions from names and shapes, with the reasons.
//
// Before: nothing said where an input's value came from, so a request reading {{orderId}} could not be checked against
// the response that makes it, and a collection with no flows had no answer at all.
func ComputeLinks(in LinksInput) Links {
	c := in.Collection
	out := Links{Inputs: []LinkInput{}, Stale: []LinkStale{}}
	byPath := map[string]model.Request{}
	for _, r := range c.Requests {
		byPath[r.Path] = r
	}
	values, recorded := StoredValuesOf(in.Records)
	sources := WithRecordedFields(c, SourceFieldsOf(in.Schemas), recorded)
	sources = WithRecordedFields(c, sources, HeaderSourcesOf(in.Records))
	wired := WiredLinks(c, byPath)
	wanted := requestLeaves(in.Schemas)
	exists := map[[2]string]bool{} // request, input
	index := map[[2]string]int{}   // request, input → position in out.Inputs
	for _, r := range c.Requests {
		if len(r.Versions) == 0 {
			continue
		}
		v := r.Versions[DefaultVersion(r)]
		for _, ri := range RequestInputs(r.File, v) {
			if in.Configured[ri.Name] {
				continue
			}
			key := [2]string{r.Path, ri.Name}
			i, ok := index[key]
			if !ok {
				i = len(out.Inputs)
				index[key] = i
				exists[key] = true
				out.Inputs = append(out.Inputs, LinkInput{Request: r.Path, Node: RequestNode(c, r), Name: ri.Name, Where: []string{}, Candidates: []LinkSource{}, Rejected: []LinkSource{}})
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
			li.Candidates = append(li.Candidates, LinkSource{From: w.from, Node: RequestNode(c, byPath[w.from]), Field: w.field, Type: fieldType(sources, w.from, w.field),
				Status: LinkWired, Reasons: []string{wiredReason(w.flows)}, Flows: w.flows})
		}
		for _, d := range in.Decisions {
			if d.Request != li.Request || d.Input != li.Name {
				continue
			}
			if d.Rejected {
				li.Rejected = append(li.Rejected, LinkSource{From: d.From, Node: RequestNode(c, byPath[d.From]), Field: d.Field, Type: fieldType(sources, d.From, d.Field), Status: "rejected", Reasons: []string{"rejected by a person"}, Flows: []string{}})
				taken[[2]string{d.From, d.Field}] = true
				continue
			}
			if !taken[[2]string{d.From, d.Field}] {
				taken[[2]string{d.From, d.Field}] = true
				li.Candidates = append(li.Candidates, LinkSource{From: d.From, Node: RequestNode(c, byPath[d.From]), Field: d.Field, Type: fieldType(sources, d.From, d.Field),
					Status: LinkConfirmed, Reasons: []string{"confirmed by a person"}, Flows: []string{}})
			}
		}
		guesses := extractedSources(c, li.Request, li.Name, taken)
		for _, g := range guesses {
			taken[[2]string{g.source.From, g.source.Field}] = true
		}
		target := byPath[li.Request]
		seen := EvidenceFor(in.Records, values, target, li.Name, li.Where)
		for _, s := range sources {
			if s.Request == li.Request || taken[[2]string{s.Request, s.Field}] {
				continue
			}
			if score, reasons := ScoreLink(li.Name, target, s, byPath[s.Request], seen[[2]string{s.Request, s.Field}]); score > 0 {
				if want, ok := wantOf(wanted[li.Request], li.Name); ok {
					fits, bonus, why := fieldFits(s, want)
					if !fits {
						continue
					}
					score, reasons = score+bonus, append(reasons, why...)
				}
				guesses = append(guesses, guess{score: score, source: LinkSource{From: s.Request, Node: s.Node, Field: s.Field, Type: s.Type,
					Status: LinkSuggested, Band: BandOf(score), Reasons: reasons, Flows: []string{}}})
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
		fields[[2]string{s.Request, s.Field}] = true
	}
	// A decision about a value a request takes by name stands although no schema holds that field yet.
	for _, li := range out.Inputs {
		for _, g := range extractedSources(c, li.Request, li.Name, nil) {
			fields[[2]string{g.source.From, g.source.Field}] = true
		}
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
			out.Stale = append(out.Stale, LinkStale{Request: d.Request, Input: d.Input, From: d.From, Field: d.Field, Rejected: d.Rejected, Why: why})
		}
	}
	rank := map[string]int{InputDisagree: 0, InputAmbiguous: 1, InputSuggested: 2, InputNothing: 3, InputWired: 4, InputConfirmed: 5}
	sort.SliceStable(out.Inputs, func(a, b int) bool {
		x, y := out.Inputs[a], out.Inputs[b]
		if rank[x.State] != rank[y.State] {
			return rank[x.State] < rank[y.State]
		}
		return x.Request+"\x00"+x.Name < y.Request+"\x00"+y.Name
	})
	return out
}

// extractedScore ranks a value another request takes under the very name above anything guessed from names and shapes.
const extractedScore = 100

// simplePath is a JSONPath a template can read back: members and list positions only.
var simplePath = regexp.MustCompile(`^\$(\.[A-Za-z_][A-Za-z0-9_]*|\[[0-9]+\])+$`)

// extractedSources are the requests that take a value called name from their own response (an extract row), which is
// where a person meant it to come from.
//
// Before: a collection imported with "set the variable from this response" was told nothing links the two requests,
// only their names do.
func extractedSources(c model.Collection, request, name string, taken map[[2]string]bool) []guess {
	var out []guess
	for _, r := range c.Requests {
		if r.Path == request || len(r.Versions) == 0 {
			continue
		}
		for _, x := range r.Versions[DefaultVersion(r)].Extract {
			field := ""
			switch {
			case x.Name != name || x.Regex != "":
				continue
			case x.From == "body" && simplePath.MatchString(x.Path):
				field = x.Path
			case x.From == "header" && x.Header != "":
				field = HeaderPrefix + x.Header
			default:
				continue
			}
			if taken[[2]string{r.Path, field}] {
				continue
			}
			why := "it takes " + name + " from its response"
			if x.Keep == model.KeepCollection || x.Keep == model.KeepGlobal {
				why += " and keeps it for other requests"
			}
			out = append(out, guess{score: extractedScore, source: LinkSource{From: r.Path, Node: RequestNode(c, r), Field: field, Type: "string",
				Status: LinkSuggested, Band: BandOf(extractedScore), Reasons: []string{why}, Flows: []string{}}})
		}
	}
	return out
}

// wantOf is the field of a request's own body schema that an input reads: the one with its name.
func wantOf(leaves []leaf, input string) (leaf, bool) {
	n := NormalName(input)
	for _, l := range leaves {
		if NormalName(l.name) == n {
			return l, true
		}
	}
	return leaf{}, false
}

// inputStateOf says what an input's candidates add up to: flows that feed it from different places are a finding of
// their own, several fitting suggestions are ambiguous (and never picked for the person), and no candidate at all is
// nothing known to produce it.
func inputStateOf(cands []LinkSource, ambiguous bool) string {
	wired := map[string]bool{}
	confirmed, suggested := false, false
	for _, c := range cands {
		switch c.Status {
		case LinkWired:
			wired[c.From+"\x00"+c.Field] = true
		case LinkConfirmed:
			confirmed = true
		default:
			suggested = true
		}
	}
	switch {
	case len(wired) > 1:
		return InputDisagree
	case len(wired) == 1:
		return InputWired
	case confirmed:
		return InputConfirmed
	case suggested && ambiguous:
		return InputAmbiguous
	case suggested:
		return InputSuggested
	}
	return InputNothing
}

func fieldType(sources []SourceField, request, field string) string {
	for _, s := range sources {
		if s.Request == request && s.Field == field {
			return s.Type
		}
	}
	return ""
}

// SourceFieldsOf lists the scalar fields of the success responses (2xx) in the stored schemas: what an input could be
// filled from.
func SourceFieldsOf(in []StoredSchema) []SourceField {
	var out []SourceField
	for _, s := range in {
		if s.Kind != "response" || s.Status < 200 || s.Status > 299 {
			continue
		}
		walkLeavesOf(s.Schema, "$", "", func(l leaf) {
			if !slices.ContainsFunc(out, func(f SourceField) bool { return f.Request == s.Request && f.Field == l.path }) {
				out = append(out, SourceField{Request: s.Request, Node: s.Node, Field: l.path, Name: l.name, Type: l.typ, Format: l.format, Enum: l.enum, Schema: l.schema})
			}
		})
	}
	return out
}

// leaf is a scalar property of a schema with what the schema says about it.
type leaf struct {
	path, name, typ, format, schema string
	enum                            []string
}

// walkLeavesOf visits every scalar property of s with its path ($.a.b, [] for the items of a list), its type and the rest of
// what the schema says about it; schema is the title of the object the walk is in, "" while it has none.
func walkLeavesOf(s map[string]any, path, schema string, visit func(leaf)) {
	if title, ok := s["title"].(string); ok && title != "" {
		schema = title
	}
	if items, ok := s["items"].(map[string]any); ok {
		walkLeavesOf(items, path+"[]", schema, visit)
	}
	props, _ := s["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		sub, _ := props[name].(map[string]any)
		switch t := typeKey(sub); {
		case t == "string" || t == "number" || t == "boolean" || t == "number|string" || t == "string|number":
			format, _ := sub["format"].(string)
			visit(leaf{path: path + "." + name, name: name, typ: t, format: format, enum: enumOf(sub), schema: schema})
		case sub != nil:
			walkLeavesOf(sub, path+"."+name, schema, visit)
		}
	}
}

// enumOf is the allowed values of a schema as text, nil when it lists none.
func enumOf(s map[string]any) []string {
	list, _ := s["enum"].([]any)
	var out []string
	for _, v := range list {
		out = append(out, ScalarText(v))
	}
	return out
}

// fieldFits says whether a response field can fill an input that the target's own schema describes, with the reasons it
// fits better when it does. A different type, a different format (a uuid is not a date) or allowed values that share
// nothing rule it out; the same format, the same values or the same named schema back it.
//
// Before: a field was suggested for an input by its name alone, so a text "status" was offered for a number and a date for an id.
func fieldFits(src SourceField, want leaf) (ok bool, bonus int, reasons []string) {
	if src.Type != "" && want.typ != "" && !typesOverlap(src.Type, want.typ) {
		return false, 0, nil
	}
	if src.Format != "" && want.format != "" {
		if src.Format != want.format {
			return false, 0, nil
		}
		bonus++
		reasons = append(reasons, "both are "+src.Format)
	}
	if len(src.Enum) > 0 && len(want.enum) > 0 {
		if !slices.ContainsFunc(src.Enum, func(v string) bool { return slices.Contains(want.enum, v) }) {
			return false, 0, nil
		}
		bonus++
		reasons = append(reasons, "they allow the same values")
	}
	if src.Schema != "" && src.Schema == want.schema {
		bonus++
		reasons = append(reasons, "the same schema: "+src.Schema)
	}
	return true, bonus, reasons
}

// typesOverlap says whether two type keys ("string", "number|string") have a type in common.
func typesOverlap(a, b string) bool {
	for _, t := range strings.Split(a, "|") {
		if slices.Contains(strings.Split(b, "|"), t) {
			return true
		}
	}
	return false
}

// requestLeaves are the scalar fields of each request's own body schema, by the request's path.
func requestLeaves(schemas []StoredSchema) map[string][]leaf {
	out := map[string][]leaf{}
	for _, s := range schemas {
		if s.Kind != "request" {
			continue
		}
		walkLeavesOf(s.Schema, "$", "", func(l leaf) { out[s.Request] = append(out[s.Request], l) })
	}
	return out
}

// WiredLinks finds, for each input of a request, the response fields flows feed it from: a step that calls the request
// with an input set from another step's output ({{nodes.create.body.id}}, or a value that step extracted by name).
func WiredLinks(c model.Collection, byPath map[string]model.Request) map[[2]string][]WiredSource {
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
	out := map[[2]string][]WiredSource{}
	for _, f := range c.Flows {
		label := flowLabel(f)
		requests := map[string]model.Request{} // node id → the request it calls
		var steps []model.Node
		for n := range model.Walk(f.Nodes) {
			if n.Request != nil {
				if r, ok := resolve(n.Request.Request); ok && n.ID != "" {
					requests[n.ID] = r
				}
				steps = append(steps, n)
			}
		}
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
					i := slices.IndexFunc(out[key], func(w WiredSource) bool { return w.from == producer.Path && w.field == field })
					if i < 0 {
						out[key] = append(out[key], WiredSource{from: producer.Path, field: field})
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
// request extracts from its body is that extraction's path; a header is "header:name". "" for anything else (the status).
func producedField(producer model.Request, rest []string) string {
	if len(producer.Versions) == 0 {
		return ""
	}
	if rest[0] == "body" {
		return bodyPath(rest[1:])
	}
	if rest[0] == "headers" && len(rest) == 2 {
		return HeaderPrefix + strings.ToLower(rest[1])
	}
	v := producer.Versions[DefaultVersion(producer)]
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

// flowLabel is how a flow is named in the list of flows that feed an input: its path, else its name.
func flowLabel(f model.Flow) string {
	if f.Path != "" {
		return f.Path
	}
	return f.Name
}

// LinkDecision is a person's word about one candidate source of one input: confirmed, or rejected so it is not suggested
// again.
type LinkDecision struct {
	Request  string // the request that reads the input, by path
	Input    string // the input's name
	From     string // the request whose response would fill it, by path
	Field    string // the body field of that response, as $.a.b
	Rejected bool   // false: confirmed
}
