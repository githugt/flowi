// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "bytes"

// indentPrefix writes json.Indent(src, "", "  ") into out until out holds want bytes, and from there only counts what
// the rest would take; it returns the length of the whole indented text. src must be valid JSON.
//
// The output is the same, byte for byte, as json.Indent's: whitespace outside strings is dropped, a bracket opens a
// level on the next line unless it closes at once ("{}", "[]"), a comma starts a new line, a colon is followed by a
// space.
func indentPrefix(out *bytes.Buffer, src []byte, want int) (total int) {
	sink := indentSink{out: out, want: want}
	depth := 0
	opened := false // the last thing written was an opening bracket: its line break waits for what follows
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			continue
		}
		if opened && c != '}' && c != ']' {
			opened = false
			depth++
			sink.newline(depth)
		}
		switch c {
		case '"':
			end := i + 1 // the closing quote: a backslash takes the byte after it
			for end < len(src) && src[end] != '"' {
				if src[end] == '\\' {
					end++
				}
				end++
			}
			end = min(end, len(src)-1)
			sink.write(src[i : end+1])
			i = end
		case '{', '[':
			opened = true
			sink.put(c)
		case ',':
			sink.put(c)
			sink.newline(depth)
		case ':':
			sink.put(c)
			sink.put(' ')
		case '}', ']':
			if opened {
				opened = false
			} else {
				depth--
				sink.newline(depth)
			}
			sink.put(c)
		default:
			sink.put(c)
		}
	}
	return sink.n
}

// indentSink keeps the first want bytes it is given and counts all of them.
type indentSink struct {
	out  *bytes.Buffer
	want int
	n    int
}

func (s *indentSink) put(c byte) {
	if s.n < s.want {
		s.out.WriteByte(c)
	}
	s.n++
}

// write is put for every byte of p.
func (s *indentSink) write(p []byte) {
	if room := s.want - s.n; room > 0 {
		s.out.Write(p[:min(room, len(p))])
	}
	s.n += len(p)
}

func (s *indentSink) newline(depth int) {
	s.put('\n')
	for range depth {
		s.put(' ')
		s.put(' ')
	}
}
