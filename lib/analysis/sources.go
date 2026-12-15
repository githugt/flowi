// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Where a typed value can come from. The links the Schemas tab works out cover values read by name from responses
// Flowi has seen; a typed id or token has no name, and a collection that was never sent has no responses. Here the
// typed values become inputs of the walk, with sources of their own: a request that makes the thing, one that lists it
// (an HTTP list, a database query, a data file) and, for a token, the sign-in.

// What a source does for the value it supplies.
const (
	HowMake = "make" // it creates the thing
	HowFind = "find" // it reads a list, a row or a message that holds one
	HowSign = "sign" // it signs in
)

// The statuses of a source that is neither a fact nor a plain suggestion.
const (
	LinkSeen    = "seen"    // a response of it held the very value that is typed in
	LinkAssumed = "assumed" // it was never sent: the field is where such a response usually holds it
	LinkUnseen  = "unseen"  // it was never sent, so which field holds the value is not known
)

// TypedInput is what the walk knows about an input that is a typed value.
type TypedInput struct {
	Literal string // as the request has it
	Token   bool
	Scheme  string // for a token: Bearer or Token
	Thing   string
}

// Facts is what is known of the responses of a collection's requests.
type Facts struct {
	Fields []SourceField
	Values RecordedValues // (request, field) → the values seen there
	Seen   map[string]bool
}

// FactsOf gathers the fields of the stored response schemas, of the stored responses (rows of a query included) and of
// the bodies learned by sending a request from the builder.
func FactsOf(c model.Collection, schemas []StoredSchema, records []engine.Record, learned map[string]any) Facts {
	f := Facts{Fields: SourceFieldsOf(schemas), Values: RecordedValues{}, Seen: map[string]bool{}}
	for _, s := range f.Fields {
		f.Seen[s.Request] = true
	}
	add := func(request string, body any) {
		WalkValues(body, "$", "", func(path, name string, v any) {
			f.Seen[request] = true
			key := [2]string{request, path}
			if f.Values[key] == nil {
				f.Values[key] = map[string]bool{}
			}
			f.Values[key][ScalarText(v)] = true
			if !slices.ContainsFunc(f.Fields, func(s SourceField) bool { return s.Request == request && s.Field == path }) {
				typ := "string"
				if _, isNumber := v.(float64); isNumber {
					typ = "number"
				}
				f.Fields = append(f.Fields, SourceField{Request: request, Field: path, Name: name, Type: typ})
			}
		})
	}
	for _, rec := range records {
		if rec.Body.Parsed() == nil || (rec.Kind == "" && (rec.Status < 200 || rec.Status > 299)) {
			continue
		}
		add(rec.RequestPath, rec.Body.Parsed())
	}
	for _, path := range slices.Sorted(maps.Keys(learned)) {
		add(path, learned[path])
	}
	byPath := requestsByPath(c)
	for i := range f.Fields {
		if r, ok := byPath[f.Fields[i].Request]; ok && f.Fields[i].Node == "" {
			f.Fields[i].Node = RequestNode(c, r)
		}
	}
	return f
}

func requestsByPath(c model.Collection) map[string]model.Request {
	out := map[string]model.Request{}
	for _, r := range c.Requests {
		out[r.Path] = r
	}
	return out
}

// thingsOf is what a request is about: the words of its name, its folders, its address and, for a query, its table.
func thingsOf(r model.Request) []string {
	name, folder := ResourcesOf(r)
	out := append(slices.Clone(name), folder...)
	v := DefaultVersionOf(r)
	if q := v.SQL(); q != nil {
		if m := fromTable.FindStringSubmatch(q.Query); m != nil {
			out = append(out, ResourceWords(m[1][strings.LastIndex(m[1], ".")+1:])...)
		}
	}
	if v.Async != nil {
		out = append(out, ResourceWords(v.Async.Channel)...)
	} else if res := ResourceOf(r); res != "" {
		out = append(out, ResourceWords(res)...)
	}
	return out
}

// IsAbout says whether a request is about thing. Of a thing of two words ("line-item") the last one counts.
func IsAbout(r model.Request, thing string) bool {
	words := ResourceWords(thing)
	return len(words) > 0 && slices.Contains(thingsOf(r), words[len(words)-1])
}

// ShallowID says whether a field is the id of the response, or of the items of the list it holds: $.id, $.data.id,
// $[].id, $.items[].id, $.rows[].id. A deeper "id" is some other thing's.
func ShallowID(path string) bool {
	trimmed := strings.TrimSuffix(path, ".id")
	return trimmed != path && strings.Count(trimmed, ".") <= 1 && strings.Count(trimmed, "[]") <= 1
}

// ListField splits a field of the items of a list into the list and the column: "$.rows[].sku" is "$.rows", "sku".
func ListField(path string) (list, column string, ok bool) {
	list, column, ok = strings.Cut(path, "[].")
	if !ok || strings.Contains(column, ".") || strings.Contains(column, "[]") || strings.Count(list, ".") > 1 {
		return "", "", false
	}
	return list, column, true
}

// IsTokenName says whether a field is named like a token (token, accessToken, jwt...).
func IsTokenName(name string) bool {
	switch CompactName(name) {
	case "token", "accesstoken", "idtoken", "jwt", "authtoken", "sessiontoken", "bearer":
		return true
	}
	return false
}

// matchesValue ranks how well a field of a request's response supplies a typed value: 3 it held that very value, 2 it
// is named like it, 1 it is the id of a request about the same thing, 0 it does not.
func matchesValue(s SourceField, r model.Request, t TypedValue, facts Facts) int {
	switch name := CompactName(s.Name); {
	case Distinctive(t.Literal) && facts.Values[[2]string{s.Request, s.Field}][t.Literal]:
		return 3
	case name == CompactName(t.Name) || (t.Thing != "" && name == CompactName(t.Thing)+"id") || (t.key != "" && t.spot != spotChannel && name == CompactName(t.key)):
		return 2
	case name == "id" && ShallowID(s.Field) && IsAbout(r, t.Thing):
		return 1
	}
	return 0
}

// SourcesFor lists the requests that could supply a typed value, the best first, and the ones that could once they
// have been sent. needs says a request reads a value of that name itself, so it cannot be where it comes from.
func SourcesFor(c model.Collection, request string, t TypedValue, facts Facts, tokenURLs map[string]bool, rule WriteRule, needs func(request, thing string) bool) (found []LinkSource, unseen []string) {
	type ranked struct {
		source LinkSource
		rank   int
	}
	var out []ranked
	for _, r := range c.Requests {
		if r.Path == request || len(r.Versions) == 0 {
			continue
		}
		v := DefaultVersionOf(r)
		signIn := LooksLikeSignIn(r, v, tokenURLs)
		if t.Token != signIn {
			continue
		}
		if t.Token {
			source := LinkSource{From: r.Path, Node: RequestNode(c, r), Status: LinkAssumed, How: HowSign, Reasons: []string{"it signs in"}}
			for _, s := range facts.Fields {
				if s.Request == r.Path && IsTokenName(s.Name) {
					source.Field, source.Status = s.Field, LinkSuggested
					break
				}
			}
			if source.Field == "" {
				if facts.Seen[r.Path] {
					continue // it answered, with no token in it
				}
				source.Field = "$.token"
				if last := CompactName(LastLiteralSegment(v.URL)); strings.Contains(last, "token") || strings.HasPrefix(last, "oauth") || tokenURLs[SameAddress(v.URL)] {
					source.Field = "$.access_token"
				}
			}
			out = append(out, ranked{source: source, rank: 1})
			continue
		}
		if v.Async != nil && v.Async.Send == nil {
			continue // waiting for a message to turn up is no way to find a value
		}
		writes := RequestWrites(r, tokenURLs, rule) != ""
		how := HowFind
		if writes {
			if RoleOf(r) != RoleCreate {
				continue
			}
			how = HowMake
		} else if needs(r.Path, t.Thing) {
			continue // "get an order" needs the order id it would be asked for
		}
		best, bestRank := SourceField{}, 0
		for _, s := range facts.Fields {
			if s.Request != r.Path {
				continue
			}
			rank := matchesValue(s, r, t, facts)
			if how == HowMake && rank == 2 && !IsAbout(r, t.Thing) {
				rank = 0 // creating a payment is no way to get the order id it was given
			}
			if rank > bestRank || (rank == bestRank && rank > 0 && len(s.Field) < len(best.Field)) {
				best, bestRank = s, rank
			}
		}
		source := LinkSource{From: r.Path, Node: RequestNode(c, r), Field: best.Field, Type: best.Type, Status: LinkSuggested, How: how}
		switch {
		case bestRank == 3:
			source.Status, source.Reasons = LinkSeen, []string{"a response of it held " + t.Literal}
		case bestRank > 0:
			source.Reasons = []string{"its response has " + best.Field}
		case facts.Seen[r.Path] || !IsAbout(r, t.Thing):
			continue
		case how == HowMake:
			source.Field, source.Status, source.Reasons = "$.id", LinkAssumed, []string{"not sent yet: a new one usually comes back with its id"}
		default:
			unseen = append(unseen, r.Path)
			continue
		}
		out = append(out, ranked{source: source, rank: bestRank})
	}
	slices.SortStableFunc(out, func(a, b ranked) int { return cmp.Compare(b.rank, a.rank) })
	byPath := requestsByPath(c)
	slices.SortStableFunc(unseen, func(a, b string) int { return cmp.Compare(listRank(byPath[a]), listRank(byPath[b])) })
	for _, o := range out {
		found = append(found, o.source)
	}
	return found, unseen
}

// listRank orders the requests worth sending to find a value: one whose name says it lists, then other reads, then
// queries of a database or a data file.
func listRank(r model.Request) int {
	switch {
	case DefaultVersionOf(r).SQL() != nil:
		return 2
	case slices.Contains(NameWords(RequestLabel(r)), "list"):
		return 0
	}
	return 1
}

// WithTypedInputs adds to the links what the builder needs on top of them: the typed ids and tokens of every request as
// inputs with their sources, and, for a value read by name that nothing seen supplies, the requests worth sending to
// find out.
func WithTypedInputs(c model.Collection, links Links, facts Facts, decisions []LinkDecision, configured map[string]bool, rule WriteRule) Links {
	byPath := requestsByPath(c)
	tokenURLs := OAuthTokenURLs(c)
	typed := map[string][]TypedValue{}
	for _, r := range c.Requests {
		typed[r.Path] = TypedValuesOf(r, func(name string) bool { return configured[name] })
	}
	needs := func(request, thing string) bool {
		words := ResourceWords(thing)
		same := func(other string) bool {
			o := ResourceWords(other)
			return len(o) > 0 && len(words) > 0 && o[len(o)-1] == words[len(words)-1]
		}
		if slices.ContainsFunc(typed[request], func(t TypedValue) bool { return !t.Token && same(t.Thing) }) {
			return true
		}
		return slices.ContainsFunc(links.Inputs, func(li LinkInput) bool { return li.Request == request && same(ThingOfKey(li.Name)) })
	}
	out := Links{Stale: links.Stale, Inputs: slices.Clone(links.Inputs)}
	for i := range out.Inputs {
		li := &out.Inputs[i]
		if len(li.Candidates) > 0 {
			continue
		}
		t := TypedValue{Name: li.Name, Thing: ThingOfKey(li.Name), Token: IsTokenName(li.Name)}
		_, li.Unseen = SourcesFor(c, li.Request, t, facts, tokenURLs, rule, needs)
	}
	wired := WiredLinks(c, byPath)
	for _, r := range c.Requests {
		for _, t := range typed[r.Path] {
			if slices.ContainsFunc(out.Inputs, func(li LinkInput) bool { return li.Request == r.Path && li.Name == t.Name }) {
				continue
			}
			li := LinkInput{Request: r.Path, Node: RequestNode(c, r), Name: t.Name, Where: []string{whereOf(t)}, State: InputNothing,
				Candidates: []LinkSource{}, Rejected: []LinkSource{},
				Typed: &TypedInput{Literal: t.Literal, Token: t.Token, Scheme: t.key, Thing: t.Thing}}
			found, unseen := SourcesFor(c, r.Path, t, facts, tokenURLs, rule, needs)
			for _, w := range wired[[2]string{r.Path, t.Name}] {
				found = slices.DeleteFunc(found, func(s LinkSource) bool { return s.From == w.from && s.Field == w.field })
				li.Candidates = append(li.Candidates, LinkSource{From: w.from, Node: RequestNode(c, byPath[w.from]), Field: w.field,
					Status: LinkWired, Reasons: []string{"a flow feeds it from here"}, Flows: w.flows, How: howOf(byPath[w.from], tokenURLs, rule)})
			}
			for _, d := range decisions {
				if d.Request == r.Path && d.Input == t.Name {
					found = slices.DeleteFunc(found, func(s LinkSource) bool { return s.From == d.From && s.Field == d.Field })
					if !d.Rejected {
						li.Candidates = append(li.Candidates, LinkSource{From: d.From, Node: RequestNode(c, byPath[d.From]), Field: d.Field,
							Status: LinkConfirmed, Reasons: []string{"confirmed by a person"}, How: howOf(byPath[d.From], tokenURLs, rule)})
					}
				}
			}
			li.Candidates, li.Unseen = append(li.Candidates, found...), unseen
			out.Inputs = append(out.Inputs, li)
		}
	}
	return out
}

// whereOf is the place of a typed value as the links name places; a URL is "url" so a delete is offered as cleanup.
func whereOf(t TypedValue) string {
	if t.spot == spotQuery {
		return "query " + t.key
	}
	return t.Where
}

func howOf(r model.Request, tokenURLs map[string]bool, rule WriteRule) string {
	switch {
	case LooksLikeSignIn(r, DefaultVersionOf(r), tokenURLs):
		return HowSign
	case RequestWrites(r, tokenURLs, rule) != "":
		return HowMake
	}
	return HowFind
}
