// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
)

// What the explore tools show in place of a credential a file holds in the clear. A reference such as {{secret.token}}
// is not a credential: it is where one belongs, so it stays visible.
const mcpRedacted = importers.Redacted

// secretValue says whether value, written under name, is a credential a tool must not show: the name says credential
// and the value is not a {{reference}}.
func secretValue(name, value string) bool {
	return value != "" && credname.Sensitive(name) && !importers.HasVar(value)
}

// showValue is value as a tool shows it under name: the value, or (redacted) when it is a credential.
func showValue(name, value string) string {
	if secretValue(name, value) {
		return mcpRedacted
	}
	return value
}

// redactURL removes what a URL carries as a credential: the user and password in front of the host, and the value of a
// query parameter named like a credential.
func redactURL(raw string) string {
	raw, _ = importers.StripUserinfo(raw)
	base, query, has := strings.Cut(raw, "?")
	if !has {
		return raw
	}
	parts := strings.Split(query, "&")
	for i, p := range parts {
		name, value, ok := strings.Cut(p, "=")
		if decoded, err := url.QueryUnescape(name); err == nil {
			name = decoded
		}
		if ok && secretValue(name, value) {
			parts[i] = p[:strings.IndexByte(p, '=')+1] + mcpRedacted
		}
	}
	return base + "?" + strings.Join(parts, "&")
}

// redactText hides the value of every credential-named field in free text: a form body (password=x), a JSON-looking
// text ("token": "x") or a header block (Authorization: x). A value that is a {{reference}} stays.
func redactText(text string) string {
	if text == "" {
		return text
	}
	re := regexp.MustCompile(`(?i)(["']?[A-Za-z0-9_.-]*(?:token|secret|passw|pwd|api[-_]?key|apikey|auth|credential|jwt|signature)[A-Za-z0-9_.-]*["']?\s*[:=]\s*)("[^"\n]*"|'[^'\n]*'|(?:\{\{[^}\n]*\}\}|[^&,;}\s"'])(?:\{\{[^}\n]*\}\}|[^&,;}\n])*)`)
	return re.ReplaceAllStringFunc(text, func(m string) string {
		parts := re.FindStringSubmatch(m)
		if len(parts) != 3 || importers.HasVar(parts[2]) || strings.Trim(parts[2], `"'`) == "" {
			return m
		}
		// "Authorization" and "author" share a prefix: a name the credential rule does not know is left alone.
		name := strings.Trim(strings.TrimRight(strings.TrimSpace(parts[1]), ":= \t"), `"'`)
		if !credname.Sensitive(name) {
			return m
		}
		if strings.HasPrefix(parts[2], `"`) {
			return parts[1] + `"` + mcpRedacted + `"`
		}
		return parts[1] + mcpRedacted
	})
}

// redactDefinition returns v, a decoded definition (what a request or flow file says), with every credential value
// replaced by (redacted): a field named like a credential, a credential in a URL, a JSON body's credential fields and
// credentials in a text body. v is not changed.
func redactDefinition(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = redactField(k, item)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = redactDefinition(item)
		}
		return out
	}
	return v
}

// redactField redacts the value item of the field k. A text under a credential name is hidden whole; a map or list under
// one is looked into, since its own fields say which of them hold a value ("auth" holds a type and a token).
func redactField(k string, item any) any {
	s, isText := item.(string)
	if !isText {
		return redactDefinition(item)
	}
	switch {
	case secretValue(k, s):
		return mcpRedacted
	case strings.EqualFold(k, "url") || strings.EqualFold(k, "server"):
		return redactURL(s)
	case k == "json":
		return redactJSONText(s)
	case k == "text" || k == "variables" || k == "query" || k == "body" || k == "payload":
		return redactText(s)
	}
	return s
}

// redactJSONText hides credential fields in a JSON body. A body that is not plain JSON (it has a template where a value
// goes) is treated as text.
func redactJSONText(s string) string {
	var v any
	if json.Unmarshal([]byte(s), &v) != nil {
		return redactText(s)
	}
	clean, n := importers.RedactJSON(v)
	if n == 0 {
		return s
	}
	out, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return redactText(s)
	}
	return string(out)
}
