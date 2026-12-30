// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// edit runs f on the open flow and returns what it reports. The document
// publishes the new view itself when f changed it.
func (s *FlowService) edit(node string, f func(o *openFlow) error) error {
	var err error
	s.app.actor.Do(func() {
		if o, ok := s.docs[node]; ok {
			err = f(o)
		}
	})
	return err
}

// SetText sets a text field of the selected step, or of the flow when none
// is selected. Fields: name, description, when, timeout, retries, retryWait, version, overlay, open, over,
// preferVersion, maxConcurrency, rateLimit.
func (s *FlowService) SetText(node, field, value string) error {
	return s.edit(node, func(o *openFlow) error {
		d, id := o.doc, o.selected
		merge := id + "/" + field
		switch field {
		case "name", "description", "when", "version", "overlay", "open", "over":
			d.EditNodeMerged(merge, id, func(n *model.Node) { setNodeText(n, field, value) })
		case "timeout":
			dur, err := time.ParseDuration(value)
			if value != "" && err != nil {
				return errors.New("timeout must be a duration like 5s or 1m")
			}
			d.EditNodeMerged(merge, id, func(n *model.Node) { n.Timeout = dur })
		case "retries":
			n, err := strconv.Atoi(value)
			if value != "" && (err != nil || n < 0 || n > 10) {
				return errors.New("retries must be a whole number from 0 to 10")
			}
			d.EditNodeMerged(merge, id, func(node *model.Node) { node.Retries = n })
		case "retryWait":
			dur, err := time.ParseDuration(value)
			if value != "" && (err != nil || dur < 0) {
				return errors.New("the wait between retries must be a duration like 2s")
			}
			d.EditNodeMerged(merge, id, func(node *model.Node) { node.RetryWait = dur })
		case "flowName", "flowDescription", "preferVersion", "rateLimit":
			d.EditFlowMerged("flow/"+field, func(f *model.Flow) { setFlowText(f, field, value) })
		case "maxConcurrency":
			n, err := strconv.Atoi(value)
			if value != "" && (err != nil || n < 0) {
				return errors.New("max concurrency must be a whole number")
			}
			d.EditFlowMerged("flow/"+field, func(f *model.Flow) { f.Execution.MaxConcurrency = n })
		default:
			return fmt.Errorf("unknown field %q", field)
		}
		return nil
	})
}

func setNodeText(n *model.Node, field, value string) {
	switch field {
	case "name":
		n.Name = value
	case "description":
		n.Description = value
	case "when":
		n.When = value
	case "version":
		if n.Request != nil {
			n.Request.Version = value
		}
	case "overlay":
		if n.Request != nil {
			n.Request.Overlay = value
		}
	case "open":
		if n.Request != nil {
			n.Request.Open = value
		}
	case "over":
		if n.Request != nil {
			n.Request.Over = value
		}
	}
}

func setFlowText(f *model.Flow, field, value string) {
	switch field {
	case "flowName":
		f.Name = value
	case "flowDescription":
		f.Description = value
	case "preferVersion":
		f.PreferVersion = value
	case "rateLimit":
		f.Execution.RateLimit = value
	}
}

// SetParam sets parameter name of the selected step from the text the form
// holds; an empty text removes it. Typed parameters are converted by their
// kind, and a text that does not convert is ignored (the user is mid-typing).
func (s *FlowService) SetParam(node, name, value string) {
	_ = s.edit(node, func(o *openFlow) error {
		n, ok := o.doc.Node(o.selected)
		if !ok {
			return nil
		}
		v, keep := paramFrom(catalog().byType[string(n.Type)].Param(name))(value)
		if !keep && value != "" {
			return nil
		}
		o.doc.EditNodeMerged(o.selected+"/"+name, o.selected, func(n *model.Node) {
			if value == "" {
				n.Params = vm.DropParam(n.Params, name)
				return
			}
			n.Params = vm.SetParam(n.Params, name, v)
		})
		return nil
	})
}

// SetPairs replaces the rows of a key/value editor. Fields: with, headers,
// variables (steps); inputs, outputs (the flow).
func (s *FlowService) SetPairs(node, field string, rows []Pair) error {
	return s.edit(node, func(o *openFlow) error {
		d, id := o.doc, o.selected
		kv := oneOfEach(keyValuesOf(rows))
		switch field {
		case "with", "headers":
			d.EditNodeMerged(id+"/"+field, id, func(n *model.Node) { setCallPairs(n, field, kv) })
		case "variables":
			spec := catalog().byType[nodeType(d, id)]
			d.EditNodeMerged(id+"/vars", id, func(n *model.Node) { n.Params = withVariables(n.Params, spec, kv) })
		case "inputs":
			d.EditFlowMerged("flow/inputs", func(f *model.Flow) { f.Inputs = inputsKeepingTypes(f.Inputs, kv) })
		case "outputs":
			d.EditFlowMerged("flow/outputs", func(f *model.Flow) { f.Outputs = outputsKeepingTypes(f.Outputs, kv) })
		default:
			return fmt.Errorf("unknown field %q", field)
		}
		return nil
	})
}

// oneOfEach keeps one row for each name: where the first was, with the value of the last. The rows are written as a
// mapping, and Before: two rows of one name saved a file that could not be read again.
func oneOfEach(rows []model.KeyValue) []model.KeyValue {
	at := map[string]int{}
	out := make([]model.KeyValue, 0, len(rows))
	for _, r := range rows {
		if i, ok := at[r.Key]; ok {
			out[i].Value = r.Value
			continue
		}
		at[r.Key] = len(out)
		out = append(out, r)
	}
	return out
}

// inputsKeepingTypes is the inputs a key/value editor wrote, each with the
// type the input of that name had (the editor does not show types).
func inputsKeepingTypes(old []model.Input, rows []model.KeyValue) []model.Input {
	out := make([]model.Input, 0, len(rows))
	for _, x := range rows {
		in := model.Input{Name: x.Key, Default: x.Value}
		if i := slices.IndexFunc(old, func(o model.Input) bool { return o.Name == x.Key }); i >= 0 {
			in.Type = old[i].Type
		}
		out = append(out, in)
	}
	return out
}

// outputsKeepingTypes is the outputs a key/value editor wrote, each with the
// type the output of that name had.
func outputsKeepingTypes(old []model.Output, rows []model.KeyValue) []model.Output {
	out := make([]model.Output, 0, len(rows))
	for _, x := range rows {
		o := model.Output{Name: x.Key, Value: x.Value}
		if i := slices.IndexFunc(old, func(p model.Output) bool { return p.Name == x.Key }); i >= 0 {
			o.Type = old[i].Type
		}
		out = append(out, o)
	}
	return out
}

func nodeType(d *vm.FlowDoc, id string) string {
	n, _ := d.Node(id)
	return string(n.Type)
}

func setCallPairs(n *model.Node, field string, kv []model.KeyValue) {
	switch {
	case n.Type == "cleanup":
		if len(kv) == 0 {
			n.Params = vm.DropParam(n.Params, field)
			return
		}
		old, _ := vm.ParamValue(*n, field).([]model.Field)
		fields := make([]model.Field, 0, len(kv))
		for _, x := range kv {
			var value any = x.Value
			// A row shows a number, a list or a mapping as text: one left as it was keeps what the file holds.
			if i := slices.IndexFunc(old, func(f model.Field) bool { return f.Key == x.Key }); i >= 0 && fmt.Sprint(old[i].Value) == x.Value {
				value = old[i].Value
			}
			fields = append(fields, model.Field{Key: x.Key, Value: value})
		}
		n.Params = vm.SetParam(n.Params, field, fields)
	case n.Request != nil && field == "with":
		n.Request.With = kv
	case n.Request != nil && field == "headers":
		n.Request.Headers = kv
	case n.Subflow != nil && field == "with":
		n.Subflow.With = kv
	}
}

// SetCall chooses the request or flow the selected step calls.
func (s *FlowService) SetCall(node, ref string) {
	_ = s.edit(node, func(o *openFlow) error {
		n, ok := o.doc.Node(o.selected)
		if !ok {
			return nil
		}
		var choice *Choice
		choices := s.requestChoices(o.doc.Collection())
		if n.Subflow != nil {
			choices = flowChoices(o.doc.Collection())
		}
		for i := range choices {
			if choices[i].ID == ref {
				choice = &choices[i]
			}
		}
		if choice == nil {
			return nil
		}
		r := model.Ref{Collection: choice.Dep, ID: model.ID(choice.ID), Path: choice.Path}
		o.doc.EditNode(o.selected, func(n *model.Node) {
			switch {
			case n.Request != nil:
				n.Request.Request = r
			case n.Subflow != nil:
				n.Subflow.Flow = r
			}
		})
		return nil
	})
}

// SetHooks sets which API hooks the selected request step runs.
func (s *FlowService) SetHooks(node, mode string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.doc.EditNode(o.selected, func(n *model.Node) {
			if n.Request != nil {
				n.Request.Hooks = vm.HookControlOf(mode)
			}
		})
		return nil
	})
}

// ValueRow is one value of a set step as the card editor shows it: where the
// value comes from (expr, literal, response, generate), and the parts that
// source needs. Seed is text so a half-typed number does not get lost.
type ValueRow struct {
	Name   string `json:"name"`
	From   string `json:"from"`
	Value  string `json:"value"`
	In     string `json:"in"`
	Path   string `json:"path"`
	Header string `json:"header"`
	Cookie string `json:"cookie"`
	Regex  string `json:"regex"`
	Seed   string `json:"seed"`
	Keep   string `json:"keep"` // "", collection or global: where else the value is remembered (see model.SetValue.Keep)
}

// SetValues replaces the values of the selected set step. A step that is not a
// set is refused; a seed that is not a whole number is dropped, as the editor
// shows it as typing in progress.
func (s *FlowService) SetValues(node string, rows []ValueRow) error {
	return s.edit(node, func(o *openFlow) error {
		n, ok := o.doc.Node(o.selected)
		if !ok || n.Type != "set" {
			return fmt.Errorf("only a set step has values")
		}
		o.doc.EditNodeMerged(o.selected+"/values", o.selected, func(n *model.Node) {
			n.Values = valuesOf(rows)
			n.Params = vm.DropParam(vm.DropParam(n.Params, "target"), "value") // the older single form is replaced
		})
		return nil
	})
}

func valuesOf(rows []ValueRow) []model.SetValue {
	out := make([]model.SetValue, 0, len(rows))
	for _, r := range rows {
		v := model.SetValue{Name: r.Name, From: r.From, Where: r.In, Path: r.Path, Header: r.Header, Cookie: r.Cookie, Regex: r.Regex, Keep: r.Keep}
		if r.From != "response" {
			v.Value = r.Value
		}
		v.Seed, _ = strconv.ParseInt(strings.TrimSpace(r.Seed), 10, 64)
		out = append(out, v)
	}
	return out
}

// valueRowsOf are the rows the editor shows for a set step: its values, or the
// single target and value of the older form as one row.
func valueRowsOf(n model.Node) []ValueRow {
	rows := make([]ValueRow, 0, len(n.Values))
	for _, v := range n.Values {
		text, _ := v.Value.(string)
		row := ValueRow{Name: v.Name, From: v.From, Value: text, In: v.Where, Path: v.Path, Header: v.Header, Cookie: v.Cookie, Regex: v.Regex, Keep: v.Keep}
		if v.Seed != 0 {
			row.Seed = strconv.FormatInt(v.Seed, 10)
		}
		rows = append(rows, row)
	}
	if target := vm.ParamText(n, "target"); len(rows) == 0 && target != "" {
		rows = append(rows, ValueRow{Name: strings.TrimPrefix(target, "vars."), Value: vm.ParamText(n, "value")})
	}
	return rows
}
