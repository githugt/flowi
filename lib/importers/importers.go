// SPDX-License-Identifier: Apache-2.0

// Package importers holds what the importers for other tools (Postman,
// Bruno, HAR, curl) share: the result and per-item report they return,
// the rule that keeps credentials out of imported files, and file-safe
// names. Each importer is a pure transform in a subpackage; the facade
// plans and writes files.
package importers

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/model"
)

// Result is what a document imports as. Paths are relative to requests/
// and flows/; Environment names become environments/<name>.yaml.
type Result struct {
	Requests     []model.Request
	Environments []model.Environment
	Flows        []model.Flow
	Auths        []model.NamedAuth // authentications a collection or folder sets, used by name; written to auths/
	Examples     []Example
	Items        []Item
}

// Item is one thing in the source (a request, a folder, an environment,
// a command) and what happened to it. A skipped item contributes nothing
// to the result; an imported one may still carry warnings.
type Item struct {
	Name    string
	Source  diag.Location
	Skipped bool
	Diags   diag.List
	// Held are the credentials replaced by a secret reference, with their values, for a caller that can offer to keep
	// them. It is never written to a file or shown.
	Held []Held `json:"-"`
}

// Held is a credential the source had and the result does not: the secret it was replaced by, and its value.
type Held struct{ Name, Value string }

// Hold is Redact for a value that a caller may offer to keep: it returns the reference to the secret the value goes
// into, and remembers the value in Held. A second, different value under one name gets its own secret (token_2).
func (it *Item) Hold(where, name, value string) string {
	return it.HoldAt(diag.Location{}, where, name, value)
}

// HoldAt is Hold reported at loc, as RedactAt.
func (it *Item) HoldAt(loc diag.Location, where, name, value string) string {
	if value == "" { // nothing to hold: the source had no value
		return it.RedactAt(loc, where, SecretName(name))
	}
	base := SecretName(name)
	if base == "" {
		base = "credential"
	}
	secret := base
	for n := 2; ; n++ {
		i := slices.IndexFunc(it.Held, func(h Held) bool { return h.Name == secret })
		if i < 0 {
			it.Held = append(it.Held, Held{Name: secret, Value: value})
			break
		}
		if it.Held[i].Value == value {
			break
		}
		secret = fmt.Sprintf("%s_%d", base, n)
	}
	return it.RedactAt(loc, where, secret)
}

// Example is a recorded response kept as a pinned example of a request:
// <request>.examples/<Name>.json, in the format engine.PinExample writes.
type Example struct {
	RequestPath string   `json:"-"`
	Name        string   `json:"-"`
	Version     string   `json:"version,omitempty"`
	Status      int      `json:"status"`
	Headers     []Header `json:"headers,omitempty"`
	Body        any      `json:"body"`
}

// Header is one example header.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Report adds a diagnostic to the item.
func (it *Item) Report(d diag.Diagnostic) {
	if d.File == "" {
		d.Location = it.Source
	}
	it.Diags = append(it.Diags, d)
}

// Unmapped reports something with no Flowi equivalent (FLW-IMPORT-001).
func (it *Item) Unmapped(what, how, detail string) {
	it.UnmappedAt(diag.Location{}, what, how, detail)
}

// UnmappedAt is Unmapped reported at loc.
func (it *Item) UnmappedAt(loc diag.Location, what, how, detail string) {
	it.Report(diag.New(diag.CodeImportUnmapped, loc, map[string]string{"what": what, "how": how, "detail": detail}))
}

// Skip marks the item skipped (FLW-IMPORT-005).
func (it *Item) Skip(detail string) {
	it.Skipped = true
	it.Report(diag.New(diag.CodeImportSkipped, diag.Location{}, map[string]string{"item": it.Name, "detail": detail}))
}

// Redact returns the placeholder that replaces a credential found at
// where (for example "header Authorization") and reports it. The source
// value is never kept: it would end up in a committed file.
func (it *Item) Redact(where, name string) string {
	return it.RedactAt(diag.Location{}, where, name)
}

// RedactAt is Redact reported at loc (the item's source when loc has no
// file).
func (it *Item) RedactAt(loc diag.Location, where, name string) string {
	placeholder := "{{secret." + SecretName(name) + "}}"
	it.Report(diag.New(diag.CodeImportSensitive, loc, map[string]string{"where": where, "placeholder": placeholder}))
	return placeholder
}

var nonSecretName = regexp.MustCompile(`[^a-z0-9_]+`)

// SecretName is the secret variable a credential named name goes into:
// lower case, other characters as "_" (X-Api-Key → x_api_key).
func SecretName(name string) string {
	return strings.Trim(nonSecretName.ReplaceAllString(strings.ToLower(name), "_"), "_")
}

// SensitiveHeader reports names (headers, variables, JSON keys, form
// fields, query parameters) that carry credentials. The rule is shared with
// the redirect code in internal/credname.
func SensitiveHeader(name string) bool { return credname.Sensitive(name) }

// StripUserinfo removes user:password@ from a URL, reporting whether
// there was any. Text that is not an absolute URL is returned as is.
func StripUserinfo(raw string) (string, bool) {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok || strings.Contains(scheme, "{{") {
		return raw, false
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return raw, false
	}
	return scheme + "://" + rest[at+1:], true
}

// RedactBodyText returns a body with each credential value replaced by a reference to a secret ({{secret.password}}):
// JSON by the names of its keys, form text pair by pair. The rest stays as it was written. A credential that is not text
// (a number, an object) is replaced by Redacted. Each is reported, and the text values are kept in Held.
//
// Before: a password in a body became the text "(redacted)", which was then sent as the password.
func (it *Item) RedactBodyText(text, where string) string {
	return it.redactBody(text, where, func(s string) string { return s })
}

// RedactLiteralBody is RedactBodyText for a source with no variables of its own: what stays of the text is written so
// that a {{ in it is sent as it is (see Literal).
func (it *Item) RedactLiteralBody(text, where string) string {
	return it.redactBody(text, where, Literal)
}

func (it *Item) redactBody(text, where string, keep func(string) string) string {
	trimmed := strings.TrimSpace(text)
	isJSON := (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Valid([]byte(trimmed))
	if isJSON {
		var spans []span
		var names []string
		findCredentials([]byte(text), 0, &spans, &names)
		var out strings.Builder
		at := 0
		for i, sp := range spans {
			out.WriteString(keep(text[at:sp.from]))
			at = sp.to
			var value string
			switch err := json.Unmarshal([]byte(text[sp.from:sp.to]), &value); {
			case err != nil:
				it.Report(diag.New(diag.CodeImportSensitive, diag.Location{}, map[string]string{
					"where": names[i] + " in " + where, "placeholder": Redacted}))
				out.WriteString(`"` + Redacted + `"`)
			case value == "":
				out.WriteString(`""`)
			default:
				out.WriteString(`"` + it.Hold(names[i]+" in "+where, names[i], value) + `"`)
			}
		}
		out.WriteString(keep(text[at:]))
		return out.String()
	}
	if !formPairs.MatchString(text) {
		return keep(text)
	}
	parts := strings.Split(text, "&")
	for i, p := range parts {
		k, v, _ := strings.Cut(p, "=")
		if SensitiveHeader(k) && v != "" && !HasVar(v) {
			value, err := url.QueryUnescape(v)
			if err != nil {
				value = v
			}
			parts[i] = keep(k) + "=" + it.Hold(k+" in "+where, k, value)
			continue
		}
		parts[i] = keep(p)
	}
	return strings.Join(parts, "&")
}

var formPairs = regexp.MustCompile(`^[^=&\s]+=[^&\s]*(&[^=&\s]+=[^&\s]*)*$`)

var nonFileName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// maxNameRunes keeps a name within the file-name limit with room for a
// uniqueness suffix.
const maxNameRunes = 56

// FileName makes s a single valid file name (letters, digits, '.', '_',
// '-', not starting with '.'), or "" when nothing is left.
func FileName(s string) string {
	out := strings.TrimLeft(strings.Trim(nonFileName.ReplaceAllString(s, "-"), "-"), ".-")
	if r := []rune(out); len(r) > maxNameRunes {
		out = strings.TrimRight(string(r[:maxNameRunes]), "-.")
	}
	return out
}

// Names hands out unique names: name, name-2, name-3… Names that differ
// only by case count as the same, since they are the same file on macOS
// and Windows. The zero value is ready to use.
type Names struct {
	taken map[string]bool
	next  map[string]int // lower-cased base → next suffix to try
}

// Unique returns path, or the first free path-N, and takes it.
func (n *Names) Unique(path string) string {
	if n.taken == nil {
		n.taken, n.next = map[string]bool{}, map[string]int{}
	}
	out := path
	key := strings.ToLower(path)
	for i := max(n.next[key], 2); n.taken[strings.ToLower(out)]; i++ {
		out = fmt.Sprintf("%s-%d", path, i)
		n.next[key] = i + 1
	}
	n.taken[strings.ToLower(out)] = true
	return out
}

// Diags lists every item's diagnostics, in item order.
func (r Result) Diags() diag.List {
	var out diag.List
	for _, it := range r.Items {
		out = append(out, it.Diags...)
	}
	return out
}

// Skipped counts the skipped items.
func (r Result) Skipped() int {
	n := 0
	for _, it := range r.Items {
		if it.Skipped {
			n++
		}
	}
	return n
}

// Literal makes imported text safe as a Flowi template: each "{{" is
// written as {{ "{{" }}, which renders back to "{{". Other tools' values
// are literal text; without this a "{{" in them would become a template.
func Literal(s string) string {
	return strings.ReplaceAll(s, "{{", `{{ "{{" }}`)
}

// Redacted replaces credential values in recorded data.
const Redacted = "(redacted)"

// RedactJSON returns a copy of v with the value of every key that names a
// credential (the SensitiveHeader rule applied to key names) replaced by
// Redacted, and how many were. Recorded responses keep their shape, which
// is all contract checks need.
func RedactJSON(v any) (any, int) {
	switch x := v.(type) {
	case map[string]any:
		out, n := make(map[string]any, len(x)), 0
		for k, item := range x {
			if namesCredential(k, item) {
				out[k] = Redacted
				n++
				continue
			}
			var c int
			out[k], c = RedactJSON(item)
			n += c
		}
		return out, n
	case []any:
		out, n := make([]any, len(x)), 0
		for i, item := range x {
			var c int
			out[i], c = RedactJSON(item)
			n += c
		}
		return out, n
	}
	return v, 0
}

// RedactJSONShared is RedactJSON for a caller that only reads the result: an
// object or list with nothing to redact is v's own, not a copy. v is not
// changed. Copying a large body to read it costs more than the reading.
func RedactJSONShared(v any) (any, int) {
	switch x := v.(type) {
	case map[string]any:
		var out map[string]any // a copy, made at the first value that differs
		n := 0
		for k, item := range x {
			clean, c := any(Redacted), 1
			if !namesCredential(k, item) {
				clean, c = RedactJSONShared(item)
			}
			if c == 0 {
				continue
			}
			if out == nil {
				out = maps.Clone(x)
			}
			out[k] = clean
			n += c
		}
		if out == nil {
			return x, 0
		}
		return out, n
	case []any:
		var out []any
		n := 0
		for i, item := range x {
			clean, c := RedactJSONShared(item)
			if c == 0 {
				continue
			}
			if out == nil {
				out = slices.Clone(x)
			}
			out[i] = clean
			n += c
		}
		if out == nil {
			return x, 0
		}
		return out, n
	}
	return v, 0
}

// namesCredential reports whether the value under key is a credential: the
// key names one, and the value is not a {{variable}} standing for it.
func namesCredential(key string, value any) bool {
	text, isText := value.(string)
	return SensitiveHeader(key) && (!isText || !HasVar(text))
}
