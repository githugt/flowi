// SPDX-License-Identifier: Apache-2.0

package specdiff

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

// Diff lists what changed from old to new, in a fixed order: by operation, then by part, then by name. An operation whose
// operationId is at another method or path is one move, not a removal and an addition. A field that is added or removed
// with its whole subtree (an object and what is in it) is one change at the top of it.
func Diff(old, next Surface) []Change {
	var out []Change
	removed, added := difference(old.Operations, next.Operations)
	moves := map[string]string{} // new key → old key
	for _, nk := range added {
		id := next.Operations[nk].ID
		if id == "" {
			continue
		}
		for _, ok := range removed {
			if old.Operations[ok].ID == id && moves[nk] == "" && !slices.Contains(valuesOf(moves), ok) {
				moves[nk] = ok
				break
			}
		}
	}
	for _, key := range unionKeys(old.Operations, next.Operations) {
		oldOp, hadOld := old.Operations[key]
		newOp, hasNew := next.Operations[key]
		switch {
		case hadOld && hasNew:
			out = append(out, diffOperation(key, oldOp, newOp)...)
		case hadOld:
			if !slices.Contains(valuesOf(moves), key) {
				out = append(out, Change{Kind: OperationRemoved, Severity: Breaking, Operation: key, ID: oldOp.ID, Part: PartOperation,
					Text: "the operation " + key + " is gone"})
			}
		default:
			if from, moved := moves[key]; moved {
				moveChange := Change{Kind: OperationMoved, Severity: Breaking, Operation: key, ID: newOp.ID, Part: PartOperation, From: from, To: key,
					Text: fmt.Sprintf("%s is now %s", from, key)}
				out = append(out, moveChange)
				out = append(out, diffOperation(key, old.Operations[from], newOp)...)
				continue
			}
			out = append(out, Change{Kind: OperationAdded, Severity: Safe, Operation: key, ID: newOp.ID, Part: PartOperation, payload: newOp,
				Text: "a new operation " + key})
		}
	}
	return out
}

func valuesOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// difference is the keys only in a and the keys only in b, sorted.
func difference[V any](a, b map[string]V) (onlyA, onlyB []string) {
	for k := range a {
		if _, ok := b[k]; !ok {
			onlyA = append(onlyA, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			onlyB = append(onlyB, k)
		}
	}
	slices.Sort(onlyA)
	slices.Sort(onlyB)
	return
}

func unionKeys[V any](a, b map[string]V) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range []map[string]V{a, b} {
		for k := range m {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	slices.Sort(out)
	return out
}

func diffOperation(key string, old, next Operation) []Change {
	at := func(c Change) Change { c.Operation, c.ID = key, next.ID; return c }
	var out []Change
	switch {
	case !old.Deprecated && next.Deprecated:
		out = append(out, at(Change{Kind: OperationDeprecated, Severity: Info, Part: PartOperation, Text: key + " is now deprecated"}))
	case old.Deprecated && !next.Deprecated:
		out = append(out, at(Change{Kind: OperationUndeprecated, Severity: Info, Part: PartOperation, Text: key + " is no longer deprecated"}))
	}
	for _, c := range diffParams(old.Params, next.Params) {
		out = append(out, at(c))
	}
	for _, c := range diffBody(old.Body, next.Body) {
		out = append(out, at(c))
	}
	for _, c := range diffResponses(old.Responses, next.Responses) {
		out = append(out, at(c))
	}
	if !slices.Equal(old.Security, next.Security) {
		kind, sev, text := SecurityChanged, Breaking, "the way in changed from "+listText(old.Security)+" to "+listText(next.Security)
		switch {
		case len(old.Security) == 0:
			kind, text = SecurityAdded, "it now needs "+listText(next.Security)
		case len(next.Security) == 0:
			kind, sev, text = SecurityRemoved, Safe, "it no longer needs "+listText(old.Security)
		}
		out = append(out, at(Change{Kind: kind, Severity: sev, Part: PartSecurity, From: strings.Join(old.Security, ","), To: strings.Join(next.Security, ","), payload: slices.Clone(next.Security), Text: text}))
	}
	return out
}

func listText(l []string) string {
	if len(l) == 0 {
		return "nothing"
	}
	return strings.Join(l, " or ")
}

func diffParams(old, next map[string]Param) []Change {
	var out []Change
	for _, k := range unionKeys(old, next) {
		o, hadOld := old[k]
		n, hasNew := next[k]
		c := Change{Part: PartParam, Name: k}
		switch {
		case hadOld && !hasNew:
			c.Kind, c.Severity, c.Text = ParamRemoved, Breaking, "the "+o.In+" parameter "+o.Name+" is gone"
			out = append(out, c)
		case !hadOld:
			c.Kind, c.Severity, c.payload = ParamAddedOptional, Safe, n
			c.Text = "a new optional " + n.In + " parameter " + n.Name
			if n.Required {
				c.Kind, c.Severity, c.Text = ParamAddedRequired, Breaking, "a new required "+n.In+" parameter "+n.Name
			}
			out = append(out, c)
		default:
			out = append(out, diffParam(c, o, n)...)
		}
	}
	return out
}

func diffParam(c Change, o, n Param) []Change {
	var out []Change
	label := n.In + " parameter " + n.Name
	if o.Required != n.Required {
		d := c
		d.Kind, d.Severity, d.From, d.To = ParamNowRequired, Breaking, "false", "true"
		d.Text = label + " is now required"
		if !n.Required {
			d.Kind, d.Severity, d.From, d.To, d.Text = ParamNowOptional, Safe, "true", "false", label+" is now optional"
		}
		out = append(out, d)
	}
	if o.Type != n.Type {
		d := c
		d.Kind, d.Severity, d.From, d.To = ParamTypeChanged, requestTypeSeverity(o.Type, n.Type), o.Type, n.Type
		d.Text = fmt.Sprintf("%s is now %s, was %s", label, n.Type, o.Type)
		out = append(out, d)
	}
	out = append(out, enumChanges(c, o.Enum, n.Enum, ParamEnumRemoved, Breaking, ParamEnumAdded, Safe, label)...)
	return out
}

// requestTypeSeverity: what a caller sends can widen (an integer where a number is taken now) without breaking anyone.
func requestTypeSeverity(from, to string) string {
	if from == "integer" && to == "number" {
		return Safe
	}
	return Breaking
}

// responseTypeSeverity: what a caller reads can narrow (a number that is now always a whole one) without breaking anyone.
func responseTypeSeverity(from, to string) string {
	if from == "number" && to == "integer" {
		return Safe
	}
	return Breaking
}

func enumChanges(c Change, old, next []string, removedKind, removedSev, addedKind, addedSev, label string) []Change {
	var out []Change
	// An enum added or taken away altogether is a change of the type's range too, but a value at a time is what a
	// person can act on; a side with no enum at all has no values to lose.
	if len(old) == 0 || len(next) == 0 {
		return nil
	}
	gone, came := difference(setOf(old), setOf(next))
	for _, v := range gone {
		d := c
		d.Kind, d.Severity, d.From, d.payload = removedKind, removedSev, v, v
		d.Text = fmt.Sprintf("%s no longer takes %q", label, v)
		out = append(out, d)
	}
	for _, v := range came {
		d := c
		d.Kind, d.Severity, d.To, d.payload = addedKind, addedSev, v, v
		d.Text = fmt.Sprintf("%s now also takes %q", label, v)
		out = append(out, d)
	}
	return out
}

func setOf(l []string) map[string]struct{} {
	m := make(map[string]struct{}, len(l))
	for _, v := range l {
		m[v] = struct{}{}
	}
	return m
}

func diffBody(old, next *Body) []Change {
	c := Change{Part: PartBody}
	switch {
	case old == nil && next == nil:
		return nil
	case old != nil && next == nil:
		c.Kind, c.Severity, c.Text = BodyRemoved, Breaking, "the request no longer takes a body"
		return []Change{c}
	case old == nil:
		c.Kind, c.Severity, c.payload = BodyAddedOptional, Safe, cloneBody(next)
		c.Text = "the request now takes an optional body"
		if next.Required {
			c.Kind, c.Severity, c.Text = BodyAddedRequired, Breaking, "the request now needs a body"
		}
		return []Change{c}
	}
	var out []Change
	if old.Required != next.Required {
		d := c
		d.Kind, d.Severity, d.From, d.To, d.Text = BodyNowRequired, Breaking, "false", "true", "the body is now required"
		if !next.Required {
			d.Kind, d.Severity, d.From, d.To, d.Text = BodyNowOptional, Safe, "true", "false", "the body is now optional"
		}
		out = append(out, d)
	}
	out = append(out, mediaChanges(c, old.Media, next.Media, BodyMediaRemoved, Breaking, BodyMediaAdded, Safe, "the request")...)
	out = append(out, diffFields(c, old.Fields, next.Fields, bodyKinds())...)
	return out
}

func mediaChanges(c Change, old, next []string, removedKind, removedSev, addedKind, addedSev, what string) []Change {
	var out []Change
	gone, came := difference(setOf(old), setOf(next))
	for _, m := range gone {
		d := c
		d.Kind, d.Severity, d.Name, d.From, d.payload = removedKind, removedSev, nameOr(c.Name, m), m, m
		d.Text = fmt.Sprintf("%s no longer speaks %s", what, m)
		out = append(out, d)
	}
	for _, m := range came {
		d := c
		d.Kind, d.Severity, d.Name, d.To, d.payload = addedKind, addedSev, nameOr(c.Name, m), m, m
		d.Text = fmt.Sprintf("%s now also speaks %s", what, m)
		out = append(out, d)
	}
	return out
}

// nameOr is the change's name when it has one (a response's status); a body's media change is named by the media type.
func nameOr(name, media string) string {
	if name != "" {
		return name + ":" + media
	}
	return media
}

func diffResponses(old, next map[string]Response) []Change {
	var out []Change
	for _, status := range unionKeys(old, next) {
		o, hadOld := old[status]
		n, hasNew := next[status]
		c := Change{Part: PartResponse, Name: status}
		switch {
		case hadOld && !hasNew:
			c.Kind, c.Severity, c.Text = ResponseRemoved, Info, "the "+status+" response is gone"
			if isSuccess(status) {
				c.Severity = Breaking
			}
			out = append(out, c)
		case !hadOld:
			c.Kind, c.Severity, c.payload, c.Text = ResponseAdded, Safe, cloneResponse(n), "a new "+status+" response"
			out = append(out, c)
		default:
			out = append(out, mediaChanges(c, o.Media, n.Media, ResponseMediaRemoved, Breaking, ResponseMediaAdded, Safe, "the "+status+" response")...)
			out = append(out, diffFields(c, o.Fields, n.Fields, responseKinds())...)
		}
	}
	return out
}

// fieldKinds are the kinds a side of the API gives to the ways a field can differ.
type fieldKinds struct {
	addedRequired, addedOptional, removed, nowRequired, nowOptional, typeChanged, nowNullable, notNullable, enumAdded, enumRemoved string
	sev                                                                                                                            fieldSeverities
}

type fieldSeverities struct {
	addedRequired, addedOptional, removed, nowRequired, nowOptional, nowNullable, notNullable, enumAdded, enumRemoved string
	typeChange                                                                                                        func(from, to string) string
}

func bodyKinds() fieldKinds {
	return fieldKinds{BodyFieldAddedRequired, BodyFieldAddedOptional, BodyFieldRemoved, BodyFieldNowRequired, BodyFieldNowOptional, BodyFieldTypeChanged, BodyFieldNowNullable, BodyFieldNotNullable, BodyEnumAdded, BodyEnumRemoved,
		fieldSeverities{Breaking, Safe, Breaking, Breaking, Safe, Safe, Breaking, Safe, Breaking, requestTypeSeverity}}
}

func responseKinds() fieldKinds {
	return fieldKinds{ResponseFieldAdded, ResponseFieldAdded, ResponseFieldRemoved, ResponseFieldNowRequired, ResponseFieldNowOptional, ResponseFieldTypeChanged, ResponseFieldNowNullable, ResponseFieldNotNullable, ResponseEnumAdded, ResponseEnumRemoved,
		fieldSeverities{Safe, Safe, Breaking, Safe, Breaking, Breaking, Safe, Breaking, Safe, responseTypeSeverity}}
}

// diffFields compares the fields of two bodies. A field added or removed together with everything under it is reported
// once, at its top.
func diffFields(base Change, old, next map[string]Field, k fieldKinds) []Change {
	var out []Change
	gone, came := difference(old, next)
	for _, path := range gone {
		if hasAncestorIn(path, gone) {
			continue
		}
		d := base
		d.Kind, d.Severity, d.Field, d.From = k.removed, k.sev.removed, path, old[path].Type
		d.Text = "the field " + path + " is gone"
		out = append(out, d)
	}
	for _, path := range came {
		if hasAncestorIn(path, came) {
			continue
		}
		f := next[path]
		d := base
		d.Field, d.To, d.payload = path, f.Type, subtree(next, path)
		d.Kind, d.Severity, d.Text = k.addedOptional, k.sev.addedOptional, "a new optional field "+path
		if f.Required {
			d.Kind, d.Severity, d.Text = k.addedRequired, k.sev.addedRequired, "a new required field "+path
		}
		if k.addedRequired == k.addedOptional {
			d.Text = "a new field " + path
		}
		out = append(out, d)
	}
	for _, path := range unionKeys(old, next) {
		o, hadOld := old[path]
		n, hasNew := next[path]
		if !hadOld || !hasNew {
			continue
		}
		out = append(out, diffField(base, path, o, n, k)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Field < out[j].Field })
	return out
}

func diffField(base Change, path string, o, n Field, k fieldKinds) []Change {
	var out []Change
	at := base
	at.Field = path
	if o.Type != n.Type {
		d := at
		d.Kind, d.Severity, d.From, d.To = k.typeChanged, k.sev.typeChange(o.Type, n.Type), o.Type, n.Type
		d.Text = fmt.Sprintf("%s is now %s, was %s", path, n.Type, o.Type)
		out = append(out, d)
	}
	if o.Required != n.Required {
		d := at
		d.Kind, d.Severity, d.From, d.To, d.Text = k.nowRequired, k.sev.nowRequired, "false", "true", path+" is now always there"
		if k.nowRequired == BodyFieldNowRequired {
			d.Text = path + " is now required"
		}
		if !n.Required {
			d.Kind, d.Severity, d.From, d.To, d.Text = k.nowOptional, k.sev.nowOptional, "true", "false", path+" may now be missing"
			if k.nowOptional == BodyFieldNowOptional {
				d.Text = path + " is now optional"
			}
		}
		out = append(out, d)
	}
	if o.Nullable != n.Nullable {
		d := at
		d.Kind, d.Severity, d.From, d.To, d.Text = k.nowNullable, k.sev.nowNullable, "false", "true", path+" can now be null"
		if !n.Nullable {
			d.Kind, d.Severity, d.From, d.To, d.Text = k.notNullable, k.sev.notNullable, "true", "false", path+" can no longer be null"
		}
		out = append(out, d)
	}
	out = append(out, enumChanges(at, o.Enum, n.Enum, k.enumRemoved, k.sev.enumRemoved, k.enumAdded, k.sev.enumAdded, path)...)
	return out
}

// hasAncestorIn says an ancestor of path ("a" or "a[]" for "a.b" and "a[].c") is in the list.
func hasAncestorIn(path string, list []string) bool {
	for _, other := range list {
		if other != path && (strings.HasPrefix(path, other+".") || strings.HasPrefix(path, other+"[]")) {
			return true
		}
	}
	return false
}

// subtree is the field at path and every field under it.
func subtree(fields map[string]Field, path string) map[string]Field {
	out := map[string]Field{}
	for p, f := range fields {
		if p == path || strings.HasPrefix(p, path+".") || strings.HasPrefix(p, path+"[]") {
			out[p] = f
		}
	}
	return out
}

func cloneBody(b *Body) *Body {
	if b == nil {
		return nil
	}
	return &Body{Required: b.Required, Media: slices.Clone(b.Media), Fields: cloneFields(b.Fields)}
}

func cloneResponse(r Response) Response {
	return Response{Media: slices.Clone(r.Media), Fields: cloneFields(r.Fields)}
}

func cloneFields(f map[string]Field) map[string]Field {
	out := make(map[string]Field, len(f))
	for k, v := range f {
		v.Enum = slices.Clone(v.Enum)
		out[k] = v
	}
	return out
}

func cloneOperation(o Operation) Operation {
	out := o
	out.Params = maps.Clone(o.Params)
	if out.Params == nil {
		out.Params = map[string]Param{}
	}
	out.Body = cloneBody(o.Body)
	out.Responses = make(map[string]Response, len(o.Responses))
	for k, v := range o.Responses {
		out.Responses[k] = cloneResponse(v)
	}
	out.Security = slices.Clone(o.Security)
	return out
}
