// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/template"
)

// Generator is a $function the suggestions can offer.
type Generator struct {
	Name   string // without the $
	Detail string
	Args   string // the parameters as written after the name, "(min, max)"; "" when it takes none
}

// SuggestSource is what a template can read where the user is typing.
type SuggestSource struct {
	Env        []string // variables of the selected environment
	Secrets    []string
	Vars       []string   // the request's own variables ({{x}}, {{vars.x}})
	Collection []string   // the collection's variables ({{collection_var.x}})
	Kept       []KeptItem // values other sends keep for this request ({{x}}, {{saved.x}})
	Generators []Generator
}

// KeptItem is a name that an extract or set step keeps (keep:) for later sends, with where it comes from.
type KeptItem struct {
	Name   string
	Detail string // "kept by auth/login (collection)"
}

// Suggestion is one thing to insert: Insert is the expression without
// braces ("env.base_url", "$uuid-v4"). Apply is what picking it writes when that is more than Insert: a function that
// takes arguments is written with them, "$int(min, max)", for the person to replace; "" means Insert.
type Suggestion struct {
	Insert string
	Detail string
	Apply  string
}

// Completion is the suggestions for the template being typed. From and To
// are the byte range of the typed expression (after "{{" and any spaces,
// up to the caret).
type Completion struct {
	From, To int
	Items    []Suggestion
}

// SuggestOption changes how Suggest lists its answer. A caller builds the options it needs once and passes them on
// every call, so a test can ask for everything (Unbounded) where the app asks for the few that fit (WithLimit).
type SuggestOption func(*suggestConfig)

type suggestConfig struct {
	limit int // 0: every suggestion
}

// WithLimit stops the list after n suggestions; n of 0 or less lists every one.
func WithLimit(n int) SuggestOption {
	return func(c *suggestConfig) { c.limit = max(n, 0) }
}

// Unbounded lists every suggestion. It is what Suggest does with no option, and what a test of "is everything
// offered" asks for explicitly, so a limit added later cannot hide a missing name.
func Unbounded() SuggestOption { return WithLimit(0) }

// Suggest lists the suggestions for the template open before caret (a byte index into text): functions after
// "{{$", else the variables of the namespace typed so far, all of them after a bare "{{". Every suggestion is
// listed unless WithLimit says otherwise. Nothing when the caret is not inside an unclosed "{{".
func Suggest(text string, caret int, src SuggestSource, opts ...SuggestOption) Completion {
	var cfg suggestConfig
	for _, o := range opts {
		o(&cfg)
	}
	limit := cfg.limit
	caret = min(max(caret, 0), len(text))
	before := text[:caret]
	open := strings.LastIndex(before, "{{")
	if open < 0 || strings.Contains(before[open:], "}}") {
		return Completion{}
	}
	from := open + 2
	for from < caret && before[from] == ' ' {
		from++
	}
	typed := before[from:]
	var items []Suggestion
	for _, c := range candidates(typed, src) {
		if strings.HasPrefix(strings.ToLower(c.Insert), strings.ToLower(typed)) {
			items = append(items, c)
		}
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return Completion{From: from, To: caret, Items: items}
}

// candidates are what could follow the typed part: functions after a $,
// otherwise every namespace's names (each sorted).
func candidates(typed string, src SuggestSource) []Suggestion {
	if strings.HasPrefix(typed, "$") {
		out := make([]Suggestion, 0, len(src.Generators))
		for _, g := range src.Generators {
			s := Suggestion{Insert: "$" + g.Name, Detail: g.Detail}
			if g.Args != "" {
				s.Apply = s.Insert + g.Args
			}
			out = append(out, s)
		}
		slices.SortFunc(out, func(a, b Suggestion) int { return strings.Compare(a.Insert, b.Insert) })
		return out
	}
	// A bare name reads the catch-all first (a with value, a variable a step set, the request's default), then the
	// environment, so each name is offered once as it is typed, with where it comes from.
	var out []Suggestion
	seen := map[string]bool{}
	for _, n := range slices.Sorted(slices.Values(src.Vars)) {
		if !seen[n] {
			seen[n] = true
			out = append(out, Suggestion{Insert: n, Detail: "request variable"})
		}
	}
	for _, k := range src.Kept {
		if !seen[k.Name] {
			seen[k.Name] = true
			out = append(out, Suggestion{Insert: k.Name, Detail: k.Detail})
		}
	}
	for _, n := range slices.Sorted(slices.Values(src.Env)) {
		if !seen[n] {
			seen[n] = true
			out = append(out, Suggestion{Insert: n, Detail: "environment"})
		}
	}
	// The namespaces themselves, so typing "va" or "wi" finds vars. and with.; picking one keeps offering its names.
	// Before: only the names inside a namespace were offered, so "vars" found nothing in a request without variables
	// and "with" never found anything.
	for _, ns := range namespaces() {
		if !strings.HasPrefix(typed, ns.prefix) { // once "env." is typed, offering "env." again helps no one
			out = append(out, Suggestion{Insert: ns.prefix, Detail: ns.detail})
		}
	}
	for _, k := range src.Kept {
		out = append(out, Suggestion{Insert: "saved." + k.Name, Detail: k.Detail})
	}
	for _, ns := range []struct {
		prefix string
		names  []string
		detail string
	}{{"vars.", src.Vars, "request variable"}, {"with.", src.Vars, "value a flow step can pass"}, {"env.", src.Env, "environment"}, {"collection_var.", src.Collection, "collection variable"}, {"secret.", src.Secrets, "secret"}} {
		// with.<name> repeats the names of vars.<name>, so it is listed only once with. is typed.
		if ns.prefix == "with." && !strings.HasPrefix(typed, "with.") {
			continue
		}
		for _, n := range slices.Sorted(slices.Values(ns.names)) {
			out = append(out, Suggestion{Insert: ns.prefix + n, Detail: ns.detail})
		}
	}
	return out
}

// namespaces are the prefixes a template can read a name through, with what each holds.
func namespaces() []struct{ prefix, detail string } {
	return []struct{ prefix, detail string }{
		{"vars.", "this request's variables, and what hooks and earlier sends set"},
		{"with.", "values a flow step passes to this request"},
		{"saved.", "values kept by earlier sends"},
		{"env.", "variables of the selected environment"},
		{"collection_var.", "the collection's variables"},
		{"secret.", "secrets"},
	}
}

// BuiltinGenerators are the $functions the template engine offers.
func BuiltinGenerators() []Generator {
	var out []Generator
	for _, g := range template.Generators() {
		out = append(out, Generator{Name: g.Name, Detail: strings.TrimSpace(g.Args + " " + g.Description), Args: g.Args})
	}
	return out
}

// RequestSource is the suggestion source for a request of a collection:
// the environment's variables and secrets, the request's own variables, the
// collection's variables and the built-in functions.
func RequestSource(envVars, secrets, v, collection []string) SuggestSource {
	return SuggestSource{Env: envVars, Secrets: secrets, Vars: v, Collection: collection, Generators: BuiltinGenerators()}
}
