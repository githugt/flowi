// SPDX-License-Identifier: Apache-2.0

package changes

// The secrets check.
//
// What "a secret leaking into a commit" can mean here. Flowi keeps a secret's value in the workspace vault, outside
// the repository: an environment file holds only the declaration (`password: {secret: true}`), a request holds
// {{secret.password}}. So a secret cannot leak through the vault. It leaks when a person types the value itself
// where text goes: a literal token in an Authorization header or a query parameter, a password in a JSON body,
// a client secret in an authentication's parameters, a key in a plain environment variable (a collection can ship
// environments/*.yaml, and those are committed), a password in a connection address. Those are what this check
// looks for, in the files that are about to be committed, and only for text the change adds: what an earlier commit
// already holds is history, not this commit's doing.
//
// It is a heuristic, written to be quiet about what is plainly not a credential and loud about what plainly is:
//   - high: the text has the shape of a known credential (a Stripe key, a GitHub token, a private key block), or it
//     is a literal Authorization value, or a password sits in a URL;
//   - medium: the name says credential (a header, parameter or variable called token, secret, password, key…) and the
//     value is a literal that is not a placeholder, or a random-looking string sits in a plain variable.
// A value that is a template ({{secret.x}}, {{env.x}}) is never flagged: that is where a credential belongs.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
)

type shape struct {
	re  *regexp.Regexp
	why string
}

// shapes are credentials that can be told by how they look. why completes "the text looks like …". Compiled once and
// only read afterwards. Before: eleven patterns were compiled on every call, and looksSecret runs for every value.
var shapes = sync.OnceValue(buildShapes) //nolint:gochecknoglobals // a read-only table built once

func buildShapes() []shape {
	return []shape{
		{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), "a private key"},
		{regexp.MustCompile(`\b[sr]k_(live|test)_[0-9A-Za-z]{16,}`), "a Stripe secret key"},
		{regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`), "an AWS access key id"},
		{regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[0-9A-Za-z]{30,}`), "a GitHub token"},
		{regexp.MustCompile(`\bgithub_pat_[0-9A-Za-z_]{40,}`), "a GitHub token"},
		{regexp.MustCompile(`\bglpat-[0-9A-Za-z_-]{20,}`), "a GitLab token"},
		{regexp.MustCompile(`\bxox[abprs]-[0-9A-Za-z-]{10,}`), "a Slack token"},
		{regexp.MustCompile(`https://hooks\.slack\.com/services/T[0-9A-Z]+/B[0-9A-Z]+/[0-9A-Za-z]+`), "a Slack webhook address"},
		{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`), "a Google API key"},
		{regexp.MustCompile(`\bSG\.[0-9A-Za-z_-]{20,}\.[0-9A-Za-z_-]{20,}`), "a SendGrid key"},
		{regexp.MustCompile(`\beyJ[0-9A-Za-z_-]{8,}\.eyJ[0-9A-Za-z_-]{8,}\.[0-9A-Za-z_-]{8,}`), "a signed token (a JWT)"},
	}
}

// shapeOf says what known credential text looks like, "" when it looks like none.
func shapeOf(text string) string {
	for _, s := range shapes() {
		if s.re.MatchString(text) {
			return s.why
		}
	}
	return ""
}

// looksSecret reports whether text is a credential or very likely one, by its shape or because it is a long random
// token. It is what keeps a value out of the displayed changes.
func looksSecret(text string) bool {
	return shapeOf(text) != "" || randomLooking(text)
}

var (
	ulid = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)
	uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	// tokenChars are what an API token is made of: letters, digits and a few separators, no spaces.
	tokenChars = regexp.MustCompile(`^[0-9A-Za-z_\-+/=.]+$`)
)

const (
	minRandomLen     = 24  // shorter text is too often a word, a name or a version
	minRandomEntropy = 3.6 // bits per character; English words and ids with a pattern sit below it
)

// randomLooking reports whether text reads like a generated token: long, made of token characters, with letters
// and digits mixed, and with the character spread of random text. A ULID or a UUID (the ids in every file) and a
// text with a space or a scheme are not.
func randomLooking(text string) bool {
	if len(text) < minRandomLen || !tokenChars.MatchString(text) || ulid.MatchString(text) || uuid.MatchString(text) {
		return false
	}
	classes := 0
	for _, has := range []func(rune) bool{isUpper, isLower, isDigit} {
		if strings.IndexFunc(text, has) >= 0 {
			classes++
		}
	}
	return classes >= 2 && entropy(text) >= minRandomEntropy
}

func isUpper(r rune) bool { return r >= 'A' && r <= 'Z' }
func isLower(r rune) bool { return r >= 'a' && r <= 'z' }
func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// entropy is the Shannon entropy of text in bits per character.
func entropy(text string) float64 {
	counts := map[rune]int{}
	n := 0
	for _, r := range text {
		counts[r]++
		n++
	}
	if n == 0 {
		return 0
	}
	h := 0.0
	for _, c := range counts {
		p := float64(c) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

// notCredentialSuffixes end a name that contains a credential word and still is not one: auth_type, token_url,
// secret_name, client_id.
func notCredentialSuffixes() []string {
	return []string{"type", "mode", "method", "scheme", "url", "uri", "endpoint", "host", "header", "location", "prefix",
		"algorithm", "grant", "scope", "realm", "audience", "name", "id", "expires", "expiry", "ttl", "format", "use", "enabled", "in"}
}

// credentialName reports whether name is a credential's name. credname's rule errs towards redaction; this one
// also drops the names that say what kind or where (token_url), because here a wrong flag is noise on a review.
func credentialName(name string) bool {
	if !credname.Sensitive(name) {
		return false
	}
	compact := strings.ToLower(strings.Join(strings.FieldsFunc(name, func(r rune) bool { return !isDigit(r) && !isLower(r) && !isUpper(r) }), ""))
	return !slices.ContainsFunc(notCredentialSuffixes(), func(s string) bool { return strings.HasSuffix(compact, s) && compact != s })
}

// placeholders are values people write where a credential goes, which are not one.
func placeholders() []string {
	return []string{"changeme", "change-me", "password", "secret", "token", "example", "demo", "test", "none", "null", "todo", "redacted", "your-api-key", "your_api_key", "xxxxxxxx"}
}

// isPlaceholder reports whether value is an obvious stand-in: a word from the list, a <tag>, or one repeated character.
func isPlaceholder(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	if slices.Contains(placeholders(), v) || strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">") || strings.HasPrefix(v, "$") {
		return true
	}
	return v != "" && strings.Trim(v, string(v[0])) == ""
}

// scheme literals of an Authorization value.
var authValue = regexp.MustCompile(`(?i)^(bearer|basic|token|digest|apikey)\s+\S{8,}`)

// verdict is why a value was flagged.
type verdict struct {
	level Level
	why   string
}

// judge decides whether value, written under name, is a credential. isPair says it is a row of a list (a header, a
// parameter, a variable), where a random-looking value is worth a look even under an innocent name.
func judge(name, value string, isPair bool) (verdict, bool) {
	v := strings.TrimSpace(value)
	if v == "" || importers.HasVar(v) || v == Hidden || v == importers.Redacted {
		return verdict{}, false
	}
	if why := shapeOf(v); why != "" {
		return verdict{LevelHigh, "the text looks like " + why}, true
	}
	if u, err := url.Parse(v); err == nil && u.Host != "" && u.User != nil {
		if pw, ok := u.User.Password(); ok && pw != "" && !importers.HasVar(pw) {
			return verdict{LevelHigh, "the address holds a password"}, true
		}
	}
	lower := strings.ToLower(name)
	if (lower == "authorization" || lower == "proxy-authorization") && authValue.MatchString(v) {
		return verdict{LevelHigh, "a literal value in the " + name + " header"}, true
	}
	if credentialName(name) && credentialLike(v) {
		if randomLooking(v) {
			return verdict{LevelHigh, "the name says credential and the value looks random"}, true
		}
		return verdict{LevelMedium, "the name says credential and the value is typed in"}, true
	}
	if isPair && randomLooking(v) {
		return verdict{LevelMedium, "the value looks like a generated token"}, true
	}
	return verdict{}, false
}

// credentialLike filters the values of credential-named fields: a placeholder, a short word, a URL without a
// password and text with spaces are not what leaks.
func credentialLike(v string) bool {
	const shortest = 6
	return len(v) >= shortest && !strings.ContainsAny(v, " \t\n") && !isPlaceholder(v) && !strings.Contains(v, "://")
}

// candidate is one piece of text of an item that judge looked at.
type candidate struct {
	where   string // "header Authorization (version 1)"
	kind    string // header, query parameter, variable… for the hint
	name    string
	value   string
	verdict verdict
	// list, version and row say where it sits: the field of the list it is a row of, the request version, and whether it is a
	// row of a list at all (a password in a URL and a field of a JSON body are not).
	list    string
	version string
	row     bool
}

// key identifies a finding across the old and the new file without keeping the value: where it is and a hash of it.
func (c candidate) key() string {
	sum := sha256.Sum256([]byte(c.value))
	return c.where + "\x00" + hex.EncodeToString(sum[:8])
}

// listWords name what a row of a list is, by the field the list is in.
func listWords() map[string]string {
	return map[string]string{"Headers": "header", "Query": "query parameter", "Form": "form field", "Params": "authentication parameter",
		"Vars": "variable", "Variables": "variable", "With": "step input", "Values": "step value", "Binding": "binding", "Multipart": "form field", "Inputs": "input", "Outputs": "output"}
}

type walker struct {
	out []candidate
}

type place struct {
	list    string // the field of the list the node is in ("Headers")
	version string // the request version it is in
	inBody  bool
}

// candidatesOf lists the strings of entity (a request, an environment, a flow…) that can hold a credential, with
// where each is. It reads the entity as its JSON form, so every field of every kind is looked at the same way.
func candidatesOf(entity any) []candidate {
	raw, err := json.Marshal(entity)
	if err != nil {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	w := &walker{}
	w.walk(v, "", place{})
	return w.out
}

func (w *walker) walk(v any, key string, ctx place) {
	switch x := v.(type) {
	case map[string]any:
		w.walkMap(x, ctx)
	case []any:
		for _, e := range x {
			w.walk(e, key, w.versionOf(key, e, ctx))
		}
	case string:
		w.leaf(key, x, ctx)
	}
}

// versionOf notes the version an element of Versions is.
func (w *walker) versionOf(key string, e any, ctx place) place {
	if m, ok := e.(map[string]any); ok && key == "Versions" {
		if label, ok := m["Label"].(string); ok {
			ctx.version = label
		}
	}
	return ctx
}

// isRow says a map is a key/value row (a header, a variable, a parameter) and gives its name and value.
func isRow(m map[string]any) (name, value string, ok bool) {
	for _, k := range []string{"Key", "Name"} {
		if n, isText := m[k].(string); isText {
			if val, isText := m["Value"].(string); isText {
				return n, val, true
			}
		}
	}
	return "", "", false
}

func (w *walker) walkMap(m map[string]any, ctx place) {
	if name, value, ok := isRow(m); ok {
		w.add(name, value, true, ctx)
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		child := ctx
		if _, isList := listWords()[k]; isList {
			child.list = k
		}
		if k == "Body" || k == "Send" {
			child.inBody = true
		}
		w.walk(m[k], k, child)
	}
}

// leaf judges a string field. A JSON body is read as JSON, so a password inside it is found by its key.
func (w *walker) leaf(key, value string, ctx place) {
	if key == "JSON" || strings.HasPrefix(strings.TrimSpace(value), "{") && ctx.inBody {
		var body any
		if json.Unmarshal([]byte(value), &body) == nil {
			w.walkBody(body, "", ctx)
			return
		}
	}
	w.add(key, value, false, ctx)
}

// walkBody walks a decoded JSON body: each string is judged under its own key.
func (w *walker) walkBody(v any, key string, ctx place) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			w.walkBody(x[k], k, ctx)
		}
	case []any:
		for _, e := range x {
			w.walkBody(e, key, ctx)
		}
	case string:
		c := ctx
		c.list = "body"
		w.add(key, x, true, c)
	}
}

func (w *walker) add(name, value string, row bool, ctx place) {
	v, flagged := judge(name, value, row)
	if !flagged {
		return
	}
	kind := "field"
	if word, ok := listWords()[ctx.list]; ok {
		kind = word
	} else if ctx.list == "body" {
		kind = "body field"
	}
	where := kind + " " + name
	if ctx.version != "" {
		where += " (version " + ctx.version + ")"
	}
	w.out = append(w.out, candidate{where: where, kind: kind, name: name, value: value, verdict: v, list: ctx.list, version: ctx.version, row: row})
}

// findings are the credentials in now that the file at the last commit (before) did not have.
func findings(now, before any) []Finding {
	return findingsOf(candidatesOf(now), candidatesOf(before))
}

// findingsOf are the candidates of now that are not among those of before, as findings, the worst first.
func findingsOf(now, before []candidate) []Finding {
	old := map[string]bool{}
	for _, c := range before {
		old[c.key()] = true
	}
	var out []Finding
	seen := map[string]bool{}
	for _, c := range now {
		k := c.key()
		if old[k] || seen[k] {
			continue
		}
		seen[k] = true
		f := Finding{Level: c.verdict.level, Where: c.where, Why: capital(c.verdict.why), Hint: hintFor(c.kind, c.name), Name: c.name, Version: c.version, SecretName: SecretName(c.name)}
		if c.row && slices.Contains(MovableLists(), c.list) {
			f.List = c.list
		}
		out = append(out, f)
	}
	slices.SortStableFunc(out, func(a, b Finding) int { return a.Level.Rank() - b.Level.Rank() })
	return out
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// hintFor says what to do about a credential written as text, by where it was written.
func hintFor(kind, name string) string {
	ref := "{{secret." + secretName(name) + "}}"
	if kind == "variable" {
		return "Make " + name + " a secret variable of the environment: its value then stays in your local vault and the file only declares it."
	}
	return "Write " + ref + " here and keep the value in your vault (Secrets screen), so the file holds no credential."
}

// MovableLists are the lists of a request version whose rows a flagged value can be moved out of: the headers, the
// query parameters, the form fields of the body and the version's own variables.
func MovableLists() []string { return []string{"Headers", "Query", "Form", "Variables"} }

// SecretName turns a field name into a name a secret can have: lower case, words joined by underscores.
func SecretName(name string) string { return secretName(name) }

// secretName turns a field name into a name a secret can have: lower case, words joined by underscores.
func secretName(name string) string {
	out := strings.ToLower(strings.Join(strings.FieldsFunc(name, func(r rune) bool { return !isDigit(r) && !isLower(r) && !isUpper(r) }), "_"))
	if out == "" {
		return "value"
	}
	return out
}

// StillFlagged says a value written under name is still one a review flags. The move to the vault checks it again just
// before it acts, so a value that was edited since the review is not taken for the one that was shown.
func StillFlagged(name, value string) bool {
	_, flagged := judge(name, value, true)
	return flagged
}

// AuthScheme splits a value such as "Bearer abc123" into its scheme ("Bearer ") and the secret part. A value with no
// scheme in front is all secret.
func AuthScheme(value string) (scheme, secret string) {
	if m := authValue.FindString(value); m != "" {
		if i := strings.IndexAny(value, " \t"); i > 0 {
			rest := strings.TrimLeft(value[i:], " \t")
			return value[:len(value)-len(rest)], rest
		}
	}
	return "", value
}
