// SPDX-License-Identifier: Apache-2.0

package template

// Piece is one run of a rendered template: the text between placeholders, or what one placeholder gave. A preview
// that shows what a send would carry uses the pieces to say where each part came from, which Render's single string
// cannot.
type Piece struct {
	// Text is the literal text, or the placeholder's value as it is written into the result. It is "" for a
	// placeholder that could not be worked out. It is not hidden: a caller that shows a piece whose Secret is true must
	// mask it.
	Text string
	// Expr is the placeholder as written between the braces, trimmed; "" for literal text.
	Expr string
	// Secret: the placeholder reads a secret.* value (also when the read failed, for a vault that is locked).
	Secret bool
	// Generator: the placeholder called a $generator, so its value is new on every render.
	Generator bool
	// Undefined names the references that did not resolve, as written ("env.base_url").
	Undefined []string
	// Err is why a placeholder with no undefined name failed (a bad call, an unknown generator); "" otherwise.
	Err string
}

// Pieces renders the template one run at a time, in order. Unlike Render it does not stop at a placeholder that
// fails: that piece says why and the rest are still worked out. Render of the same scope gives the pieces' Text
// joined, when none failed.
func (t Template) Pieces(s Scope) []Piece {
	out := make([]Piece, 0, len(t.segments))
	for _, seg := range t.segments {
		if seg.expr == nil {
			out = append(out, Piece{Text: seg.text})
			continue
		}
		out = append(out, seg.expr.piece(s))
	}
	return out
}

// piece evaluates one placeholder and says what happened.
func (e *expression) piece(s Scope) Piece {
	p := Piece{Expr: e.src}
	for _, c := range e.chains {
		if c.root() == secretRoot {
			p.Secret = true
		}
	}
	if s.Gen != nil {
		gen := s.Gen
		s.Gen = func(name string, args []any) (any, error) {
			p.Generator = true
			return gen(name, args)
		}
	}
	r, err := e.run(s)
	if err != nil {
		p.Undefined = Undefined(err)
		if len(p.Undefined) == 0 {
			p.Err = err.Error()
		}
		return p
	}
	p.Text = stringify(r.Value)
	return p
}
