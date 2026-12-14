// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Where a typed value can come from. The links the Schemas tab works out cover values read by name from responses
// Flowi has seen; a typed id or token has no name, and a collection that was never sent has no responses. Here the
// typed values become inputs of the walk, with sources of their own: a request that makes the thing, one that lists it
// (an HTTP list, a database query, a data file) and, for a token, the sign-in.

// What a source does for the value it supplies.
const (
	howMake = "make" // it creates the thing
	howFind = "find" // it reads a list, a row or a message that holds one
	howSign = "sign" // it signs in
)

// The statuses of a source that is neither a fact nor a plain suggestion.
const (
	linkSeen    = "seen"    // a response of it held the very value that is typed in
	linkAssumed = "assumed" // it was never sent: the field is where such a response usually holds it
	linkUnseen  = "unseen"  // it was never sent, so which field holds the value is not known
)

// typedInput is what the walk knows about an input that is a typed value.
type typedInput struct {
	literal string // as the request has it
	token   bool
	scheme  string // for a token: Bearer or Token
	thing   string
}

// chainFacts is what is known of the responses of a collection's requests.
type chainFacts struct {
	fields []analysis.SourceField
	values analysis.RecordedValues // (request, field) → the values seen there
	seen   map[string]bool
}

// factsOf gathers the fields of the stored response schemas, of the stored responses (rows of a query included) and of
// the bodies learned by sending a request from the builder.
func factsOf(c model.Collection, schemas []schemaInput, records []engine.Record, learned map[string]any) chainFacts {
	f := chainFacts{fields: sourceFieldsOf(schemas), values: analysis.RecordedValues{}, seen: map[string]bool{}}
	for _, s := range f.fields {
		f.seen[s.Request] = true
	}
	add := func(request string, body any) {
		analysis.WalkValues(body, "$", "", func(path, name string, v any) {
			f.seen[request] = true
			key := [2]string{request, path}
			if f.values[key] == nil {
				f.values[key] = map[string]bool{}
			}
			f.values[key][analysis.ScalarText(v)] = true
			if !slices.ContainsFunc(f.fields, func(s analysis.SourceField) bool { return s.Request == request && s.Field == path }) {
				typ := "string"
				if _, isNumber := v.(float64); isNumber {
					typ = "number"
				}
				f.fields = append(f.fields, analysis.SourceField{Request: request, Field: path, Name: name, Type: typ})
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
	for i := range f.fields {
		if r, ok := byPath[f.fields[i].Request]; ok && f.fields[i].Node == "" {
			f.fields[i].Node = linkRequestNode(c, r)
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

func defaultVersionOf(r model.Request) model.RequestVersion {
	if len(r.Versions) == 0 {
		return model.RequestVersion{}
	}
	return r.Versions[pageDefaultVersion(r)]
}

// thingsOf is what a request is about: the words of its name, its folders, its address and, for a query, its table.
func thingsOf(r model.Request) []string {
	name, folder := resourcesOf(r)
	out := append(slices.Clone(name), folder...)
	v := defaultVersionOf(r)
	if q := v.SQL(); q != nil {
		if m := fromTable.FindStringSubmatch(q.Query); m != nil {
			out = append(out, resourceWords(m[1][strings.LastIndex(m[1], ".")+1:])...)
		}
	}
	if v.Async != nil {
		out = append(out, resourceWords(v.Async.Channel)...)
	} else if res := analysis.ResourceOf(r); res != "" {
		out = append(out, resourceWords(res)...)
	}
	return out
}

// isAbout says whether a request is about thing. Of a thing of two words ("line-item") the last one counts.
func isAbout(r model.Request, thing string) bool {
	words := resourceWords(thing)
	return len(words) > 0 && slices.Contains(thingsOf(r), words[len(words)-1])
}

// shallowID says whether a field is the id of the response, or of the items of the list it holds: $.id, $.data.id,
// $[].id, $.items[].id, $.rows[].id. A deeper "id" is some other thing's.
func shallowID(path string) bool {
	trimmed := strings.TrimSuffix(path, ".id")
	return trimmed != path && strings.Count(trimmed, ".") <= 1 && strings.Count(trimmed, "[]") <= 1
}

// listField splits a field of the items of a list into the list and the column: "$.rows[].sku" is "$.rows", "sku".
func listField(path string) (list, column string, ok bool) {
	list, column, ok = strings.Cut(path, "[].")
	if !ok || strings.Contains(column, ".") || strings.Contains(column, "[]") || strings.Count(list, ".") > 1 {
		return "", "", false
	}
	return list, column, true
}

func isTokenName(name string) bool {
	switch compactName(name) {
	case "token", "accesstoken", "idtoken", "jwt", "authtoken", "sessiontoken", "bearer":
		return true
	}
	return false
}

// matchesValue ranks how well a field of a request's response supplies a typed value: 3 it held that very value, 2 it
// is named like it, 1 it is the id of a request about the same thing, 0 it does not.
func matchesValue(s analysis.SourceField, r model.Request, t typedValue, facts chainFacts) int {
	switch name := compactName(s.Name); {
	case analysis.Distinctive(t.Literal) && facts.values[[2]string{s.Request, s.Field}][t.Literal]:
		return 3
	case name == compactName(t.Name) || (t.Thing != "" && name == compactName(t.Thing)+"id") || (t.key != "" && t.spot != spotChannel && name == compactName(t.key)):
		return 2
	case name == "id" && shallowID(s.Field) && isAbout(r, t.Thing):
		return 1
	}
	return 0
}

// sourcesFor lists the requests that could supply a typed value, the best first, and the ones that could once they
// have been sent. needs says a request reads a value of that name itself, so it cannot be where it comes from.
func sourcesFor(c model.Collection, request string, t typedValue, facts chainFacts, tokenURLs map[string]bool, needs func(request, thing string) bool) (found []PageLinkSource, unseen []string) {
	type ranked struct {
		source PageLinkSource
		rank   int
	}
	var out []ranked
	for _, r := range c.Requests {
		if r.Path == request || len(r.Versions) == 0 {
			continue
		}
		v := defaultVersionOf(r)
		signIn := looksLikeSignIn(r, v, tokenURLs)
		if t.Token != signIn {
			continue
		}
		if t.Token {
			source := PageLinkSource{From: r.Path, Node: linkRequestNode(c, r), Status: linkAssumed, how: howSign, Reasons: []string{"it signs in"}}
			for _, s := range facts.fields {
				if s.Request == r.Path && isTokenName(s.Name) {
					source.Field, source.Status = s.Field, linkSuggested
					break
				}
			}
			if source.Field == "" {
				if facts.seen[r.Path] {
					continue // it answered, with no token in it
				}
				source.Field = "$.token"
				if last := compactName(lastLiteralSegment(v.URL)); strings.Contains(last, "token") || strings.HasPrefix(last, "oauth") || tokenURLs[sameAddress(v.URL)] {
					source.Field = "$.access_token"
				}
			}
			out = append(out, ranked{source: source, rank: 1})
			continue
		}
		if v.Async != nil && v.Async.Send == nil {
			continue // waiting for a message to turn up is no way to find a value
		}
		writes := writesOf(r, tokenURLs) != ""
		how := howFind
		if writes {
			if roleOf(r) != roleCreate {
				continue
			}
			how = howMake
		} else if needs(r.Path, t.Thing) {
			continue // "get an order" needs the order id it would be asked for
		}
		best, bestRank := analysis.SourceField{}, 0
		for _, s := range facts.fields {
			if s.Request != r.Path {
				continue
			}
			rank := matchesValue(s, r, t, facts)
			if how == howMake && rank == 2 && !isAbout(r, t.Thing) {
				rank = 0 // creating a payment is no way to get the order id it was given
			}
			if rank > bestRank || (rank == bestRank && rank > 0 && len(s.Field) < len(best.Field)) {
				best, bestRank = s, rank
			}
		}
		source := PageLinkSource{From: r.Path, Node: linkRequestNode(c, r), Field: best.Field, Type: best.Type, Status: linkSuggested, how: how}
		switch {
		case bestRank == 3:
			source.Status, source.Reasons = linkSeen, []string{"a response of it held " + t.Literal}
		case bestRank > 0:
			source.Reasons = []string{"its response has " + best.Field}
		case facts.seen[r.Path] || !isAbout(r, t.Thing):
			continue
		case how == howMake:
			source.Field, source.Status, source.Reasons = "$.id", linkAssumed, []string{"not sent yet: a new one usually comes back with its id"}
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
	case defaultVersionOf(r).SQL() != nil:
		return 2
	case slices.Contains(nameWords(requestLabel(r)), "list"):
		return 0
	}
	return 1
}

// chainLinks adds to the links what the builder needs on top of them: the typed ids and tokens of every request as
// inputs with their sources, and, for a value read by name that nothing seen supplies, the requests worth sending to
// find out.
func chainLinks(c model.Collection, links PageLinks, facts chainFacts, decisions []flowi.LinkDecision, configured map[string]bool) PageLinks {
	byPath := requestsByPath(c)
	tokenURLs := oauthTokenURLs(c)
	typed := map[string][]typedValue{}
	for _, r := range c.Requests {
		typed[r.Path] = typedValuesOf(r, func(name string) bool { return configured[name] })
	}
	needs := func(request, thing string) bool {
		words := resourceWords(thing)
		same := func(other string) bool {
			o := resourceWords(other)
			return len(o) > 0 && len(words) > 0 && o[len(o)-1] == words[len(words)-1]
		}
		if slices.ContainsFunc(typed[request], func(t typedValue) bool { return !t.Token && same(t.Thing) }) {
			return true
		}
		return slices.ContainsFunc(links.Inputs, func(li PageLinkInput) bool { return li.Request == request && same(thingOfKey(li.Name)) })
	}
	out := PageLinks{Stale: links.Stale, Inputs: slices.Clone(links.Inputs)}
	for i := range out.Inputs {
		li := &out.Inputs[i]
		if len(li.Candidates) > 0 {
			continue
		}
		t := typedValue{Name: li.Name, Thing: thingOfKey(li.Name), Token: isTokenName(li.Name)}
		_, li.unseen = sourcesFor(c, li.Request, t, facts, tokenURLs, needs)
	}
	wired := wiredLinks(c, byPath)
	for _, r := range c.Requests {
		for _, t := range typed[r.Path] {
			if slices.ContainsFunc(out.Inputs, func(li PageLinkInput) bool { return li.Request == r.Path && li.Name == t.Name }) {
				continue
			}
			li := PageLinkInput{Request: r.Path, Node: linkRequestNode(c, r), Name: t.Name, Where: []string{whereOf(t)}, State: inputNothing,
				Candidates: []PageLinkSource{}, Rejected: []PageLinkSource{},
				typed: &typedInput{literal: t.Literal, token: t.Token, scheme: t.key, thing: t.Thing}}
			found, unseen := sourcesFor(c, r.Path, t, facts, tokenURLs, needs)
			for _, w := range wired[[2]string{r.Path, t.Name}] {
				found = slices.DeleteFunc(found, func(s PageLinkSource) bool { return s.From == w.from && s.Field == w.field })
				li.Candidates = append(li.Candidates, PageLinkSource{From: w.from, Node: linkRequestNode(c, byPath[w.from]), Field: w.field,
					Status: linkWired, Reasons: []string{"a flow feeds it from here"}, Flows: w.flows, how: howOf(byPath[w.from], tokenURLs)})
			}
			for _, d := range decisions {
				if d.Request == r.Path && d.Input == t.Name {
					found = slices.DeleteFunc(found, func(s PageLinkSource) bool { return s.From == d.From && s.Field == d.Field })
					if !d.Rejected {
						li.Candidates = append(li.Candidates, PageLinkSource{From: d.From, Node: linkRequestNode(c, byPath[d.From]), Field: d.Field,
							Status: linkConfirmed, Reasons: []string{"confirmed by a person"}, how: howOf(byPath[d.From], tokenURLs)})
					}
				}
			}
			li.Candidates, li.unseen = append(li.Candidates, found...), unseen
			out.Inputs = append(out.Inputs, li)
		}
	}
	return out
}

// whereOf is the place of a typed value as the links name places; a URL is "url" so a delete is offered as cleanup.
func whereOf(t typedValue) string {
	if t.spot == spotQuery {
		return "query " + t.key
	}
	return t.Where
}

func howOf(r model.Request, tokenURLs map[string]bool) string {
	switch {
	case looksLikeSignIn(r, defaultVersionOf(r), tokenURLs):
		return howSign
	case writesOf(r, tokenURLs) != "":
		return howMake
	}
	return howFind
}
