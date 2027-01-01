// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	idSegment      = regexp.MustCompile(`^\{\{id(_\d+)?\}\}$`)
	versionSegment = regexp.MustCompile(`^(v\d+|api)$`)
)

// notPlural says whether a word ends in s without being a plural.
func notPlural(w string) bool {
	switch w {
	case "status", "address", "access", "news", "series", "analysis", "bus":
		return true
	}
	return false
}

// NameFor names an endpoint from its method and path: "List orders" for GET /orders, "Get an order" for GET
// /orders/{{id}}. The second result is NameFromRule for a name made by the rules and NameFromPath for the plain
// method and path, which is what is left when the path does not read as a resource.
func NameFor(method, tpl string) (string, string) {
	method = strings.ToUpper(method)
	var segs []string
	for _, seg := range strings.Split(tpl, "/") {
		if seg != "" && !versionSegment.MatchString(seg) {
			segs = append(segs, seg)
		}
	}
	plain := method + " " + strings.NewReplacer("{{", "{", "}}", "}").Replace(tpl)
	if len(segs) == 0 {
		return plain, NameFromPath
	}
	last := segs[len(segs)-1]
	if idSegment.MatchString(last) {
		// /orders/{{id}}: one of a resource.
		if len(segs) < 2 {
			return plain, NameFromPath
		}
		noun := words(segs[len(segs)-2])
		one := article(singular(noun)) + singular(noun)
		switch method {
		case "GET":
			return "Get " + one, NameFromRule
		case "PUT", "PATCH":
			return "Update " + one, NameFromRule
		case "DELETE":
			return "Delete " + one, NameFromRule
		}
		return plain, NameFromPath
	}
	noun := words(last)
	var parent string // the resource it belongs to, when the path says so: /orders/{{id}}/items
	if len(segs) >= 3 && idSegment.MatchString(segs[len(segs)-2]) {
		parent = singular(words(segs[len(segs)-3]))
	}
	if isPlural(noun) {
		switch {
		case parent != "":
			of := " of " + article(parent) + parent
			switch method {
			case "GET":
				return "List " + noun + of, NameFromRule
			case "POST":
				return "Add " + article(singular(noun)) + singular(noun) + " to " + article(parent) + parent, NameFromRule
			case "DELETE":
				return "Delete " + noun + of, NameFromRule
			case "PUT", "PATCH":
				return "Update " + noun + of, NameFromRule
			}
		default:
			switch method {
			case "GET":
				return "List " + noun, NameFromRule
			case "POST":
				return "Create " + article(singular(noun)) + singular(noun), NameFromRule
			case "PUT", "PATCH":
				return "Update " + noun, NameFromRule
			case "DELETE":
				return "Delete " + noun, NameFromRule
			}
		}
		return plain, NameFromPath
	}
	// Not a plural: a single thing or an action (/auth/login, /orders/{{id}}/cancel, /health).
	switch {
	case parent != "" && method == "POST":
		return capital(noun) + " " + article(parent) + parent, NameFromRule
	case parent != "" && method == "GET":
		return "Get the " + noun + " of " + article(parent) + parent, NameFromRule
	case parent != "" && (method == "PUT" || method == "PATCH"):
		return "Change the " + noun + " of " + article(parent) + parent, NameFromRule
	case parent != "":
		return plain, NameFromPath
	case method == "POST":
		return capital(noun), NameFromRule
	case method == "GET":
		return "Get " + noun, NameFromRule
	}
	return plain, NameFromPath
}

// defaultFolder is the folder a request goes in by default: the first word of its path that is a name, or "" for none.
func defaultFolder(tpl string) string {
	for _, seg := range strings.Split(tpl, "/") {
		if seg == "" || idSegment.MatchString(seg) || versionSegment.MatchString(seg) {
			continue
		}
		return cleanFolder(seg)
	}
	return ""
}

// words turns a path segment into lower-case words: order-items → "order items".
func words(seg string) string {
	return strings.ToLower(strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(seg))
}

func isPlural(w string) bool {
	last := w[strings.LastIndex(w, " ")+1:]
	if len(last) < 3 || notPlural(last) {
		return false
	}
	return strings.HasSuffix(last, "s") && !strings.HasSuffix(last, "ss") && !strings.HasSuffix(last, "us") && !strings.HasSuffix(last, "is")
}

func singular(w string) string {
	if !isPlural(w) {
		return w
	}
	head, last := w[:strings.LastIndex(w, " ")+1], w[strings.LastIndex(w, " ")+1:]
	switch {
	case strings.HasSuffix(last, "ies"):
		last = strings.TrimSuffix(last, "ies") + "y"
	case strings.HasSuffix(last, "sses"), strings.HasSuffix(last, "xes"), strings.HasSuffix(last, "ches"), strings.HasSuffix(last, "shes"):
		last = strings.TrimSuffix(last, "es")
	default:
		last = strings.TrimSuffix(last, "s")
	}
	return head + last
}

// article is "a " or "an " for the word after it.
func article(w string) string {
	for _, sounds := range []string{"us", "uni", "eu", "one", "uti"} { // "a user", "a unit": they start with a "you" sound
		if strings.HasPrefix(w, sounds) {
			return "a "
		}
	}
	if w != "" && strings.ContainsRune("aeiou", unicode.ToLower([]rune(w)[0])) {
		return "an "
	}
	return "a "
}

func capital(w string) string {
	if w == "" {
		return w
	}
	r := []rune(w)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
