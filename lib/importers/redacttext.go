// SPDX-License-Identifier: Apache-2.0

package importers

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/vault"
)

// RedactText replaces the credential values of a body written as text with replacement: JSON by the names of its keys,
// form text (a=1&b=2) pair by pair. Everything else stays byte for byte, so the text reads as it was written. It returns
// the names of what it replaced, once each and sorted. Text of any other kind is returned as it is.
func RedactText(text, replacement string) (string, []string) {
	trimmed := strings.TrimSpace(text)
	switch {
	case strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "["):
		if json.Valid([]byte(trimmed)) {
			return redactValidJSON(text, replacement)
		}
		return redactBrokenJSON(text, replacement)
	case formPairs.MatchString(text):
		return redactForm(text, replacement)
	}
	return text, nil
}

// CredentialNames lists the keys of v that RedactJSON replaces, once each and sorted.
func CredentialNames(v any) []string {
	var names []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				if namesCredential(k, item) {
					names = append(names, k)
					continue
				}
				walk(item)
			}
		case []any:
			for _, item := range x {
				walk(item)
			}
		}
	}
	walk(v)
	return unique(names)
}

// RedactURL replaces the credential-named query values of a URL with replacement and removes a login written into it.
// It reports whether there was a login and which parameters it replaced. References and vault masks stay.
func RedactURL(raw, replacement string) (out string, login bool, params []string) {
	raw, login = StripUserinfo(raw)
	out, params = RedactQuery(raw, replacement)
	return out, login, params
}

// RedactQuery is RedactURL for the query alone: a login written into the address stays.
func RedactQuery(raw, replacement string) (string, []string) {
	base, query, found := strings.Cut(raw, "?")
	if !found {
		return raw, nil
	}
	query, frag, hasFrag := strings.Cut(query, "#")
	query, params := redactPairs(query, replacement)
	out := base + "?" + query
	if hasFrag {
		out += "#" + frag
	}
	return out, params
}

func redactForm(text, replacement string) (string, []string) {
	out, names := redactPairs(text, replacement)
	return out, unique(names)
}

// redactPairs replaces the values of the credential-named pairs of a=1&b=2 text, naming each pair it changed.
func redactPairs(text, replacement string) (string, []string) {
	var names []string
	parts := strings.Split(text, "&")
	for i, p := range parts {
		name, value, hasValue := strings.Cut(p, "=")
		if hasValue && value != "" && SensitiveHeader(name) && !HasVar(value) && !strings.Contains(value, vault.Mask) {
			parts[i] = name + "=" + replacement
			names = append(names, name)
		}
	}
	return strings.Join(parts, "&"), names
}

// span is where one credential value sits in a text.
type span struct{ from, to int }

func redactValidJSON(text, replacement string) (string, []string) {
	var spans []span
	var names []string
	findCredentials([]byte(text), 0, &spans, &names)
	if len(spans) == 0 {
		return text, nil
	}
	var out strings.Builder
	at := 0
	for _, s := range spans {
		out.WriteString(text[at:s.from])
		out.WriteString(`"` + replacement + `"`)
		at = s.to
	}
	out.WriteString(text[at:])
	return out.String(), unique(names)
}

// findCredentials walks the JSON value in data, which starts at base in the whole text, in the order it is written.
// names gets the key of each span, in the same order.
func findCredentials(data []byte, base int, spans *[]span, names *[]string) {
	d := json.NewDecoder(bytes.NewReader(data))
	open, err := d.Token()
	if err != nil || (open != json.Delim('{') && open != json.Delim('[')) {
		return
	}
	for d.More() {
		key := ""
		if open == json.Delim('{') {
			t, err := d.Token()
			if err != nil {
				return
			}
			key, _ = t.(string)
		}
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return
		}
		from := base + int(d.InputOffset()) - len(raw)
		var value any
		if key != "" && SensitiveHeader(key) && json.Unmarshal(raw, &value) == nil && namesCredential(key, value) {
			*spans = append(*spans, span{from: from, to: from + len(raw)})
			*names = append(*names, key)
			continue
		}
		findCredentials(raw, from, spans, names)
	}
}

// jsonStringPair is a "key": "value" in text that does not parse as JSON (cut off, or with a trailing comma).
var jsonStringPair = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"(\s*:\s*)"((?:[^"\\]|\\.)*)("|$)`)

func redactBrokenJSON(text, replacement string) (string, []string) {
	var names []string
	out := jsonStringPair.ReplaceAllStringFunc(text, func(pair string) string {
		m := jsonStringPair.FindStringSubmatch(pair)
		if !SensitiveHeader(m[1]) || m[3] == "" || HasVar(m[3]) {
			return pair
		}
		names = append(names, m[1])
		return `"` + m[1] + `"` + m[2] + `"` + replacement + `"`
	})
	return out, unique(names)
}

func unique(names []string) []string {
	slices.Sort(names)
	return slices.Compact(names)
}
