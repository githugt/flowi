// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
)

// PageFindingPlace is one place a rule found something: the thing it is about, where in the file, and the request made
// from it when there is one to open.
type PageFindingPlace struct {
	What string `json:"what"` // "List pets (GET /pets)", "the API description", a component, a server
	File string `json:"file"` // relative to the collection
	Line int    `json:"line"` // 1-based; 0 when not known
	Path string `json:"path"` // the YAML path in the file; "" for a .proto file
	Node string `json:"node"` // the tree row of the request made from this operation; "" when none is known
}

// PageFindingGroup is one rule and everything it found, so what is wrong and how to put it right is said once.
type PageFindingGroup struct {
	Rule     string             `json:"rule"`     // operation-tags
	About    string             `json:"about"`    // what the rule asks for: "Every operation has a tag."
	Hint     string             `json:"hint"`     // how to put it right
	Severity string             `json:"severity"` // error | warning | note
	Count    int                `json:"count"`
	Places   []PageFindingPlace `json:"places"`
}

// specFindingsOf groups the spec linter's findings about this collection's files by rule: errors first, then warnings,
// then notes, the rule with most places first within each. total counts the problems among them (errors and warnings),
// errs the errors and notes the suggestions, which the rest of the page does not count.
//
// Before: the page listed every finding in a row of its own, so thirty operations with no tag said the same sentence
// thirty times, and a finding could not be followed to the request it was about.
func specFindingsOf(in pageInput, endpoints []PageEndpoint) (groups []PageFindingGroup, total, errs, notes int) {
	groups = []PageFindingGroup{}
	at := map[diag.Code]int{}
	for _, d := range in.SpecFindings {
		if !flowi.IsSpecDiagnostic(d) {
			continue
		}
		rel, err := filepath.Rel(in.Collection.Root, d.File)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		switch d.Severity {
		case diag.SeverityError:
			errs++
			total++
		case diag.SeverityNote:
			notes++
		default:
			total++
		}
		i, ok := at[d.Code]
		if !ok {
			msg, hint := diag.English().Message(d)
			rule, about := flowi.SpecRuleOf(d.Code)
			if rule == "" {
				rule, about = string(d.Code), msg
			}
			i = len(groups)
			at[d.Code] = i
			groups = append(groups, PageFindingGroup{Rule: rule, About: about, Hint: hint, Severity: d.Severity.String(), Places: []PageFindingPlace{}})
		}
		groups[i].Count++
		groups[i].Places = append(groups[i].Places, PageFindingPlace{
			What: findingSubject(d), File: filepath.ToSlash(rel), Line: d.Pos.Line, Path: d.Path, Node: nodeOfLocator(endpoints, d.Args["locator"]),
		})
	}
	rank := map[string]int{"error": 0, "warning": 1, "note": 2}
	sort.SliceStable(groups, func(a, b int) bool {
		if rank[groups[a].Severity] != rank[groups[b].Severity] {
			return rank[groups[a].Severity] < rank[groups[b].Severity]
		}
		return groups[a].Count > groups[b].Count
	})
	return groups, total, errs, notes
}

// findingSubject says what a finding is about, from the words its message was written with.
func findingSubject(d diag.Diagnostic) string {
	for _, k := range []string{"where", "component", "server", "path", "detail"} {
		if v := d.Args[k]; v != "" {
			return v
		}
	}
	return "the description as a whole"
}

// nodeOfLocator finds the request made from the operation a finding is about: "GET /pets" is the request that sends GET
// to a URL path ending in /pets (a base path before it is the server's, and a parameter is the same whichever way it is
// written), and "PUBLISH orders/created" the one on that channel. "" when none or more than one fits: a link to a
// guess would be worse than none.
func nodeOfLocator(endpoints []PageEndpoint, locator string) string {
	verb, where, ok := strings.Cut(locator, " ")
	if !ok || where == "" {
		return ""
	}
	want := normalPath(where)
	found := ""
	for _, e := range endpoints {
		if !strings.EqualFold(e.Verb, verb) && !isAsyncVerb(verb) {
			continue
		}
		got := normalPath(e.Where)
		if got == want || (strings.HasPrefix(where, "/") && strings.HasSuffix(got, want)) {
			if found != "" && found != e.Node {
				return ""
			}
			found = e.Node
		}
	}
	return found
}

// isAsyncVerb says whether the first word of a locator is an operation of a message API, which the request's own verb
// (its protocol) does not spell the same way.
func isAsyncVerb(v string) bool {
	return slices.Contains([]string{"PUBLISH", "SUBSCRIBE", "SEND", "RECEIVE"}, strings.ToUpper(v))
}

// normalPath writes the segments that are parameters ({id}, {{id}}, :id) all as {}.
func normalPath(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		if strings.ContainsAny(s, "{}") || strings.HasPrefix(s, ":") {
			segments[i] = "{}"
		}
	}
	return strings.Join(segments, "/")
}
