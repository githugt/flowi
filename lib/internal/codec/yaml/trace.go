// SPDX-License-Identifier: Apache-2.0

package yamlcodec

import (
	"github.com/goccy/go-yaml/ast"

	"github.com/githugt/flowi/lib/model"
)

// traceChecks reads the trace: list of a version.
func (m *mapping) traceChecks() []model.TraceCheck {
	e, ok := m.take("trace")
	if !ok {
		return nil
	}
	items, ok := m.d.sequence(e.value, e.path, "trace")
	if !ok || items == nil {
		return nil
	}
	out := make([]model.TraceCheck, 0, len(items))
	for i, item := range items {
		tm, ok := m.d.mapping(item, indexPath(e.path, i), "trace")
		if !ok {
			continue
		}
		out = append(out, model.TraceCheck{
			Span: tm.str("span"), Exists: tm.optionalBool("exists"), Count: tm.optionalInt("count"),
			MaxDuration: tm.lenient("max_duration"), Attributes: tm.keyValues("attributes"), NoErrors: tm.boolean("no_errors"),
		})
		tm.closeStrict()
	}
	return out
}

// optionalBool is a true/false value that may be left out: nil when it is.
func (m *mapping) optionalBool(key string) *bool {
	if !m.has(key) {
		return nil
	}
	e, ok := m.take(key)
	if !ok {
		return nil
	}
	n, ok := m.d.unwrap(e.value, e.path, key)
	if !ok {
		return nil
	}
	if b, isBool := n.(*ast.BoolNode); isBool {
		v := b.Value
		return &v
	}
	m.d.typeError(e.path, n, key, "true or false")
	return nil
}

// optionalInt is a whole number that may be left out: nil when it is (0 is a value).
func (m *mapping) optionalInt(key string) *int {
	if !m.has(key) {
		return nil
	}
	e, ok := m.take(key)
	if !ok {
		return nil
	}
	n, ok := m.d.unwrap(e.value, e.path, key)
	if !ok {
		return nil
	}
	if in, isInt := n.(*ast.IntegerNode); isInt {
		if v, ok := normaliseInt(in.Value).(int64); ok {
			i := int(v)
			return &i
		}
	}
	m.d.typeError(e.path, n, key, "a whole number")
	return nil
}

func encodeTraceChecks(checks []model.TraceCheck) []any {
	var out []any
	for _, c := range checks {
		var o omap
		o.put("span", c.Span)
		if c.Exists != nil {
			o.putAlways("exists", *c.Exists)
		}
		if c.Count != nil {
			o.putAlways("count", *c.Count)
		}
		o.put("max_duration", c.MaxDuration)
		o.put("attributes", keyValues(c.Attributes))
		o.put("no_errors", c.NoErrors)
		out = append(out, o.items)
	}
	return out
}
