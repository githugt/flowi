// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// URLWithQuery is what the URL bar shows: the request's URL followed by its
// query parameters. Parameters without a name are not shown (a new empty
// row in the Params panel does not touch the URL), nor are switched-off ones:
// the bar shows what is sent. What SplitURL would read as something else (an
// & in a value, text that looks like an escape) is shown escaped.
func URLWithQuery(base string, query []model.KeyValue) string {
	var pairs []string
	for _, q := range query {
		if q.Key != "" && !q.Disabled {
			pairs = append(pairs, barText(q.Key, "=")+"="+barText(q.Value, ""))
		}
	}
	if len(pairs) == 0 {
		return base
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + strings.Join(pairs, "&")
}

// SplitURL is the inverse of URLWithQuery for text typed in the URL bar: the
// part before the first ? (outside {{ }}) is the URL, the rest becomes the
// query parameters, with their %XX escapes decoded because sending escapes them
// again. A + stays a +, so that one typed in a phone number or a time zone is
// sent as a +. A parameter that was in old keeps its description. A
// fragment stays with the last parameter's value. Switched-off parameters are
// not in the bar, so they are kept after the typed ones (unless the text names
// the same parameter again).
func SplitURL(text string, old []model.KeyValue) (string, []model.KeyValue) {
	at := template.IndexOutside(text, '?')
	if at < 0 {
		return text, switchedOff(old, nil)
	}
	query := pairsOf(text[at+1:])
	for i := range query {
		query[i].Key, query[i].Value = percentDecoded(query[i].Key), percentDecoded(query[i].Value)
		query[i].Description = describedAs(old, query[i].Key)
	}
	return text[:at], append(query, switchedOff(old, query)...)
}

// PlusNote says how a + in a query value goes out, "" when no value has one. A + is kept as a plus (see SplitURL),
// which a URL copied from a browser means as a space.
//
// Before: "web+app" typed or pasted in the address was sent as "web%2Bapp" with nothing to say why.
func PlusNote(query []model.KeyValue) string {
	if !slices.ContainsFunc(query, func(q model.KeyValue) bool {
		return q.Key != "" && !q.Disabled && template.IndexOutside(q.Value, '+') >= 0
	}) {
		return ""
	}
	return "A + is sent as a plus sign (%2B). If you mean a space, type a space."
}

// pairsOf is the parameters of a query string, as written.
func pairsOf(query string) []model.KeyValue {
	var out []model.KeyValue
	for _, pair := range splitOutsideTemplate(query, '&') {
		if pair == "" {
			continue
		}
		key, value := pair, ""
		if eq := template.IndexOutside(pair, '='); eq >= 0 {
			key, value = pair[:eq], pair[eq+1:]
		}
		out = append(out, model.KeyValue{Key: key, Value: value})
	}
	return out
}

// OwnQuery splits a query written in a request's URL (a hand-written or
// generated file; the URL bar moves one to the rows as it is typed) into its
// base and the parameters, decoded so that they are sent as they were
// written. A URL with no query, or with a fragment after it, comes back as it
// is, with no parameters.
func OwnQuery(raw string) (string, []model.KeyValue) {
	at := template.IndexOutside(raw, '?')
	if at < 0 || template.IndexOutside(raw[at:], '#') >= 0 {
		return raw, nil
	}
	rows := pairsOf(raw[at+1:])
	for i := range rows {
		rows[i].Key, rows[i].Value = decoded(rows[i].Key), decoded(rows[i].Value)
	}
	return raw[:at], rows
}

// WithOwnQuery is the version as the Params panel shows it: the parameters
// written in the URL come first among the rows. The URL stays as written.
func WithOwnQuery(v model.RequestVersion) model.RequestVersion {
	if _, own := OwnQuery(v.URL); len(own) > 0 {
		v.Query = append(own, v.Query...)
	}
	return v
}

// decoded is the text of a URL saved with its query, as a parameter row holds
// it. Such a URL is sent as written, so there a + is a space.
func decoded(text string) string {
	return percentDecoded(rewrite(text, "+", func(string) (string, int) { return " ", 1 }))
}

// percentDecoded is text with its %XX escapes decoded, outside {{ }}. A % that
// starts no escape stays, and so does the whole text when decoding it would not
// give readable text.
func percentDecoded(text string) string {
	out := rewrite(text, "%", func(rest string) (string, int) {
		if b, ok := escapedByte(rest); ok {
			return string([]byte{b}), 3
		}
		return "%", 1
	})
	if !utf8.ValidString(out) {
		return text
	}
	return out
}

// barText is a row's key or value as the URL bar shows it, so that reading the
// bar back gives the same row. also names further characters to escape.
func barText(text, also string) string {
	special := "&\r\n\t" + also
	if percentDecoded(text) != text {
		special += "%"
	}
	return rewrite(text, special, func(rest string) (string, int) {
		if _, ok := escapedByte(rest); rest[0] == '%' && !ok {
			return "%", 1
		}
		return fmt.Sprintf("%%%02X", rest[0]), 1
	})
}

// escapedByte is the byte a %XX at the start of text stands for.
func escapedByte(text string) (byte, bool) {
	if len(text) < 3 || text[0] != '%' {
		return 0, false
	}
	b, err := hex.DecodeString(text[1:3])
	if err != nil {
		return 0, false
	}
	return b[0], true
}

// rewrite replaces, outside {{ }}, each place where one of the characters of at
// stands: with gets the text from there and returns what to put and how many
// bytes it stands for.
func rewrite(text, at string, with func(rest string) (string, int)) string {
	var out strings.Builder
	for {
		next := -1
		for i := range len(at) {
			if found := template.IndexOutside(text, at[i]); found >= 0 && (next < 0 || found < next) {
				next = found
			}
		}
		if next < 0 {
			out.WriteString(text)
			return out.String()
		}
		put, used := with(text[next:])
		out.WriteString(text[:next])
		out.WriteString(put)
		text = text[next+used:]
	}
}

// switchedOff is the switched-off rows of old that typed does not name again.
func switchedOff(old, typed []model.KeyValue) []model.KeyValue {
	var out []model.KeyValue
	for _, kv := range old {
		if kv.Disabled && !slices.ContainsFunc(typed, func(t model.KeyValue) bool { return t.Key == kv.Key }) {
			out = append(out, kv)
		}
	}
	return out
}

func describedAs(list []model.KeyValue, key string) string {
	for _, kv := range list {
		if kv.Key == key {
			return kv.Description
		}
	}
	return ""
}

// splitOutsideTemplate splits s at every c that is not inside {{ }}.
func splitOutsideTemplate(s string, c byte) []string {
	var out []string
	for {
		at := template.IndexOutside(s, c)
		if at < 0 {
			return append(out, s)
		}
		out, s = append(out, s[:at]), s[at+1:]
	}
}
