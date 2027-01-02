// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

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
		secrets = append(secrets, s.app.pasted.Held(o.req.Current())...) // a pasted value not saved yet is still a value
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
		secrets = append(secrets, s.app.pasted.Held(o.req.Current())...)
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
	if name, ok := strings.CutPrefix(strings.TrimSpace(expr), "secret."); ok {
		held := false
		s.app.actor.Do(func() { held = s.app.pasted.Value(name) != "" })
		if held {
			return VariableHintView{Text: name + " → •••• (pasted, held until Flowi closes, not saved)", Known: true}
		}
	}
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
	limit := s.suggestMax() // the settings and the kept names are read off the UI goroutine
	kept := s.keptOf(node)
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
		src.Kept = keptItems(kept)
		c := vm.Suggest(text, byteOffsetOf(text, caret), src, vm.WithLimit(limit))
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
	l, found := s.lookupFor(node)
	if !found {
		return v
	}
	all := s.resolve(l)
	byteCaret := byteOffsetOf(text, caret)
	matches, start := vm.Complete(text, byteCaret, all)
	v.From, v.To = utf16Index(text, start), utf16Index(text, byteCaret)
	for _, m := range matches {
		v.Items = append(v.Items, SuggestionView{Insert: m.Text, Detail: m.Detail})
	}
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

// completionLookup is what completionsFor read of the open flow on the actor, for resolve to finish with the library:
// the names from the hooks that come before the kept ones and those after them, the request whose kept names to read,
// and what the backend needs to name what the selected step can read.
type completionLookup struct {
	before, after []flowi.Completion
	kept          flowi.RequestTarget
	hasKept       bool
	collection    model.ID
	draft         model.Flow
	path          string
}

// completionsFor reads what the templates of the selected step of o can read from the open documents: what a
// post-hook reads from the request's extract: block and the request's own variables. Call it on the actor; resolve
// then asks the library, which is not done there. Before: the kept names and the backend's names were read here.
func (s *FlowService) completionsFor(node string, o *openFlow) completionLookup {
	var l completionLookup
	for _, name := range s.app.hooks.extractedFor(node) {
		if bareOK(name) {
			l.before = append(l.before, flowi.Completion{Text: name, Detail: "extracted from the response"})
		}
		l.before = append(l.before, flowi.Completion{Text: extractedRef(name), Detail: "extracted from the response"})
	}
	l.kept, l.hasKept = s.app.hooks.keptTargetFor(node)
	for _, name := range s.app.hooks.defaultsFor(node) {
		if bareOK(name) {
			l.after = append(l.after, flowi.Completion{Text: name, Detail: "request variable"})
		}
		l.after = append(l.after, flowi.Completion{Text: varsRef(name), Detail: "request variable"})
	}
	if o.selected != "" {
		l.path = o.doc.NodePath(o.selected)
	}
	l.collection, l.draft = o.doc.Collection().Manifest.ID, o.doc.Draft()
	return l
}

// resolve is the names the templates of the selected step can read: the extracted ones come first so that a failure
// of the backend's lookup, which the field can do without, does not take them away. It calls the library: not on the actor.
func (s *FlowService) resolve(l completionLookup) []flowi.Completion {
	all := l.before
	if l.hasKept {
		all = append(all, keptCompletions(s.app.backend.KeptNames(l.kept))...)
	}
	all = append(all, l.after...)
	named, err := s.app.backend.Completions(l.collection, l.draft, l.path)
	if err != nil {
		return all // no names is no problem for the field
	}
	return append(all, named...)
}

// lookupFor reads the completion lookup of the open flow node, and says whether there is one.
func (s *FlowService) lookupFor(node string) (completionLookup, bool) {
	var l completionLookup
	found := false
	_ = s.edit(node, func(o *openFlow) error {
		l, found = s.completionsFor(node, o), true
		return nil
	})
	return l, found
}

// ExpressionNames lists the names an expression in the selected step can read, written out in
// full: flow inputs, environment keys, secrets, and the outputs of earlier steps, including body
// fields known from their pinned examples or last saved responses.
func (s *FlowService) ExpressionNames(node string) []SuggestionView {
	out := []SuggestionView{}
	l, found := s.lookupFor(node)
	if !found {
		return out
	}
	for _, c := range s.resolve(l) {
		out = append(out, SuggestionView{Insert: c.Text, Detail: c.Detail})
	}
	return out
}

// EarlierValueView is a value an earlier step gives, for the With list.
type EarlierValueView struct {
	Label    string `json:"label"`    // "token, from login", "body.data.id, from login"
	Name     string `json:"name"`     // what the row is called when picked
	Template string `json:"template"` // what reads it
}

// Earlier lists the values the steps before the selected one give: what their requests extract and the fields their
// responses are known to hold. It calls the library, so not on the actor.
//
// Before: passing a value on meant knowing how to write {{nodes.<step>.<name>}}; typing {{ in With offered nothing.
func (s *FlowService) Earlier(node string) []EarlierValueView {
	out := []EarlierValueView{}
	l, found := s.lookupFor(node)
	if !found {
		return out
	}
	for _, c := range s.resolve(l) {
		if v, ok := earlierValue(c); ok {
			out = append(out, v)
		}
	}
	return out
}

// earlierValue reads one completion as a value to pass on: nodes.<step>.<name> or deeper. What every step has (its
// status, headers, body and time) is left out, as it is seldom what a request is given.
func earlierValue(c flowi.Completion) (EarlierValueView, bool) {
	parts := strings.Split(c.Text, ".")
	if len(parts) < 3 || parts[0] != "nodes" || (len(parts) == 3 && (strings.HasSuffix(c.Detail, " output"))) {
		return EarlierValueView{}, false
	}
	// The label keeps the whole path: a response can hold "token" where the request also extracts one.
	return EarlierValueView{Label: fmt.Sprintf("%s, from %s", strings.Join(parts[2:], "."), parts[1]), Name: parts[len(parts)-1], Template: "{{" + c.Text + "}}"}, true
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
	var target flowi.RequestTarget
	var label string
	open := false
	s.with(node, func(o *openRequest) {
		target, label, open = o.req.Target(), o.req.SelectedLabel(), true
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
	})
	if !open {
		return out
	}
	// The kept names and what the request is known to return are read from the library, off the UI goroutine.
	for _, c := range keptCompletions(s.app.backend.KeptNames(target)) {
		out = append(out, SuggestionView{Insert: c.Text, Detail: c.Detail})
	}
	// What the request is known to return, from its schema, examples or last saved response: no
	// send is needed to offer body.data.id.
	if fields, err := s.app.backend.ResponseFields(target, label); err == nil {
		for _, f := range fields {
			out = append(out, SuggestionView{Insert: f.Text, Detail: f.Detail})
		}
	}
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
