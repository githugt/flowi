// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// keptDetail says where a kept name comes from, as a suggestion's detail or a hover note.
func keptDetail(k flowi.KeptName) string {
	if k.Scope == model.KeepRequest {
		return "kept by this request"
	}
	return fmt.Sprintf("kept by %s (%s)", k.Source, k.Scope)
}

// keptItems turns kept names into what the template suggester offers, a name once, the nearest scope first.
func keptItems(kept []flowi.KeptName) []vm.KeptItem {
	var out []vm.KeptItem
	for _, k := range kept {
		if !slices.ContainsFunc(out, func(i vm.KeptItem) bool { return i.Name == k.Name }) {
			out = append(out, vm.KeptItem{Name: k.Name, Detail: keptDetail(k)})
		}
	}
	return out
}

// keptCompletions offers kept names for an expression or a hook step: bare when the name can be written bare, and as
// saved.<name>.
func keptCompletions(kept []flowi.KeptName) []flowi.Completion {
	var out []flowi.Completion
	seen := map[string]bool{}
	for _, k := range kept {
		if seen[k.Name] {
			continue
		}
		seen[k.Name] = true
		if bareOK(k.Name) {
			out = append(out, flowi.Completion{Text: k.Name, Detail: keptDetail(k)})
		}
		out = append(out, flowi.Completion{Text: savedRef(k.Name), Detail: keptDetail(k)})
	}
	return out
}

// savedRef writes how a template reads the kept value name through its own namespace.
func savedRef(name string) string {
	if bareOK(name) {
		return "saved." + name
	}
	return "saved[" + quote(name) + "]"
}

// ownNames are the names a request knows by itself: its own variables, and what other sends keep for it.
type ownNames struct {
	vars []string
	kept []flowi.KeptName
}

// ownNamesOf takes kept from keptOf, read before the caller went onto the UI goroutine.
func ownNamesOf(o *openRequest, kept []flowi.KeptName) ownNames {
	n := ownNames{kept: kept}
	for _, kv := range o.req.Current().Variables {
		if kv.Key != "" {
			n.vars = append(n.vars, kv.Key)
		}
	}
	return n
}

// keptOf reads what other sends keep for the open request of node. It calls the library, so it is called off the UI
// goroutine. Before: the spans read it on the UI goroutine, at every keystroke.
func (s *RequestService) keptOf(node string) []flowi.KeptName {
	var t flowi.RequestTarget
	open := false
	s.with(node, func(o *openRequest) { t, open = o.req.Target(), true })
	if !open {
		return nil
	}
	return s.app.backend.KeptNames(t)
}

// all is every such name, for the "is it set" check.
func (n ownNames) all() []string {
	out := slices.Clone(n.vars)
	for _, k := range n.kept {
		out = append(out, k.Name)
	}
	return out
}

// noteFor is the hover note of a variable span (text is "{{name}}"): empty for anything but a variable the request
// itself knows and the environment does not define. A name the environment defines keeps the environment's note.
func (n ownNames) noteFor(part, text string, envNames []string) string {
	if part != "variable" {
		return ""
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "{{"), "}}"))
	if root, rest, ok := strings.Cut(name, "."); ok && (root == "vars" || root == "var" || root == "saved") {
		name = rest
	}
	if slices.Contains(envNames, name) {
		return ""
	}
	for _, k := range n.kept {
		if k.Name == name {
			return name + " → " + keptDetail(k) + ". Its value is there once that has run."
		}
	}
	if slices.Contains(n.vars, name) {
		return name + " → a default of this request."
	}
	return ""
}
