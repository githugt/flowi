// SPDX-License-Identifier: Apache-2.0

package respquery

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The kinds of a token of a statement.
const (
	tokWord     = 'w' // a keyword or a name, bare or quoted
	tokString   = 's'
	tokNumber   = 'n'
	tokPunct    = 'p'
	tokUnclosed = 'u' // a quote that is never closed, to the end
)

type token struct {
	kind       byte
	text       string // what it says: a name without its quotes, a string without its quotes
	quoted     bool
	start, end int // byte offsets in the statement
}

// word reports whether the token is the given word, written bare.
func (t token) word(w string) bool {
	return t.kind == tokWord && !t.quoted && strings.EqualFold(t.text, w)
}

func (t token) punct(p string) bool { return t.kind == tokPunct && t.text == p }

// lex splits a statement into its tokens, leaving out spaces and comments.
func lex(s string) []token {
	var out []token
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r):
			i += size
		case strings.HasPrefix(s[i:], "--"):
			if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(s)
			}
		case strings.HasPrefix(s[i:], "/*"):
			if n := strings.Index(s[i+2:], "*/"); n >= 0 {
				i += n + 4
			} else {
				i = len(s)
			}
		case r == '\'' || r == '"':
			text, end, closed := quotedText(s, i, byte(r))
			t := token{kind: tokString, text: text, quoted: true, start: i, end: end}
			if r == '"' {
				t.kind = tokWord
			}
			if !closed {
				t.kind = tokUnclosed
			}
			out, i = append(out, t), end
		case r >= '0' && r <= '9':
			end := i
			for end < len(s) && (isDigit(s[end]) || s[end] == '.' || s[end] == 'e' || s[end] == 'E' || (end > i && (s[end] == '+' || s[end] == '-') && (s[end-1] == 'e' || s[end-1] == 'E'))) {
				end++
			}
			out, i = append(out, token{kind: tokNumber, text: s[i:end], start: i, end: end}), end
		case r == '_' || unicode.IsLetter(r):
			end := i
			for end < len(s) {
				c, n := utf8.DecodeRuneInString(s[end:])
				if c != '_' && !unicode.IsLetter(c) && !unicode.IsDigit(c) {
					break
				}
				end += n
			}
			out, i = append(out, token{kind: tokWord, text: s[i:end], start: i, end: end}), end
		default:
			end := i + size
			if two := s[i:min(i+2, len(s))]; two == "<>" || two == "!=" || two == ">=" || two == "<=" || two == "==" || two == "||" {
				end = i + 2
			}
			out, i = append(out, token{kind: tokPunct, text: s[i:end], start: i, end: end}), end
		}
	}
	return out
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// quotedText reads from the quote at start: what is inside, where it ends, and whether it was closed. A quote twice
// over is one of itself.
func quotedText(s string, start int, quote byte) (string, int, bool) {
	var b strings.Builder
	for i := start + 1; i < len(s); i++ {
		if s[i] != quote {
			b.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == quote {
			b.WriteByte(quote)
			i++
			continue
		}
		return b.String(), i + 1, true
	}
	return b.String(), len(s), false
}
