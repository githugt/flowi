// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"
	"unicode"

	"github.com/githugt/flowi/lib/model"
)

// The chain builder walks links to find what a request needs by value. Some requests need something to exist first
// without reading any value from it: listing orders is only worth sending once an order has been created. No link says
// so. What does is the names: "Create order", "List orders", "Get order" and "Cancel order" are about one thing.
//
// relatedRequests finds the requests whose names (and whose folders' names) are about the same resource as the goal, and
// ranks them. It reads names only: never a base URL, never a path prefix, so two requests of one API that are about
// different things do not match, and two about the same thing do even when their addresses differ.
//
// Before: the builder was offered only from a missing variable, and without a variable it had nothing to go on.

// Roles a request's name gives it, which decide the order a related request is placed in: what makes a thing first.
const (
	roleCreate = "create"
	roleRead   = "read"
	roleUpdate = "update"
	roleDelete = "delete"
)

// maxRelated bounds the suggestions: a long list is not a suggestion.
const maxRelated = 8

// ChainRelated is a request whose name says it belongs with the goal, offered as a step to add before it.
type ChainRelated struct {
	Request string `json:"request"` // the path
	Node    string `json:"node"`
	Name    string `json:"name"`
	Method  string `json:"method"`
	Role    string `json:"role"`   // create, read or update: what its name says it does to the resource
	Score   int    `json:"score"`  // how well the names match; the list is ordered by it
	Reason  string `json:"reason"` // "same resource: order"
	Chosen  bool   `json:"chosen"` // it is a step of the chain now
}

// verbRoles maps the verbs a request name starts with, or contains, to what it does to the thing it names.
var verbRoles = map[string]string{
	"create": roleCreate, "add": roleCreate, "new": roleCreate, "post": roleCreate, "register": roleCreate, "make": roleCreate,
	"insert": roleCreate, "submit": roleCreate, "place": roleCreate, "open": roleCreate, "seed": roleCreate, "setup": roleCreate,
	"get": roleRead, "list": roleRead, "fetch": roleRead, "read": roleRead, "show": roleRead, "find": roleRead, "search": roleRead,
	"query": roleRead, "view": roleRead, "retrieve": roleRead, "lookup": roleRead, "browse": roleRead, "check": roleRead,
	"update": roleUpdate, "edit": roleUpdate, "modify": roleUpdate, "patch": roleUpdate, "put": roleUpdate, "set": roleUpdate,
	"change": roleUpdate, "replace": roleUpdate, "pay": roleUpdate, "confirm": roleUpdate, "approve": roleUpdate,
	"delete": roleDelete, "remove": roleDelete, "destroy": roleDelete, "cancel": roleDelete, "clear": roleDelete, "drop": roleDelete,
	"revoke": roleDelete, "purge": roleDelete,
}

// fillerWords carry no resource: they join a verb to its object. Version words (v1) are dropped separately.
var fillerWords = map[string]bool{
	"a": true, "an": true, "the": true, "of": true, "by": true, "for": true, "to": true, "from": true, "with": true, "and": true,
	"all": true, "one": true, "single": true, "many": true, "my": true, "id": true, "ids": true, "api": true, "rest": true,
	"request": true, "requests": true, "call": true, "endpoint": true,
}

// nameWords splits a name into lower-case words: on spaces, underscores, hyphens, dots and slashes, between a lower-case
// letter and a capital (camelCase), at the end of an acronym ("HTTPServer" is "http", "server") and between letters and digits.
func nameWords(s string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
			continue
		case len(cur) > 0:
			prev := runes[i-1]
			next := rune(0)
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			lowerToUpper := unicode.IsLower(prev) && unicode.IsUpper(r)
			acronymEnd := unicode.IsUpper(prev) && unicode.IsUpper(r) && unicode.IsLower(next)
			letterDigit := unicode.IsLetter(prev) != unicode.IsLetter(r)
			if lowerToUpper || acronymEnd || letterDigit {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

// stemWord makes a word singular, so "orders", "order" and "ORDER" are one: -ies to -y, -ses/-xes/-ches/-shes to the word
// without -es, a final -s dropped, and words that end in -ss, -us or -is (status, address, analysis) left alone.
func stemWord(w string) string {
	n := len(w)
	switch {
	case n > 4 && strings.HasSuffix(w, "ies"):
		return w[:n-3] + "y"
	case n > 4 && (strings.HasSuffix(w, "ses") || strings.HasSuffix(w, "xes") || strings.HasSuffix(w, "zes") || strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "shes")):
		if strings.HasSuffix(w, "ses") && !strings.HasSuffix(w, "sses") && !strings.HasSuffix(w, "uses") {
			return w[:n-1] // "cases" is "case", not "cas"
		}
		return w[:n-2]
	case n > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "is"):
		return w[:n-1]
	}
	return w
}

// isVersionWord says whether a word is a version marker (v1, v2).
func isVersionWord(w string) bool {
	return len(w) >= 2 && w[0] == 'v' && strings.Trim(w[1:], "0123456789") == ""
}

// resourceWords are the stems of the words that name a thing: the words of s that are not verbs, fillers, versions or numbers.
func resourceWords(s string) []string {
	var out []string
	for _, w := range nameWords(s) {
		// A letter alone is what "v2" leaves once it is split from its number.
		if _, verb := verbRoles[w]; verb || fillerWords[w] || isVersionWord(w) || len(w) < 2 || strings.Trim(w, "0123456789") == "" {
			continue
		}
		if st := stemWord(w); !slices.Contains(out, st) {
			out = append(out, st)
		}
	}
	return out
}

// requestLabel is the words a request is known by: its name, else the last part of its path.
func requestLabel(r model.Request) string {
	if r.Name != "" {
		return r.Name
	}
	return r.Path[strings.LastIndex(r.Path, "/")+1:]
}

// folderLabel is the names of the folders a request sits in: the path without its last part.
func folderLabel(r model.Request) string {
	i := strings.LastIndex(r.Path, "/")
	if i < 0 {
		return ""
	}
	return r.Path[:i]
}

// roleOf is what a request does to its resource: the first verb in its name, else what its HTTP method does.
func roleOf(r model.Request) string {
	for _, w := range nameWords(requestLabel(r)) {
		if role, ok := verbRoles[w]; ok {
			return role
		}
	}
	switch methodOf(r) {
	case "POST":
		return roleCreate
	case "PUT", "PATCH":
		return roleUpdate
	case "DELETE":
		return roleDelete
	}
	return roleRead
}

// resourcesOf is what a request is about, by its names alone: the resource words of its name, and, for a name that is
// only a verb ("Create" in a folder "Orders"), those of its folders. folder is the folders' own resource words.
func resourcesOf(r model.Request) (name, folder []string) {
	folder = resourceWords(folderLabel(r))
	name = resourceWords(requestLabel(r))
	if len(name) == 0 {
		name = folder
	}
	return name, folder
}

func sharedWords(a, b []string) []string {
	var out []string
	for _, w := range a {
		if slices.Contains(b, w) && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// matchScore says how well a request's names match the goal's, and why: the words their names share count most, a
// name matching the other's folder next, and folders named alike least.
func matchScore(goalName, goalFolder, candName, candFolder []string) (int, string) {
	byName := sharedWords(goalName, candName)
	crossed := append(sharedWords(goalName, candFolder), sharedWords(candName, goalFolder)...)
	byFolder := sharedWords(goalFolder, candFolder)
	score := 4*len(byName) + 2*len(crossed) + len(byFolder)
	switch {
	case len(byName) > 0:
		return score, "same resource: " + strings.Join(byName, ", ")
	case len(crossed) > 0:
		return score, "its folder is named for the same resource: " + strings.Join(crossed, ", ")
	case len(byFolder) > 0:
		return score, "folders named alike: " + strings.Join(byFolder, ", ")
	}
	return 0, ""
}

var roleOrder = []string{roleCreate, roleRead, roleUpdate, roleDelete}

// relatedRequests ranks the requests of the collection whose names say they are about what the goal is about, best match
// first and, among equals, in the order they make sense to send (create, read, update). A request that removes things is
// not offered as a step before the goal (it is a cleanup, which the builder offers separately). inChain is the paths
// the links already put in the chain; chosen is the ones the person added.
func relatedRequests(c model.Collection, goal model.Request, inChain map[string]bool, chosen []string) []ChainRelated {
	goalName, goalFolder := resourcesOf(goal)
	if len(goalName) == 0 && len(goalFolder) == 0 {
		return []ChainRelated{}
	}
	out := []ChainRelated{}
	for _, r := range c.Requests {
		if r.Path == goal.Path {
			continue
		}
		role := roleOf(r)
		if role == roleDelete {
			continue
		}
		candName, candFolder := resourcesOf(r)
		score, reason := matchScore(goalName, goalFolder, candName, candFolder)
		if score == 0 {
			continue
		}
		isChosen := slices.Contains(chosen, r.Path)
		if inChain[r.Path] && !isChosen {
			continue // the links put it in the chain already: nothing to suggest
		}
		out = append(out, ChainRelated{Request: r.Path, Node: linkRequestNode(c, r), Name: requestName(r), Method: methodOf(r), Role: role, Score: score, Reason: reason, Chosen: isChosen})
	}
	slices.SortStableFunc(out, func(a, b ChainRelated) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		if ra, rb := slices.Index(roleOrder, a.Role), slices.Index(roleOrder, b.Role); ra != rb {
			return ra - rb
		}
		return strings.Compare(a.Request, b.Request)
	})
	if len(out) > maxRelated {
		out = out[:maxRelated]
	}
	return out
}

// orderedExtras puts the requests the person added in the order they are sent: what creates things first, then what
// reads, then what changes them; the order they were added in within each.
func orderedExtras(c model.Collection, goal string, extras []string) []string {
	byPath := map[string]model.Request{}
	for _, r := range c.Requests {
		byPath[r.Path] = r
	}
	var out []string
	for _, p := range extras {
		if _, ok := byPath[p]; ok && p != goal && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int {
		return slices.Index(roleOrder, roleOf(byPath[a])) - slices.Index(roleOrder, roleOf(byPath[b]))
	})
	return out
}
