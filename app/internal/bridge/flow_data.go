// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// ConnectData makes step toStep read a value that step fromStep makes: it writes
// the template that reads it into a field of toStep, as one change that Undo
// takes back. outPath is what to read of the step's outputs (status, body.token);
// an empty fromStep means the flow's own input outPath, as the Start card
// offers it. field says where it goes: "with.<name>" or "headers.<name>" of a
// request or flow step, "param.<name>" of any step, "values.<n>" for the value
// row n of a set step. It is refused, with the reason, when toStep cannot read
// what fromStep makes (it runs before it, or in another branch); nothing changes
// then.
func (s *FlowService) ConnectData(node, fromStep, outPath, toStep, field string) error {
	return s.edit(node, func(o *openFlow) error {
		if fromStep != "" {
			if ok, why := o.doc.CanRead(fromStep, toStep); !ok {
				return fmt.Errorf("%s", why)
			}
		}
		target, ok := o.doc.Node(toStep)
		if !ok {
			return fmt.Errorf("there is no step %s", toStep)
		}
		place, err := placeFor(target, field)
		if err != nil {
			return err
		}
		ref := readRef(fromStep, outPath)
		o.doc.EditNode(toStep, func(n *model.Node) { place(n, ref) })
		return nil
	})
}

// readRef is what reads a value: nodes.<step>.<path>, or inputs.<name>.
func readRef(step, path string) string {
	if step == "" {
		return "inputs." + path
	}
	if path == "" {
		return "nodes." + step
	}
	return "nodes." + step + "." + path
}

// placer writes a reference into a node.
type placer func(n *model.Node, ref string)

// placeFor is how a reference is written into field of n; an error says why the
// step has no such field.
func placeFor(n model.Node, field string) (placer, error) {
	kind, name, _ := strings.Cut(field, ".")
	switch {
	case (kind == "with" || kind == "headers") && name != "":
		return placeInCall(n, kind, name)
	case kind == "param" && name != "":
		return placeInParam(n, name)
	case kind == "values":
		return placeInValue(n, name)
	}
	return nil, fmt.Errorf("%q is not a place a value can go (use with.<name>, headers.<name>, param.<name> or values.<n>)", field)
}

func placeInCall(n model.Node, kind, name string) (placer, error) {
	if n.Type == "cleanup" {
		return placeInRows(n, kind, name)
	}
	call := n.Request != nil || n.Subflow != nil
	if !call || (kind == "headers" && n.Request == nil) {
		return nil, fmt.Errorf("step %s has no %s to pass a value into", n.ID, kind)
	}
	return func(n *model.Node, ref string) {
		var pairs *[]model.KeyValue
		switch {
		case n.Request != nil && kind == "headers":
			pairs = &n.Request.Headers
		case n.Request != nil:
			pairs = &n.Request.With
		default:
			pairs = &n.Subflow.With
		}
		*pairs = setPair(*pairs, name, "{{"+ref+"}}")
	}, nil
}

// placeInRows puts a reference into a row of a Clean up step's with or headers.
func placeInRows(n model.Node, kind, name string) (placer, error) {
	if vm.ParamValue(n, kind) != nil {
		if _, rows := vm.ParamValue(n, kind).([]model.Field); !rows {
			return nil, fmt.Errorf("%s of step %s is text, not rows: clear it first", kind, n.ID)
		}
	}
	return func(n *model.Node, ref string) {
		rows := mapRows(*n, kind)
		kv := make([]model.KeyValue, 0, len(rows)+1)
		for _, r := range rows {
			kv = append(kv, model.KeyValue{Key: r.Key, Value: r.Value})
		}
		setCallPairs(n, kind, setPair(kv, name, "{{"+ref+"}}"))
	}, nil
}

// setPair sets key's value, keeping its place, or appends it.
func setPair(pairs []model.KeyValue, key, value string) []model.KeyValue {
	out := append([]model.KeyValue(nil), pairs...)
	for i := range out {
		if out[i].Key == key {
			out[i].Value = value
			return out
		}
	}
	return append(out, model.KeyValue{Key: key, Value: value})
}

func placeInParam(n model.Node, name string) (placer, error) {
	var param *flowParam
	for _, p := range catalog().byType[string(n.Type)].Params {
		if p.Name == name {
			param = &flowParam{kind: p.Kind}
		}
	}
	if param == nil {
		return nil, fmt.Errorf("step %s has no field %s", n.ID, name)
	}
	if n.Type == "cleanup" && (name == "with" || name == "headers") {
		return nil, fmt.Errorf("%s of step %s is rows: name one, as %s.<name>", name, n.ID, name)
	}
	if param.kind == "bool" || param.kind == "int" || param.kind == "enum" || param.kind == "duration" {
		return nil, fmt.Errorf("%s of step %s is a choice, not something that reads a value", name, n.ID)
	}
	expr := param.kind == "expr"
	if expr && vm.ParamText(n, name) != "" {
		return nil, fmt.Errorf("%s of step %s already has a test: add the value to it there", name, n.ID)
	}
	return func(n *model.Node, ref string) {
		text := "{{" + ref + "}}"
		if expr {
			text = ref
		}
		if old := vm.ParamText(*n, name); old != "" {
			text = old + " " + text
		}
		n.Params = vm.SetParam(n.Params, name, text)
	}, nil
}

type flowParam struct{ kind string }

func placeInValue(n model.Node, index string) (placer, error) {
	i, err := strconv.Atoi(index)
	if n.Type != "set" || err != nil || i < 0 || i >= len(n.Values) {
		return nil, fmt.Errorf("step %s has no value %s", n.ID, index)
	}
	return func(n *model.Node, ref string) {
		n.Values[i].Value = "{{" + ref + "}}"
		if n.Values[i].From == "literal" {
			n.Values[i].From = ""
		}
	}, nil
}

// WireChoices is what a value wire from step `from` to step `to` can say: which
// part of what `from` makes to take, and where in `to` to put it. When `to`
// cannot read `from`, Reason says why and nothing else is offered.
type WireChoices struct {
	Reason  string      `json:"reason,omitempty"`
	Outputs []string    `json:"outputs"`
	Fields  []WireField `json:"fields"`
}

// WireField is a place a value can go. NeedsName means ID ends in a dot and the
// person types the name of the new entry (a with value, a header).
type WireField struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	NeedsName bool   `json:"needsName,omitempty"`
}

// WireChoices lists the choices for a wire from `from` to `to`.
func (s *FlowService) WireChoices(node, from, to string) WireChoices {
	out := WireChoices{Outputs: []string{}, Fields: []WireField{}}
	_ = s.edit(node, func(o *openFlow) error {
		if ok, why := o.doc.CanRead(from, to); !ok {
			out.Reason = why
			return nil
		}
		source, _ := o.doc.Node(from)
		target, _ := o.doc.Node(to)
		out.Outputs = outputsOfStep(source)
		out.Fields = fieldsOfStep(target)
		return nil
	})
	return out
}

// outputsOfStep is what a step makes that a later step can read, by name.
func outputsOfStep(n model.Node) []string {
	switch {
	case n.Request != nil:
		return []string{"status", "body", "headers", "time"}
	case n.Type == "set":
		var names []string
		for _, row := range valueRowsOf(n) {
			names = append(names, row.Name)
		}
		return names
	case n.Type == "fetch" || n.Type == "webhook":
		return []string{"status", "body", "headers", "value"}
	}
	return []string{}
}

// fieldsOfStep is where a step takes a value in.
func fieldsOfStep(n model.Node) []WireField {
	var out []WireField
	switch {
	case n.Request != nil:
		out = append(out, WireField{ID: "with.", Label: "a value passed in…", NeedsName: true}, WireField{ID: "headers.", Label: "a header…", NeedsName: true})
	case n.Subflow != nil:
		out = append(out, WireField{ID: "with.", Label: "an input…", NeedsName: true})
	case n.Type == "set":
		for i, row := range valueRowsOf(n) {
			out = append(out, WireField{ID: "values." + strconv.Itoa(i), Label: "the value of " + cmp.Or(row.Name, "row "+strconv.Itoa(i+1))})
		}
	}
	for _, p := range catalog().byType[string(n.Type)].Params {
		// A set's target names the variable it writes: it is not read as a template, so a value put there makes no link.
		if n.Type == "set" && p.Name == "target" {
			continue
		}
		if p.Kind == "text" || p.Kind == "any" || p.Kind == "string" || p.Kind == "expr" {
			out = append(out, WireField{ID: "param." + p.Name, Label: p.Name})
		}
	}
	return out
}

// WireChildView is one thing inside the value a wire would take, to click.
type WireChildView struct {
	Name   string `json:"name"`
	Path   string `json:"path"` // what to take to read it
	Sample string `json:"sample"`
	Branch bool   `json:"branch"` // it holds more to click into
}

// WirePreviewView is what taking a path of a step would pass, by the step's last run.
type WirePreviewView struct {
	Ran      bool            `json:"ran"`   // the step has run: without a run there is nothing to show
	Found    bool            `json:"found"` // the last run's values have something at the path
	Text     string          `json:"text"`
	Children []WireChildView `json:"children"`
}

// WirePreview reads path in the values step `from` made in the last run, for the wire dialog's live preview and the
// tree to click through. An empty step (the flow's own input) has no run to read.
func (s *FlowService) WirePreview(node, from, path string) WirePreviewView {
	out := WirePreviewView{Children: []WireChildView{}}
	if from == "" {
		return out
	}
	_ = s.edit(node, func(o *openFlow) error {
		d, ran := o.run.Detail(from)
		p := vm.PreviewWire(d, ran, path)
		out.Ran, out.Found, out.Text = p.Ran, p.Found, p.Text
		for _, c := range p.Children {
			out.Children = append(out.Children, WireChildView{Name: c.Name, Path: c.Path, Sample: c.Sample, Branch: c.Branch})
		}
		return nil
	})
	return out
}
