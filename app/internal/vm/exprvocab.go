// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "strings"

// exprFunctions are the functions an expression can call, offered with their bracket open.
func exprFunctions() []Suggestion {
	return []Suggestion{
		{Insert: "len(", Detail: "how many items or characters"}, {Insert: "count(", Detail: "how many items pass a test"},
		{Insert: "map(", Detail: "work on every item of a list"}, {Insert: "filter(", Detail: "keep the items that pass a test"},
		{Insert: "any(", Detail: "does any item pass"}, {Insert: "all(", Detail: "do all items pass"},
		{Insert: "upper(", Detail: "upper case"}, {Insert: "lower(", Detail: "lower case"}, {Insert: "trim(", Detail: "cut spaces at both ends"},
		{Insert: "split(", Detail: "cut text into a list"}, {Insert: "join(", Detail: "join a list into text"}, {Insert: "replace(", Detail: "replace text"},
		{Insert: "hasPrefix(", Detail: "starts with"}, {Insert: "hasSuffix(", Detail: "ends with"},
		{Insert: "int(", Detail: "convert to a whole number"}, {Insert: "float(", Detail: "convert to a decimal number"},
		{Insert: "string(", Detail: "convert to text"}, {Insert: "toJSON(", Detail: "value as JSON text"}, {Insert: "fromJSON(", Detail: "JSON text as a value"},
		{Insert: "sum(", Detail: "add up a list of numbers"}, {Insert: "mean(", Detail: "average of a list"}, {Insert: "max(", Detail: "largest number"}, {Insert: "min(", Detail: "smallest number"},
		{Insert: "abs(", Detail: "distance from zero"}, {Insert: "round(", Detail: "nearest whole number"},
		{Insert: "first(", Detail: "first item of a list"}, {Insert: "last(", Detail: "last item of a list"}, {Insert: "sort(", Detail: "put a list in order"}, {Insert: "uniq(", Detail: "drop repeated items"},
		{Insert: "concat(", Detail: "join lists"}, {Insert: "keys(", Detail: "the names of a map"}, {Insert: "values(", Detail: "the values of a map"},
		{Insert: "now(", Detail: "the current time"}, {Insert: "date(", Detail: "read a date or date-time"}, {Insert: "duration(", Detail: "read a length of time such as 90s"},
		{Insert: "toBase64(", Detail: "encode text as Base64"}, {Insert: "fromBase64(", Detail: "decode Base64 text"},
	}
}

// exprKeywords are the words an expression reads besides names and functions.
func exprKeywords() []Suggestion {
	return []Suggestion{
		{Insert: "empty", Detail: "null, an empty text, list or map"}, {Insert: "contains", Detail: "text contains text"},
		{Insert: "matches", Detail: "text matches a pattern"}, {Insert: "startsWith", Detail: "text starts with text"}, {Insert: "endsWith", Detail: "text ends with text"},
		{Insert: "and", Detail: "both tests are true"}, {Insert: "or", Detail: "either test is true"}, {Insert: "not", Detail: "the test is false"},
		{Insert: "in", Detail: "is one of a list"}, {Insert: "true", Detail: ""}, {Insert: "false", Detail: ""}, {Insert: "null", Detail: ""},
	}
}

// ExpressionVocabulary lists what can start a word in an expression written in ctx: the names that
// context can read (up to a dot where the rest is the user's to choose, as in "nodes."), then the
// functions and keywords. The page filters it as the user types.
func ExpressionVocabulary(ctx ExprContext) []Suggestion {
	var out []Suggestion
	seen := map[string]bool{}
	add := func(s Suggestion) {
		if s.Insert == "" || seen[s.Insert] {
			return
		}
		seen[s.Insert] = true
		out = append(out, s)
	}
	for _, item := range ExpressionHelp(ctx).Names {
		for _, name := range strings.Split(item.Name, ", ") {
			if root, ok := nameRoot(name); ok {
				add(Suggestion{Insert: root, Detail: item.What})
			}
		}
	}
	for _, s := range exprFunctions() {
		add(s)
	}
	for _, s := range exprKeywords() {
		add(s)
	}
	return out
}

// nameRoot turns a help name into what is typed: "body.<field>" and "response.*" stop at the dot
// ("body."), and a generator, which only templates take, is left out.
func nameRoot(name string) (string, bool) {
	if strings.HasPrefix(name, "$") {
		return "", false
	}
	if i := strings.IndexAny(name, "<*"); i >= 0 {
		name = name[:i]
	}
	return name, name != ""
}
