// SPDX-License-Identifier: Apache-2.0

// Package textredact leaves the typed credentials out of text that is not a
// structure flowi can walk: a text body (form, YAML-like, header lines, XML)
// and a GraphQL document. What a credential is called is package credname's to
// say. A value that is a {{template}} names where it comes from, and stays.
package textredact

import (
	"regexp"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
)

// assigned is a credential-like name, then ":" or "=", then its value: quoted, or bare up to the end of the line or the
// next field. The name is a candidate only; credname decides.
var assigned = regexp.MustCompile(`(?i)(["']?[A-Za-z0-9_.-]*(?:(?:token|secret|passw|pwd|api[-_]?key|auth|credential|jwt|signature|session|cookie)[A-Za-z0-9_.-]*|key)["']?\s*[:=]\s*)` +
	`("(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|(?:\{\{[^}\n]*\}\}|[^&,;}<\s"'])(?:\{\{[^}\n]*\}\}|[^&,;}<\n])*)`)

// element is an XML element holding text or a CDATA section: its name without a prefix, and what it holds.
var element = regexp.MustCompile(`(<(?:[\w.-]+:)?([\w.-]+)(?:\s[^<>]*)?>)(<!\[CDATA\[[\s\S]*?\]\]>|[^<]+)(</)`)

// Text returns text with the value of every credential-named field replaced by mask.
func Text(text, mask string) string {
	text = element.ReplaceAllStringFunc(text, func(m string) string {
		parts := element.FindStringSubmatch(m)
		if !credname.Sensitive(parts[2]) || importers.HasVar(parts[3]) || strings.TrimSpace(parts[3]) == "" {
			return m
		}
		return parts[1] + mask + parts[4]
	})
	return assigned.ReplaceAllStringFunc(text, func(m string) string {
		parts := assigned.FindStringSubmatch(m)
		if importers.HasVar(parts[2]) || strings.Trim(parts[2], `"'`) == "" || strings.Trim(parts[2], `"'`) == mask {
			return m
		}
		// "Authorization" and "author" share a prefix: a name the credential rule does not know is left alone.
		if !credname.Sensitive(strings.Trim(strings.TrimRight(strings.TrimSpace(parts[1]), ":= \t"), `"'`)) {
			return m
		}
		if strings.HasPrefix(parts[2], `"`) {
			return parts[1] + `"` + mask + `"`
		}
		return parts[1] + mask
	})
}

// literal is a GraphQL argument, field or variable default given a string: name, then ":" (and, for a variable, its type
// and "="), then the string. Only strings are looked at: $variables and type names are not values.
var literal = regexp.MustCompile(`([A-Za-z_]\w*)(\s*:\s*(?:[\[\]\w!]+\s*=\s*)?)("""[\s\S]*?"""|"(?:\\.|[^"\\\n])*")`)

// GraphQL returns the document with the string given to every credential-named argument replaced by mask.
func GraphQL(document, mask string) string {
	return literal.ReplaceAllStringFunc(document, func(m string) string {
		parts := literal.FindStringSubmatch(m)
		if !credname.Sensitive(parts[1]) || importers.HasVar(parts[3]) || strings.Trim(parts[3], `"`) == "" {
			return m
		}
		return parts[1] + parts[2] + `"` + mask + `"`
	})
}
