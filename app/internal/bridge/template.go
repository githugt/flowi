// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

// SpanView is a run of a URL or template, with what it is for colouring
// (scheme, host, path, variable, unknown-variable, key, value…).
type SpanView struct {
	Text string `json:"text"`
	Part string `json:"part"`
	Pair int    `json:"pair"` // the key=value pair it belongs to, or -1
	// Note is what hovering a variable here says when the request itself knows the name (a default of its own, or
	// a value another send keeps), which the selected environment cannot say; "" otherwise.
	Note string `json:"note"`
	// Source says where a variable's value comes from (env, secret, generator, value or missing), for tinting it; "" for any other part.
	Source string `json:"source"`
}

// SuggestionView is one thing a template can be completed with.
type SuggestionView struct {
	Insert string `json:"insert"`
	Detail string `json:"detail"`
	// Apply is what picking it writes when that is more than Insert ("$int(min, max)"); "" means Insert.
	Apply string `json:"apply"`
}

// SuggestView is the suggestions for the template being typed. From and To
// are UTF-16 indices into the text (what the page counts in).
type SuggestView struct {
	From  int              `json:"from"`
	To    int              `json:"to"`
	Items []SuggestionView `json:"items"`
}

// utf16Index turns a byte offset of text into a UTF-16 index.
func utf16Index(text string, byteOffset int) int {
	byteOffset = min(max(byteOffset, 0), len(text))
	n := 0
	for _, r := range text[:byteOffset] {
		n += len(utf16.Encode([]rune{r}))
	}
	return n
}

// byteOffsetOf turns a UTF-16 index into a byte offset of text.
func byteOffsetOf(text string, index int) int {
	n := 0
	for i, r := range text {
		if n >= index {
			return i
		}
		n += len(utf16.Encode([]rune{r}))
	}
	return len(text)
}

// URLSpans colours a URL as typed: parts of the URL and which variables
// are defined (for the selected environment, and the request's own).
func (s *RequestService) URLSpans(node, text string) []SpanView {
	out := []SpanView{}
	kept := s.keptOf(node)
	s.with(node, func(o *openRequest) {
		vars, secrets := s.app.workspace.VariableNames()
		names := ownNamesOf(o, kept)
		known := knownWithOwn(vm.NewNameChecker(vars, secrets), names.all())
		for _, sp := range vm.TokenizeURL(text, known) {
			out = append(out, spanView(sp, names, vars))
		}
	})
	return out
}

// TemplateSpans colours text that is not a URL (a header, a query or form value, a topic): plain text, with each
// {{variable}} marked as defined or unknown. URLSpans would colour the same text as scheme, host and path.
func (s *RequestService) TemplateSpans(node, text string) []SpanView {
	out := []SpanView{}
	kept := s.keptOf(node)
	s.with(node, func(o *openRequest) {
		vars, secrets := s.app.workspace.VariableNames()
		names := ownNamesOf(o, kept)
		known := knownWithOwn(vm.NewNameChecker(vars, secrets), names.all())
		for _, sp := range vm.TemplateSpans(text, known) {
			out = append(out, spanView(sp, names, vars))
		}
	})
	return out
}

// VariableHintView is what hovering a {{variable}} chip shows, and what clicking an unset one would add.
type VariableHintView struct {
	Text string `json:"text"` // "base_url → https://api.example.com (from environment staging)"; a secret is ••••
	// Known is false for a name nothing defines.
	Known bool `json:"known"`
	// Environment is where a click would set it: the selected environment; "" when there is nothing to set.
	Environment string `json:"environment"`
	// Name and Secret are the row a click adds to that environment (as MissingVar holds them).
	Name   string `json:"name"`
	Secret bool   `json:"secret"`
}

// VariableHint describes the variable between the braces of a chip (expr, as written: env.base_url): its value in
// the selected environment and where that comes from, never a secret's value. For one that is not set it also says
// which row a click would add, to the selected environment.
func (s *RequestService) VariableHint(expr string) VariableHintView {
	h := s.app.workspace.DescribeVariable(expr)
	out := VariableHintView{Text: h.Text, Known: h.Known, Environment: h.Environment}
	if !h.Known && h.Environment != "" {
		m := missingVarOf(strings.TrimSpace(expr))
		out.Name, out.Secret = m.Name, m.Secret
		if m.Name == "" {
			out.Environment = ""
		}
	}
	return out
}

// Suggest offers what the template open before caret (a UTF-16 index) can
// be completed with: environment variables, secrets, the request's own
// variables and the built-in functions.
func (s *RequestService) Suggest(node, text string, caret int) SuggestView {
	v := SuggestView{Items: []SuggestionView{}}
	s.with(node, func(o *openRequest) {
		vars, secrets := s.app.workspace.VariableNames()
		var own []string
		for _, kv := range o.req.Current().Variables {
			if kv.Key != "" {
				own = append(own, kv.Key)
			}
		}
		var shared []string
		if coll, ok := s.app.workspace.Collection(o.req.Target().Collection); ok {
			for _, kv := range coll.Manifest.Variables {
				shared = append(shared, kv.Key)
			}
		}
		src := vm.RequestSource(vars, secrets, own, shared)
		src.Kept = keptItems(s.app.backend.KeptNames(o.req.Target()))
		c := vm.Suggest(text, byteOffsetOf(text, caret), src, vm.WithLimit(s.suggestMax()))
		v.From, v.To = utf16Index(text, c.From), utf16Index(text, c.To)
		for _, it := range c.Items {
			v.Items = append(v.Items, SuggestionView{Insert: it.Insert, Detail: it.Detail, Apply: it.Apply})
		}
	})
	return v
}

// suggestMax is ui.suggestions_max.
func (s *RequestService) suggestMax() int {
	if v, ok := s.app.backend.Settings("").Get("ui.suggestions_max"); ok {
		if n, isInt := v.Value.(int64); isInt {
			return int(n)
		}
	}
	return 3
}

// Complete offers what a template in the selected step can read (flow
// inputs, environment keys, secrets, outputs of earlier steps), for the
// template open before caret (a UTF-16 index).
func (s *FlowService) Complete(node, text string, caret int) SuggestView {
	v := SuggestView{Items: []SuggestionView{}}
	_ = s.edit(node, func(o *openFlow) error {
		all := s.completionsFor(node, o)
		byteCaret := byteOffsetOf(text, caret)
		matches, start := vm.Complete(text, byteCaret, all)
		v.From, v.To = utf16Index(text, start), utf16Index(text, byteCaret)
		for _, m := range matches {
			v.Items = append(v.Items, SuggestionView{Insert: m.Text, Detail: m.Detail})
		}
		return nil
	})
	return v
}

// ExpressionVocabulary lists what can start a word in an expression written in the given
// context (see vm.ExprContext): the names that context reads, functions and keywords. The page
// filters it as the user types, so no round trip is needed per key.
func (s *SystemService) ExpressionVocabulary(context string) []SuggestionView {
	out := []SuggestionView{}
	for _, it := range vm.ExpressionVocabulary(vm.ExprContext(context)) {
		out = append(out, SuggestionView{Insert: it.Insert, Detail: it.Detail})
	}
	return out
}

// completionsFor are the names the templates of the selected step of o can read: the backend's, and what a
// post-hook reads from the request's extract: block. The extracted names come first so that a failure of the
// backend's lookup, which the field can do without, does not take them away.
func (s *FlowService) completionsFor(node string, o *openFlow) []flowi.Completion {
	var all []flowi.Completion
	for _, name := range s.app.hooks.extractedFor(node) {
		if bareOK(name) {
			all = append(all, flowi.Completion{Text: name, Detail: "extracted from the response"})
		}
		all = append(all, flowi.Completion{Text: extractedRef(name), Detail: "extracted from the response"})
	}
	all = append(all, keptCompletions(s.app.hooks.keptFor(node))...)
	for _, name := range s.app.hooks.defaultsFor(node) {
		if bareOK(name) {
			all = append(all, flowi.Completion{Text: name, Detail: "request variable"})
		}
		all = append(all, flowi.Completion{Text: varsRef(name), Detail: "request variable"})
	}
	path := ""
	if o.selected != "" {
		path = o.doc.NodePath(o.selected)
	}
	named, err := s.app.backend.Completions(o.doc.Collection().Manifest.ID, o.doc.Draft(), path)
	if err != nil {
		return all // no names is no problem for the field
	}
	return append(all, named...)
}

// ExpressionNames lists the names an expression in the selected step can read, written out in
// full: flow inputs, environment keys, secrets, and the outputs of earlier steps, including body
// fields known from their pinned examples or last saved responses.
func (s *FlowService) ExpressionNames(node string) []SuggestionView {
	out := []SuggestionView{}
	_ = s.edit(node, func(o *openFlow) error {
		for _, c := range s.completionsFor(node, o) {
			out = append(out, SuggestionView{Insert: c.Text, Detail: c.Detail})
		}
		return nil
	})
	return out
}

// plainName is a name that can follow a dot in an expression.
var plainName = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]*$`)

// extractedRef writes how a post-hook reads the extracted value name: extracted.token, or extracted["example-id"]
// when the name has a character (a hyphen reads as a minus sign) that cannot follow a dot.
func extractedRef(name string) string {
	if plainName.MatchString(name) {
		return "extracted." + name
	}
	return "extracted[" + strconv.Quote(name) + "]"
}

// varsRef writes how a template reads the variable name from the catch-all: vars.page, or vars["my-page"] when the
// name has a character that cannot follow a dot.
func varsRef(name string) string {
	if plainName.MatchString(name) {
		return "vars." + name
	}
	return "vars[" + strconv.Quote(name) + "]"
}

// bareOK says name can be read bare: a name with a hyphen would read as a minus sign, so only the indexed form works.
func bareOK(name string) bool { return plainName.MatchString(name) }

// ExpressionNames lists the environment variables and the request's own variables an expression
// can read, written out in full ("env.base_url", "vars.page"), and the request's own variables as bare names.
func (s *RequestService) ExpressionNames(node string) []SuggestionView {
	out := []SuggestionView{}
	s.with(node, func(o *openRequest) {
		vars, _ := s.app.workspace.VariableNames()
		for _, n := range slices.Sorted(slices.Values(vars)) {
			out = append(out, SuggestionView{Insert: "env." + n, Detail: "environment"})
		}
		for _, kv := range o.req.Current().Variables {
			if kv.Key == "" {
				continue
			}
			if bareOK(kv.Key) {
				out = append(out, SuggestionView{Insert: kv.Key, Detail: "request variable"})
			}
			out = append(out, SuggestionView{Insert: varsRef(kv.Key), Detail: "request variable"})
		}
		for _, c := range keptCompletions(s.app.backend.KeptNames(o.req.Target())) {
			out = append(out, SuggestionView{Insert: c.Text, Detail: c.Detail})
		}
		// What the request is known to return, from its schema, examples or last saved response: no
		// send is needed to offer body.data.id.
		if fields, err := s.app.backend.ResponseFields(o.req.Target(), o.req.SelectedLabel()); err == nil {
			for _, f := range fields {
				out = append(out, SuggestionView{Insert: f.Text, Detail: f.Detail})
			}
		}
	})
	return out
}

// quote writes name as a double-quoted string for use between brackets.
func quote(name string) string { return strconv.Quote(name) }

// spanView is one span for the page: its part, and for a variable where its value comes from.
func spanView(sp vm.URLSpan, names ownNames, envVars []string) SpanView {
	v := SpanView{Text: sp.Text, Part: sp.Part.String(), Pair: sp.Pair, Note: names.noteFor(sp.Part.String(), sp.Text, envVars)}
	switch sp.Part {
	case vm.PartVariable:
		v.Source = vm.SourceOfExpr(strings.TrimSuffix(strings.TrimPrefix(sp.Text, "{{"), "}}"), v.Note != "")
	case vm.PartUnknownVariable:
		v.Source = vm.SourceMissing
	}
	return v
}
