// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// authorOp is one small change of flowi_edit. Which fields it takes depends on op; a field the op does not use is ignored
// only when empty, so a wrong call is told what the op takes.
type authorOp struct {
	Op     string            `json:"op"`
	Key    string            `json:"key,omitempty"` // header, query, extract, step, input or output name
	Value  *string           `json:"value,omitempty"`
	Values []string          `json:"values,omitempty"`
	With   map[string]string `json:"with,omitempty"`
	Node   *authorNode       `json:"node,omitempty"`
	After  string            `json:"after,omitempty"` // add_node: the step it follows (default: the end)

	Extract *authorExtract `json:"extract,omitempty"`
	Input   *authorInput   `json:"input,omitempty"`
	Output  *authorOutput  `json:"output,omitempty"`
}

// requestOps and flowOps are the ops of each kind: the failure for a wrong one lists them, and says what each takes.
func requestOps() map[string]string {
	return map[string]string{
		"set_method": "value", "set_url": "value", "set_header": "key, value", "remove_header": "key", "set_query": "key, value", "remove_query": "key",
		"set_body": "value (JSON or text)", "clear_body": "", "set_auth": "value (named authentication; empty clears)", "add_check": "value", "remove_check": "value",
		"set_expect": "value (status like 201 or 2xx)", "set_extract": "extract", "remove_extract": "key",
		"set_tags": "values", "set_status": "value", "set_description": "value", "set_name": "value", "rename": "value (new path)",
	}
}

func flowOps() map[string]string {
	return map[string]string{
		"add_node": "node, after (optional step id)", "remove_node": "key (step id)", "set_with": "key (step id), with", "set_when": "key (step id), value",
		"set_input": "input", "remove_input": "key", "set_output": "output", "remove_output": "key",
		"set_tags": "values", "set_status": "value", "set_description": "value", "set_name": "value", "rename": "value (new path)",
	}
}

// decodeOps reads the ops of a call one by one, so a mistake is named by its place: ops[2] has no field "val".
func decodeOps(raw []json.RawMessage, kind authorKind) ([]authorOp, *mcp.Failure) {
	if len(raw) == 0 {
		return nil, mcp.Fail(mcp.CodeInvalidArguments, "ops is empty: give at least one operation").With("valid_ops", slices.Sorted(maps.Keys(opsOf(kind))))
	}
	valid := opsOf(kind)
	ops := make([]authorOp, 0, len(raw))
	for i, r := range raw {
		var op authorOp
		if f := decodeSpec(fmt.Sprintf("ops[%d]", i), r, &op); f != nil {
			return nil, f
		}
		if _, ok := valid[op.Op]; !ok {
			names := slices.Sorted(maps.Keys(valid))
			f := mcp.Fail(mcp.CodeInvalidArguments, "ops[%d]: %q is not an operation on a %s", i, op.Op, kind).With("valid_ops", names)
			if near := mcp.Closest(op.Op, names, 3); len(near) > 0 {
				f = f.Suggesting(near...)
			}
			return nil, f
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func opsOf(kind authorKind) map[string]string {
	if kind == kindFlow {
		return flowOps()
	}
	return requestOps()
}

// needs reports a missing field of an op, with what the op takes.
func (op authorOp) needs(i int, kind authorKind, ok bool, field string) *mcp.Failure {
	if ok {
		return nil
	}
	return mcp.Fail(mcp.CodeInvalidArguments, "ops[%d] %s needs %s", i, op.Op, field).With("takes", opsOf(kind)[op.Op])
}

func (op authorOp) text() (string, bool) {
	if op.Value == nil {
		return "", false
	}
	return *op.Value, true
}

// requestEdit is a request being edited: the whole request, the version the ops work on and the path it may move to.
type requestEdit struct {
	r       model.Request
	version int
	newPath string
}

// editRequest applies ops to a copy of r. Nothing the workspace holds is changed: every list an op touches is copied first.
func (a *authorToolset) editRequest(c model.Collection, r model.Request, version string, ops []authorOp) (requestEdit, *mcp.Failure) {
	e := requestEdit{r: r}
	e.r.Versions = slices.Clone(r.Versions)
	e.r.Tags = slices.Clone(r.Tags)
	idx, f := pickVersion(e.r, version)
	if f != nil {
		return e, f
	}
	e.version = idx
	for i, op := range ops {
		if f := a.applyRequestOp(c, &e, i, op); f != nil {
			return e, f
		}
	}
	return e, nil
}

func pickVersion(r model.Request, label string) (int, *mcp.Failure) {
	if label == "" {
		label = r.Default
	}
	if label == "" {
		return 0, nil
	}
	labels := make([]string, 0, len(r.Versions))
	for i, v := range r.Versions {
		if v.Label == label {
			return i, nil
		}
		labels = append(labels, v.Label)
	}
	return 0, mcp.Fail(mcp.CodeNotFound, "the request has no version %q", label).Suggesting(labels...)
}

func (a *authorToolset) applyRequestOp(c model.Collection, e *requestEdit, i int, op authorOp) *mcp.Failure {
	v := &e.r.Versions[e.version]
	val, hasVal := op.text()
	switch op.Op {
	case "set_method":
		if f := op.needs(i, kindRequest, hasVal && val != "", "value"); f != nil {
			return f
		}
		v.Method = strings.ToUpper(val)
	case "set_url":
		if f := op.needs(i, kindRequest, hasVal && val != "", "value"); f != nil {
			return f
		}
		if f := firstFailure(checkCredential("url", "", val), checkURLCredentials(val)); f != nil {
			return f
		}
		v.URL = val
	case "set_header":
		return setPair(&v.Headers, "header", i, op)
	case "remove_header":
		return removePair(&v.Headers, "header", i, op)
	case "set_query":
		return setPair(&v.Query, "query", i, op)
	case "remove_query":
		return removePair(&v.Query, "query", i, op)
	case "set_body":
		if f := op.needs(i, kindRequest, hasVal, "value"); f != nil {
			return f
		}
		if f := checkBodyCredentials("body", val); f != nil {
			return f
		}
		v.Body = bodyOf(val)
	case "clear_body":
		v.Body = model.Body{}
	case "set_auth":
		if f := op.needs(i, kindRequest, hasVal, "value (use an empty value to clear)"); f != nil {
			return f
		}
		if val == "" {
			v.Auth = nil
			return nil
		}
		if f := a.authRef(c, val); f != nil {
			return f
		}
		v.Auth = &model.Auth{Use: val}
	case "add_check":
		if f := op.needs(i, kindRequest, hasVal && val != "", "value"); f != nil {
			return f
		}
		if f := checkCredential("check", "", val); f != nil {
			return f
		}
		if !slices.Contains(v.Assert, val) {
			v.Assert = append(slices.Clone(v.Assert), val)
		}
	case "remove_check":
		return removeCheck(v, i, op)
	case "set_expect":
		if f := op.needs(i, kindRequest, hasVal, "value"); f != nil {
			return f
		}
		v.Expect = val
	case "set_extract":
		return setExtract(v, i, op)
	case "remove_extract":
		if f := op.needs(i, kindRequest, op.Key != "", "key"); f != nil {
			return f
		}
		if !slices.ContainsFunc(v.Extract, func(x model.Extraction) bool { return x.Name == op.Key }) {
			return mcp.Fail(mcp.CodeNotFound, "the version has no extract %q", op.Key).Suggesting(extractNames(v.Extract)...)
		}
		v.Extract = slices.DeleteFunc(slices.Clone(v.Extract), func(x model.Extraction) bool { return x.Name == op.Key })
	case "rename":
		return e.rename(kindRequest, i, op)
	default:
		return applyMetaOp(&e.r.Meta, &e.r.Tags, &e.r.Status, kindRequest, i, op)
	}
	return nil
}

func firstFailure(fs ...*mcp.Failure) *mcp.Failure {
	for _, f := range fs {
		if f != nil {
			return f
		}
	}
	return nil
}

func (e *requestEdit) rename(kind authorKind, i int, op authorOp) *mcp.Failure {
	val, ok := op.text()
	if f := op.needs(i, kind, ok && val != "", "value (the new path)"); f != nil {
		return f
	}
	p, f := cleanAuthorPath(kind, val)
	if f != nil {
		return f
	}
	e.newPath = p
	return nil
}

func setPair(list *[]model.KeyValue, what string, i int, op authorOp) *mcp.Failure {
	val, ok := op.text()
	if f := op.needs(i, kindRequest, op.Key != "" && ok, "key and value"); f != nil {
		return f
	}
	if f := checkCredential(what+" "+op.Key, op.Key, val); f != nil {
		return f
	}
	out := slices.Clone(*list)
	if j := slices.IndexFunc(out, func(x model.KeyValue) bool { return strings.EqualFold(x.Key, op.Key) }); j >= 0 {
		out[j].Value = val
		out[j].Disabled = false
	} else {
		out = append(out, model.KeyValue{Key: op.Key, Value: val})
	}
	*list = out
	return nil
}

func removePair(list *[]model.KeyValue, what string, i int, op authorOp) *mcp.Failure {
	if f := op.needs(i, kindRequest, op.Key != "", "key"); f != nil {
		return f
	}
	if !slices.ContainsFunc(*list, func(x model.KeyValue) bool { return strings.EqualFold(x.Key, op.Key) }) {
		names := make([]string, 0, len(*list))
		for _, x := range *list {
			names = append(names, x.Key)
		}
		return mcp.Fail(mcp.CodeNotFound, "the version has no %s %q", what, op.Key).Suggesting(mcp.Closest(op.Key, names, 3)...)
	}
	*list = slices.DeleteFunc(slices.Clone(*list), func(x model.KeyValue) bool { return strings.EqualFold(x.Key, op.Key) })
	return nil
}

func removeCheck(v *model.RequestVersion, i int, op authorOp) *mcp.Failure {
	val, ok := op.text()
	if f := op.needs(i, kindRequest, ok && val != "", "value (the check as written)"); f != nil {
		return f
	}
	if !slices.Contains(v.Assert, val) {
		return mcp.Fail(mcp.CodeNotFound, "the version has no check %q", val).Suggesting(mcp.Closest(val, v.Assert, 3)...).With("checks", v.Assert)
	}
	v.Assert = slices.DeleteFunc(slices.Clone(v.Assert), func(x string) bool { return x == val })
	return nil
}

func setExtract(v *model.RequestVersion, i int, op authorOp) *mcp.Failure {
	if f := op.needs(i, kindRequest, op.Extract != nil, "extract"); f != nil {
		return f
	}
	x, f := extractOf(*op.Extract)
	if f != nil {
		return f
	}
	out := slices.Clone(v.Extract)
	if j := slices.IndexFunc(out, func(y model.Extraction) bool { return y.Name == x.Name }); j >= 0 {
		out[j] = x
	} else {
		out = append(out, x)
	}
	v.Extract = out
	return nil
}

func extractNames(list []model.Extraction) []string {
	out := make([]string, 0, len(list))
	for _, x := range list {
		out = append(out, x.Name)
	}
	return out
}

// applyMetaOp is the ops requests and flows share: name, description, tags and status.
func applyMetaOp(meta *model.Meta, tags *[]string, status *string, kind authorKind, i int, op authorOp) *mcp.Failure {
	val, hasVal := op.text()
	switch op.Op {
	case "set_name", "set_description":
		if f := op.needs(i, kind, hasVal, "value"); f != nil {
			return f
		}
		if f := checkCredential("a name or description", "", val); f != nil {
			return f
		}
		if op.Op == "set_name" {
			meta.Name = val
		} else {
			meta.Description = val
		}
	case "set_tags":
		*tags = slices.Clone(op.Values)
	case "set_status":
		if f := op.needs(i, kind, hasVal, "value (empty clears)"); f != nil {
			return f
		}
		*status = val
	default:
		return mcp.Fail(mcp.CodeInvalidArguments, "ops[%d]: %q is not an operation on a %s", i, op.Op, kind).With("valid_ops", slices.Sorted(maps.Keys(opsOf(kind))))
	}
	return nil
}

// flowEdit is a flow being edited.
type flowEdit struct {
	f       model.Flow
	newPath string
}

func (a *authorToolset) editFlow(c model.Collection, f model.Flow, ops []authorOp) (flowEdit, *mcp.Failure) {
	e := flowEdit{f: f}
	e.f.Tags = slices.Clone(f.Tags)
	for i, op := range ops {
		if fail := a.applyFlowOp(c, &e, i, op); fail != nil {
			return e, fail
		}
	}
	return e, nil
}

func (a *authorToolset) applyFlowOp(c model.Collection, e *flowEdit, i int, op authorOp) *mcp.Failure {
	val, hasVal := op.text()
	switch op.Op {
	case "add_node":
		if f := op.needs(i, kindFlow, op.Node != nil, "node"); f != nil {
			return f
		}
		at := -1
		if op.After != "" {
			j := slices.IndexFunc(e.f.Nodes, func(n model.Node) bool { return n.ID == op.After })
			if j < 0 {
				return mcp.Fail(mcp.CodeNotFound, "the flow has no step %q to put the new one after", op.After).Suggesting(mcp.Closest(op.After, nodeIDs(e.f.Nodes), 3)...).With("steps", nodeIDs(e.f.Nodes))
			}
			at = j + 1
		}
		return a.addNode(c, &e.f, *op.Node, at)
	case "remove_node":
		return removeNode(&e.f, i, op)
	case "set_with":
		return setNodeWith(&e.f, i, op)
	case "set_when":
		return setNodeWhen(&e.f, i, op, val, hasVal)
	case "set_input":
		if f := op.needs(i, kindFlow, op.Input != nil, "input"); f != nil {
			return f
		}
		return a.addInput(&e.f, *op.Input)
	case "remove_input":
		if f := op.needs(i, kindFlow, op.Key != "", "key"); f != nil {
			return f
		}
		if !slices.ContainsFunc(e.f.Inputs, func(x model.Input) bool { return x.Name == op.Key }) {
			return mcp.Fail(mcp.CodeNotFound, "the flow has no input %q", op.Key)
		}
		e.f.Inputs = slices.DeleteFunc(slices.Clone(e.f.Inputs), func(x model.Input) bool { return x.Name == op.Key })
	case "set_output":
		if f := op.needs(i, kindFlow, op.Output != nil, "output"); f != nil {
			return f
		}
		return a.addOutput(&e.f, *op.Output)
	case "remove_output":
		if f := op.needs(i, kindFlow, op.Key != "", "key"); f != nil {
			return f
		}
		if !slices.ContainsFunc(e.f.Outputs, func(x model.Output) bool { return x.Name == op.Key }) {
			return mcp.Fail(mcp.CodeNotFound, "the flow has no output %q", op.Key)
		}
		e.f.Outputs = slices.DeleteFunc(slices.Clone(e.f.Outputs), func(x model.Output) bool { return x.Name == op.Key })
	case "rename":
		if f := op.needs(i, kindFlow, hasVal && val != "", "value (the new path)"); f != nil {
			return f
		}
		p, f := cleanAuthorPath(kindFlow, val)
		if f != nil {
			return f
		}
		e.newPath = p
	default:
		return applyMetaOp(&e.f.Meta, &e.f.Tags, &e.f.Status, kindFlow, i, op)
	}
	return nil
}

// stepIndex finds the step an op names among the flow's top-level steps.
func stepIndex(f *model.Flow, i int, op authorOp) (int, *mcp.Failure) {
	if fail := op.needs(i, kindFlow, op.Key != "", "key (the step id)"); fail != nil {
		return 0, fail
	}
	j := slices.IndexFunc(f.Nodes, func(n model.Node) bool { return n.ID == op.Key })
	if j < 0 {
		return 0, mcp.Fail(mcp.CodeNotFound, "the flow has no step %q at its top level", op.Key).Suggesting(mcp.Closest(op.Key, nodeIDs(f.Nodes), 3)...).With("steps", nodeIDs(f.Nodes))
	}
	return j, nil
}

// removeNode takes a step out of the flow. A step another step waits for is not removed: it would leave the arrows of the
// others pointing at nothing, and what to rewire is the person's to decide.
func removeNode(f *model.Flow, i int, op authorOp) *mcp.Failure {
	j, fail := stepIndex(f, i, op)
	if fail != nil {
		return fail
	}
	var waiting []string
	for _, n := range f.Nodes {
		if slices.Contains(n.Needs, op.Key) || slices.Contains(n.AfterFailureOf, op.Key) || n.Attach == op.Key {
			waiting = append(waiting, n.ID)
		}
	}
	if len(waiting) > 0 {
		return mcp.Fail(mcp.CodeInvalidArguments, "step %q cannot be removed: %s wait for it", op.Key, strings.Join(waiting, ", ")).
			With("how", "change their needs first with a flow edit in the app, or leave the step in")
	}
	if len(f.Nodes[j].Children()) > 0 {
		return mcp.Fail(mcp.CodeInvalidArguments, "step %q holds other steps; this tool only removes plain request and subflow steps", op.Key)
	}
	f.Nodes = slices.Delete(slices.Clone(f.Nodes), j, j+1)
	return nil
}

func setNodeWith(f *model.Flow, i int, op authorOp) *mcp.Failure {
	j, fail := stepIndex(f, i, op)
	if fail != nil {
		return fail
	}
	for k, v := range op.With {
		if fail := checkCredential("with "+k, k, v); fail != nil {
			return fail
		}
	}
	nodes := slices.Clone(f.Nodes)
	n := nodes[j]
	switch {
	case n.Request != nil:
		call := *n.Request
		call.With = pairs(op.With)
		n.Request = &call
	case n.Subflow != nil:
		call := *n.Subflow
		call.With = pairs(op.With)
		n.Subflow = &call
	default:
		return mcp.Fail(mcp.CodeInvalidArguments, "step %q is a %s step: only request and subflow steps have with values", op.Key, n.Type)
	}
	nodes[j] = n
	f.Nodes = nodes
	return nil
}

func setNodeWhen(f *model.Flow, i int, op authorOp, val string, hasVal bool) *mcp.Failure {
	j, fail := stepIndex(f, i, op)
	if fail != nil {
		return fail
	}
	if fail := op.needs(i, kindFlow, hasVal, "value (empty clears)"); fail != nil {
		return fail
	}
	nodes := slices.Clone(f.Nodes)
	nodes[j].When = val
	f.Nodes = nodes
	return nil
}
