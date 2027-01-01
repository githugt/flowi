// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/internal/textredact"
	"github.com/githugt/flowi/lib/mcp"
)

// The two rules every write of the author toolset keeps, in one file so they can be read (and tested) together: a name
// the model gives can only ever stand for a file inside the pinned collection, and no value it gives is a literal
// credential.

// authorKind says which tree a path belongs to.
type authorKind string

const (
	kindRequest authorKind = "request"
	kindFlow    authorKind = "flow"
)

func (k authorKind) tree() string {
	if k == kindFlow {
		return "flows"
	}
	return "requests"
}

func (k authorKind) suffix() string {
	if k == kindFlow {
		return flowSuffix
	}
	return ".req.yaml"
}

// cleanAuthorPath turns what the model gave as a name into a path inside the kind's tree: slash-separated, without the
// tree's name or the file suffix. It refuses everything that could stand for a place outside the collection: an absolute
// path, a drive letter, a backslash, "..", a part that starts with a dot, a home directory. The library's own path rules
// (letters, digits, '.', '_', '-') are applied after this, by the writers.
func cleanAuthorPath(kind authorKind, raw string) (string, *mcp.Failure) {
	bad := func(why string) *mcp.Failure {
		return mcp.Fail(mcp.CodeInvalidArguments, "%q is not a name this tool writes: %s", raw, why).
			With("how", "give the name inside the collection, like auth/login: no leading slash, no .., no part that starts with a dot")
	}
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", bad("it is empty")
	}
	if strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "~") {
		return "", bad("it holds a backslash, a NUL or starts with ~")
	}
	if strings.HasPrefix(p, "/") || (len(p) >= 2 && p[1] == ':' && unicode.IsLetter(rune(p[0]))) {
		return "", bad("it is an absolute path; names are relative to the collection")
	}
	p = strings.TrimSuffix(strings.TrimPrefix(p, kind.tree()+"/"), kind.suffix())
	for _, seg := range strings.Split(p, "/") {
		switch {
		case seg == "" || seg == ".":
			return "", bad("it has an empty part")
		case seg == "..":
			return "", bad("it climbs out of the folder with ..")
		case strings.HasPrefix(seg, "."):
			return "", bad("a part starts with a dot, which would hide the file")
		}
	}
	return p, nil
}

// confineToCollection refuses a file that is not inside root, or that is reached through a symbolic link: a link in a
// collection could lead a write anywhere on the computer, so none is followed.
func confineToCollection(root, file string) *mcp.Failure {
	rel, err := filepath.Rel(root, file)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return mcp.Fail(mcp.CodeOutOfScope, "that name resolves outside the collection, so nothing was written")
	}
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			return nil // this part and what follows do not exist yet: nothing to follow
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return mcp.Fail(mcp.CodeOutOfScope, "part of that path is a symbolic link, and this tool does not write through links").
				With("how", "choose a name that does not go through the link")
		}
	}
	return nil
}

// Patterns of values that are credentials whatever the field is called. They are deliberately few and specific: a
// pattern that matched ordinary text would make the tool refuse honest work.
func secretValuePatterns() []*regexp.Regexp {
	return []*regexp.Regexp{
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]*`),                 // a JWT
		regexp.MustCompile(`(?i)^bearer\s+[A-Za-z0-9._~+/=-]{16,}`),                                     // a bearer token
		regexp.MustCompile(`(?i)^basic\s+[A-Za-z0-9+/]{12,}={0,2}$`),                                    // a Basic header
		regexp.MustCompile(`\b(?:sk|pk|rk)[-_](?:live|test|proj|ant)?[-_]?[A-Za-z0-9]{16,}`),            // sk-… keys
		regexp.MustCompile(`\b(?:ghp|gho|ghs|ghu|ghr)_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}`), // GitHub
		regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`),                                            // Slack
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),                                                      // AWS access key id
		regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`),                                                  // Google API key
		regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{16,}`),                                                // GitLab
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),                                        // a PEM key
		regexp.MustCompile(`://[^/\s:@{]+:[^/\s@{]+@`),                                                  // user:password@host
	}
}

var templateSpan = regexp.MustCompile(`\{\{.*?\}\}`)

func hasTemplate(s string) bool { return strings.Contains(s, "{{") }

// schemeWords are what a credential header may hold with no credential after it.
func schemeWords() []string {
	return []string{"", "bearer", "basic", "digest", "token", "true", "false"}
}

// literalCredential says whether value, written under the name field (a header, a query parameter, a JSON key), is a
// credential typed out: a credential-named field with a plain value, or any value that has the shape of a token or key.
// A value that is a template ({{secret.x}}, {{env.x}}) is a reference and is fine; a template mixed with text is judged
// by the text only.
func literalCredential(field, value string) bool {
	rest := strings.TrimSpace(templateSpan.ReplaceAllString(value, ""))
	if rest == "" {
		return false
	}
	for _, re := range secretValuePatterns() {
		if re.MatchString(rest) {
			return true
		}
	}
	if hasTemplate(value) || field == "" || !credname.Sensitive(field) {
		return false
	}
	for _, w := range schemeWords() {
		if strings.EqualFold(rest, w) {
			return false
		}
	}
	return true
}

// refuseCredential is the failure of a value that is a credential typed out. It never repeats the value: the model has
// it already, and a failure is logged, shown and kept.
func refuseCredential(where, field string) *mcp.Failure {
	name := secretNameFor(field)
	return mcp.Fail(mcp.CodeInvalidArguments, "%s holds what looks like a credential typed out, and this tool never writes credentials into a collection's files: write {{secret.%s}} instead (for a header, Bearer {{secret.%s}}). The person puts the value in the vault with `flowi secret set <env> %s`; ask them, and never pass the value in an argument", where, name, name, name).
		Suggesting("{{secret."+name+"}}").
		With("field", where)
}

// secretNameFor proposes a vault name from the field it is for: Authorization becomes authorization, X-Api-Key x_api_key.
func secretNameFor(field string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(field) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		return "api_token"
	}
	return name
}

// checkCredential refuses value when it is a credential typed out; where says which argument it came from.
func checkCredential(where, field, value string) *mcp.Failure {
	if literalCredential(field, value) {
		return refuseCredential(where, field)
	}
	return nil
}

// checkBodyCredentials reads a body the model wrote: a JSON body is read key by key (a credential-named key with a
// plain value is refused), a form body parameter by parameter, an XML body element by element, anything else by the
// patterns only.
func checkBodyCredentials(where, body string) *mcp.Failure {
	if f := checkCredential(where, "", body); f != nil {
		return f
	}
	var v any
	if err := json.Unmarshal([]byte(body), &v); err == nil {
		return walkJSONCredentials(where, v)
	}
	if strings.HasPrefix(strings.TrimSpace(body), "<") && textredact.Text(body, mcpRedacted) != body {
		return refuseCredential(where, "password")
	}
	if strings.Contains(body, "=") && !strings.ContainsAny(body, "\n{") {
		if q, err := url.ParseQuery(body); err == nil {
			for k, vals := range q {
				for _, val := range vals {
					if f := checkCredential(where+" parameter "+k, k, val); f != nil {
						return f
					}
				}
			}
		}
	}
	return nil
}

func walkJSONCredentials(where string, v any) *mcp.Failure {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if s, ok := val.(string); ok {
				if f := checkCredential(where+" key "+k, k, s); f != nil {
					return f
				}
				continue
			}
			if f := walkJSONCredentials(where, val); f != nil {
				return f
			}
		}
	case []any:
		for _, val := range t {
			if f := walkJSONCredentials(where, val); f != nil {
				return f
			}
		}
	}
	return nil
}
