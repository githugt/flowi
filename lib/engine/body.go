// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"encoding/json"
	"sync"

	"github.com/githugt/flowi/lib/vault"
)

// lazyBody parses a received JSON body the first time something reads it, and converts it for templates the first
// time an expression asks. Every copy of the Body shares it, so the work is done once per response and the result
// lives and dies with the record: there is no process-wide memo.
//
// Before: responseBody parsed every JSON response eagerly, and a process-global one-entry memo (kept for 20 seconds)
// stood in for caching the converted tree per body.
type lazyBody struct {
	parseOnce sync.Once
	parse     func() (any, error) // dropped once it ran, which frees the text it read
	val       any
	errText   string

	scopeOnce sync.Once
	scoped    any
}

func newLazyBody(parse func() (any, error)) *lazyBody { return &lazyBody{parse: parse} }

// get returns the parsed tree, or the parse error's text.
func (l *lazyBody) get() (any, string) {
	l.parseOnce.Do(func() {
		v, err := l.parse()
		l.parse = nil
		if err != nil {
			l.errText = err.Error()
			return
		}
		l.val = v
	})
	return l.val, l.errText
}

// scopedValue is the tree converted for templates, made once. It is shared, so callers only read it.
func (l *lazyBody) scopedValue() any {
	l.scopeOnce.Do(func() {
		if v, _ := l.get(); v != nil {
			l.scoped = scopeValue(v)
		}
	})
	return l.scoped
}

// masked is a lazy body whose tree is l's with the secrets masked, built when first read.
func (l *lazyBody) masked(m vault.Masker) *lazyBody {
	return &lazyBody{parse: func() (any, error) {
		v, errText := l.get()
		if errText != "" {
			return nil, &maskedParseError{text: m.String(errText)}
		}
		out, _ := maskShared(v, m)
		return out, nil
	}}
}

type maskedParseError struct{ text string }

func (e *maskedParseError) Error() string { return e.text }

// Parsed is the body's decoded JSON (numbers exact, as json.Number), or nil when it is not JSON or does not parse. A
// received body is parsed on the first call and the result is kept for every copy of the Body. Callers must not change
// the tree.
func (b Body) Parsed() any {
	if b.JSON != nil || b.lazy == nil {
		return b.JSON
	}
	v, _ := b.lazy.get()
	return v
}

// ParseError is why a body that claimed to be JSON does not parse, or "". It parses the body if it has not been.
func (b Body) ParseError() string {
	if b.ParseErr != "" || b.JSON != nil || b.lazy == nil {
		return b.ParseErr
	}
	_, e := b.lazy.get()
	return e
}

// Scoped is Parsed converted for templates (see scopeValue), kept per body: the steps of one send read it in turn
// (checks, extractions, outcomes, hooks) without each making a copy. The result is shared and must only be read.
func (b Body) Scoped() any {
	if b.JSON == nil && b.lazy != nil {
		return b.lazy.scopedValue()
	}
	if b.JSON == nil {
		return nil
	}
	return scopeValue(b.JSON)
}

// MarshalJSON writes the body with its parsed tree, so a saved record keeps the "json" and "parse_error" fields
// whether or not the tree was built yet.
func (b Body) MarshalJSON() ([]byte, error) {
	type plain Body // no methods: keeps the encoder from calling this one again
	p := plain(b)
	if p.JSON == nil && p.lazy != nil {
		v, e := p.lazy.get()
		p.JSON = v
		if p.ParseErr == "" {
			p.ParseErr = e
		}
	}
	return json.Marshal(p)
}

// WithoutTree is the body with no parsed tree, nor a way to build one: what a store keeps of a JSON body whose text
// already holds it (a store that writes the tree too takes twice the room). Parse the text again to read it.
func (b Body) WithoutTree() Body {
	b.JSON, b.lazy = nil, nil
	return b
}
