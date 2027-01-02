// SPDX-License-Identifier: Apache-2.0

package template

import (
	"errors"
	"strings"
)

// RenderJSON renders a JSON body template so the result stays valid JSON
// whatever the values contain. Each placeholder is encoded by where it
// sits in the JSON text:
//
//   - the whole content of a string literal ("{{x}}"): a string becomes a
//     JSON string, nil becomes null, anything else a quoted string;
//   - inside a longer string literal ("Bearer {{x}}"): the text is escaped;
//   - outside any string ({"n": {{x}}}): the value is JSON-encoded.
func RenderJSON(src string, s Scope) (Result, error) {
	t, err := s.Cache.Parse(src)
	if err != nil {
		return Result{}, err
	}
	w := jsonWriter{}
	var errs []error
	for i, seg := range t.segments {
		if seg.expr == nil {
			w.text(seg.text)
			continue
		}
		r, err := seg.expr.run(s)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		w.tainted = w.tainted || r.Tainted
		from := w.out.Len()
		quoted := w.value(r.Value, closesStringNext(t.segments, i))
		if r.Tainted {
			w.hide(from, quoted, stringify(r.Value))
		}
	}
	if len(errs) > 0 {
		return Result{}, errors.Join(errs...)
	}
	res := Result{Value: w.out.String(), Tainted: w.tainted}
	if w.tainted {
		res.Shown, res.Secrets = w.shown(), w.secrets
	}
	return res, nil
}

// closesStringNext reports whether the segment after i is text starting
// with the quote that would close a string opened just before i.
func closesStringNext(segs []segment, i int) bool {
	return i+1 < len(segs) && segs[i+1].expr == nil && strings.HasPrefix(segs[i+1].text, `"`)
}

// jsonWriter tracks whether the output is inside a JSON string literal.
type jsonWriter struct {
	out         strings.Builder
	inString    bool
	stringEmpty bool // inside a string that has no content yet
	skipQuote   bool // the next text's leading quote was already written
	tainted     bool
	hidden      []hiddenSpan // what was written from secrets, in order
	secrets     []string
}

// hiddenSpan is a stretch of the output that came from a secret.
type hiddenSpan struct {
	from, to int
	with     string
}

// hide records the value just written, which started at from (before a whole literal dropped its opening quote,
// when quoted says the value was written as a JSON value of its own).
func (w *jsonWriter) hide(from int, kind written, text string) {
	with := Hidden
	switch kind {
	case asLiteral:
		from-- // the dropped quote
		with = `"` + Hidden + `"`
	case asValue:
		with = `"` + Hidden + `"`
	case withinString:
	}
	w.hidden = append(w.hidden, hiddenSpan{from: from, to: w.out.Len(), with: with})
	w.secrets = append(w.secrets, text)
}

// shown is the output with the hidden stretches replaced.
func (w *jsonWriter) shown() string {
	out := w.out.String()
	var b strings.Builder
	at := 0
	for _, h := range w.hidden {
		b.WriteString(out[at:h.from])
		b.WriteString(h.with)
		at = h.to
	}
	b.WriteString(out[at:])
	return b.String()
}

// written is how a value went into the output.
type written int

const (
	withinString written = iota // escaped, inside a string literal of the source
	asLiteral                   // in place of a string literal, quotes included
	asValue                     // outside any string
)

func (w *jsonWriter) text(s string) {
	if w.skipQuote {
		s = s[1:]
		w.skipQuote, w.inString = false, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		w.out.WriteByte(c)
		switch {
		case w.inString && c == '\\' && i+1 < len(s):
			i++
			w.out.WriteByte(s[i])
			w.stringEmpty = false
		case c == '"':
			w.inString = !w.inString
			w.stringEmpty = w.inString
		case w.inString:
			w.stringEmpty = false
		}
	}
}

func (w *jsonWriter) value(v any, closesNext bool) written {
	switch {
	case w.inString && w.stringEmpty && closesNext:
		w.wholeLiteral(v)
		return asLiteral
	case w.inString:
		quoted := marshalJSON(stringify(v))
		w.out.Write(quoted[1 : len(quoted)-1])
		w.stringEmpty = false
		return withinString
	default:
		w.out.Write(marshalJSON(v))
		return asValue
	}
}

// wholeLiteral replaces "{{x}}" (quotes included) with the encoded value.
func (w *jsonWriter) wholeLiteral(v any) {
	written := w.out.String()
	w.out.Reset()
	w.out.WriteString(written[:len(written)-1]) // drop the opening quote
	switch x := v.(type) {
	case nil:
		w.out.WriteString("null")
	case string:
		w.out.Write(marshalJSON(x))
	default:
		w.out.Write(marshalJSON(stringify(x)))
	}
	w.skipQuote = true
}
