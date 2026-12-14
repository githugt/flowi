// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"maps"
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
	wired := WiredLinks(c, byPath)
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
				Status: LinkWired, Reasons: []string{"a flow feeds it from here"}, Flows: w.flows})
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
		var guesses []guess
		target := byPath[li.Request]
		seen := EvidenceFor(in.Records, values, target, li.Name, li.Where)
		for _, s := range sources {
			if s.Request == li.Request || taken[[2]string{s.Request, s.Field}] {
				continue
			}
			if score, reasons := ScoreLink(li.Name, target, s, byPath[s.Request], seen[[2]string{s.Request, s.Field}]); score > 0 {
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
		walkLeaves(s.Schema, "$", func(path, name, typ string) {
			if !slices.ContainsFunc(out, func(f SourceField) bool { return f.Request == s.Request && f.Field == path }) {
				out = append(out, SourceField{Request: s.Request, Node: s.Node, Field: path, Name: name, Type: typ})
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
	for _, name := range slices.Sorted(maps.Keys(props)) {
		sub, _ := props[name].(map[string]any)
		switch t := typeKey(sub); {
		case t == "string" || t == "number" || t == "boolean" || t == "number|string" || t == "string|number":
			visit(path+"."+name, name, t)
		case sub != nil:
			walkLeaves(sub, path+"."+name, visit)
		}
	}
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
// request extracts from its body is that extraction's path. "" for anything else (a header, the status).
func producedField(producer model.Request, rest []string) string {
	if len(producer.Versions) == 0 {
		return ""
	}
	if rest[0] == "body" {
		return bodyPath(rest[1:])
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
