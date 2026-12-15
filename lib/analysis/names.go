// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"strings"
	"unicode"

	"github.com/githugt/flowi/lib/graphqlx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// What a request's name says about it. The names are read as words, never a base URL or a path prefix, so two requests
// of one API that are about different things do not match, and two about the same thing do even when their addresses
// differ. Role and resource decide which requests are about one thing (see RelatedRequests) and where a typed id comes
// from (see SourcesFor).

// Roles a request's name gives it, which decide the order a related request is placed in: what makes a thing first.
const (
	RoleCreate = "create"
	RoleRead   = "read"
	RoleUpdate = "update"
	RoleDelete = "delete"
)

// VerbRole says what a verb that a request name starts with, or contains, does to the thing it names.
func VerbRole(w string) (string, bool) {
	switch w {
	case "create", "add", "new", "post", "register", "make", "insert", "submit", "place", "open", "seed", "setup":
		return RoleCreate, true
	case "get", "list", "fetch", "read", "show", "find", "search", "query", "view", "retrieve", "lookup", "browse", "check":
		return RoleRead, true
	case "update", "edit", "modify", "patch", "put", "set", "change", "replace", "pay", "confirm", "approve":
		return RoleUpdate, true
	case "delete", "remove", "destroy", "cancel", "clear", "drop", "revoke", "purge":
		return RoleDelete, true
	}
	return "", false
}

// isFillerWord says whether a word carries no resource: fillers join a verb to its object. Version words (v1) are
// dropped separately.
func isFillerWord(w string) bool {
	switch w {
	case "a", "an", "the", "of", "by", "for", "to", "from", "with", "and", "all", "one", "single", "many", "my", "id", "ids",
		"api", "rest", "request", "requests", "call", "endpoint":
		return true
	}
	return false
}

// NameWords splits a name into lower-case words: on spaces, underscores, hyphens, dots and slashes, between a lower-case
// letter and a capital (camelCase), at the end of an acronym ("HTTPServer" is "http", "server") and between letters and digits.
func NameWords(s string) []string {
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

// StemWord makes a word singular, so "orders", "order" and "ORDER" are one: -ies to -y, -ses/-xes/-ches/-shes to the word
// without -es, a final -s dropped, and words that end in -ss, -us or -is (status, address, analysis) left alone.
func StemWord(w string) string {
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

// ResourceWords are the stems of the words that name a thing: the words of s that are not verbs, fillers, versions or numbers.
func ResourceWords(s string) []string {
	var out []string
	for _, w := range NameWords(s) {
		// A letter alone is what "v2" leaves once it is split from its number.
		if _, verb := VerbRole(w); verb || isFillerWord(w) || isVersionWord(w) || len(w) < 2 || strings.Trim(w, "0123456789") == "" {
			continue
		}
		if st := StemWord(w); !slices.Contains(out, st) {
			out = append(out, st)
		}
	}
	return out
}

// RequestLabel is the words a request is known by: its name, else the last part of its path.
func RequestLabel(r model.Request) string {
	if r.Name != "" {
		return r.Name
	}
	return r.Path[strings.LastIndex(r.Path, "/")+1:]
}

// FolderLabel is the names of the folders a request sits in: the path without its last part.
func FolderLabel(r model.Request) string {
	i := strings.LastIndex(r.Path, "/")
	if i < 0 {
		return ""
	}
	return r.Path[:i]
}

// RoleOf is what a request does to its resource: the first verb in its name, else what its HTTP method does.
func RoleOf(r model.Request) string {
	for _, w := range NameWords(RequestLabel(r)) {
		if role, ok := VerbRole(w); ok {
			return role
		}
	}
	switch MethodOf(r) {
	case "POST":
		return RoleCreate
	case "PUT", "PATCH":
		return RoleUpdate
	case "DELETE":
		return RoleDelete
	}
	return RoleRead
}

// ResourcesOf is what a request is about, by its names alone: the resource words of its name, and, for a name that is
// only a verb ("Create" in a folder "Orders"), those of its folders. folder is the folders' own resource words.
func ResourcesOf(r model.Request) (name, folder []string) {
	folder = ResourceWords(FolderLabel(r))
	name = ResourceWords(RequestLabel(r))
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

// RoleRank is where a role comes in the order requests make sense to send: create, read, update, delete. -1 is no role.
func RoleRank(role string) int {
	switch role {
	case RoleCreate:
		return 0
	case RoleRead:
		return 1
	case RoleUpdate:
		return 2
	case RoleDelete:
		return 3
	}
	return -1
}

// WriteRule says how sending a version changes data: the words for it ("POST", "GraphQL mutation") and whether it does.
// The library's rule is flowi.WritesOf; it is passed in because that function lives where this package cannot import.
type WriteRule func(v model.RequestVersion) (what string, writes bool)

// RequestWrites says how sending the request changes data, "" for a read. It is the library's rule (any HTTP method but
// GET, HEAD and OPTIONS, a GraphQL mutation, a call, a message...) with one refinement, kept here and nowhere else: a
// request that signs in is not a write of data. A login is a POST, and warning "this flow changes data" for every flow
// that starts with one taught people to ignore the warning that matters. The library's own rule is untouched, so the
// question before a run in a protected environment still lists a login among the steps.
//
// Before: the chain dialog warned about the login step because it is a POST, and called a flow that only signed in and
// read "writes data".
func RequestWrites(r model.Request, tokenURLs map[string]bool, rule WriteRule) string {
	if len(r.Versions) == 0 {
		return ""
	}
	v := r.Versions[DefaultVersion(r)]
	what, writes := rule(v)
	if !writes || LooksLikeSignIn(r, v, tokenURLs) {
		return ""
	}
	return what
}

// signInWords are the names, compared with only letters and digits kept and lower-cased (so "Sign in", "sign-in" and
// "signIn" are one), that mean a request signs in or fetches a token. The match is of the whole last part of a path or
// of the whole name: "login" and "auth/login" qualify, "login-history", "signup", "register", "users" and the plural
// "tokens" (which can make a record of a token) do not.
func signInWords() []string {
	return []string{"login", "logon", "signin", "authenticate", "authorize", "auth", "token", "oauth", "oauth2", "refreshtoken", "accesstoken"}
}

// LooksLikeSignIn says whether a POST is a sign-in and so not a write of data: its URL ends in a sign-in word, its
// name or the last part of its path is one, it is sent to the token address of an OAuth 2.0 authentication of the
// collection, or it is a GraphQL mutation named like one. It is deliberately narrow: anything else, including a
// request that merely returns a token (a sign-up does), stays a write.
func LooksLikeSignIn(r model.Request, v model.RequestVersion, tokenURLs map[string]bool) bool {
	switch v.Family() {
	case model.FamilyGraphQL:
		op, err := graphqlx.Select(v.Body.GraphQL.Query, v.Body.GraphQL.Operation)
		return err == nil && op.Kind == graphqlx.Mutation && isSignInWord(op.Name)
	case model.FamilyHTTP:
		if !strings.EqualFold(v.Method, "POST") {
			return false
		}
		return isSignInWord(LastLiteralSegment(v.URL)) || isSignInWord(r.Name) || isSignInWord(r.Path[strings.LastIndex(r.Path, "/")+1:]) || tokenURLs[SameAddress(v.URL)]
	}
	return false
}

func isSignInWord(name string) bool { return slices.Contains(signInWords(), CompactName(name)) }

// CompactName keeps the letters and digits of a name, lower-cased: "Sign-In" is "signin".
func CompactName(name string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(name) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// LastLiteralSegment is the last part of a URL's path ("{{env.base}}/v1/login?x=1" is "login"), or "" when that part is
// a template ("{{order_id}}") or there is none.
func LastLiteralSegment(raw string) string {
	path := SameAddress(raw)
	seg := path[strings.LastIndex(path, "/")+1:]
	if strings.Contains(seg, "{{") || strings.Contains(seg, "}}") {
		return ""
	}
	return seg
}

// SameAddress is a URL as it is compared with a token address: no query, no fragment, no trailing slash, no spaces.
func SameAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	raw, _, _ = template.CutOutside(raw, '#')
	raw, _, _ = template.CutOutside(raw, '?')
	return strings.TrimRight(raw, "/")
}

// OAuthTokenURLs lists the token addresses of the OAuth 2.0 authentications the collection defines: the named ones and
// the ones written in a request's own auth block. Each is written as it is in the file (templates included), and
// matched only against a request URL written the same way.
func OAuthTokenURLs(c model.Collection) map[string]bool {
	out := map[string]bool{}
	add := func(a *model.Auth) {
		if a == nil || a.Type != model.AuthOAuth2 {
			return
		}
		for _, p := range a.Params {
			if p.Key == "token_url" && SameAddress(p.Value) != "" {
				out[SameAddress(p.Value)] = true
			}
		}
	}
	for _, na := range c.Auths {
		add(&na.Auth)
	}
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			add(v.Auth)
		}
	}
	return out
}

// DefaultVersionOf is the version a request opens on: the one its default names, else the first, and none for a request
// with no versions.
func DefaultVersionOf(r model.Request) model.RequestVersion {
	if len(r.Versions) == 0 {
		return model.RequestVersion{}
	}
	return r.Versions[DefaultVersion(r)]
}
