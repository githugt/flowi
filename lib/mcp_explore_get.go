// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/internal/yamldoc"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// Limits of a summary: what a model needs to decide, not the file.
const (
	getMaxSteps    = 30
	getMaxKeys     = 12
	getMaxUsedBy   = 10
	getMaxHeaders  = 15
	getMaxLine     = 100
	getMaxQuery    = 600
	getMaxDescribe = 240
)

type getArgs struct {
	Ref, Kind, Version, Detail string
}

func (m *mcpTools) get(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a getArgs
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	s, f := m.resolve("flowi_get", c, a.Ref, a.Kind)
	if f != nil {
		return mcp.Result{}, f
	}
	if s.flow != nil && a.Version != "" {
		return mcp.Result{}, mcp.Fail(mcp.CodeInvalidArguments, "flows have no versions: version is for requests").Suggesting("leave out version")
	}
	if s.req != nil {
		return m.getRequest(c, *s.req, a)
	}
	return m.getFlow(c, *s.flow, a)
}

// requestOut is the summary of a request.
type requestOut struct {
	Kind        string              `json:"kind"`
	Path        string              `json:"path"`
	Name        string              `json:"name,omitempty"`
	ID          string              `json:"id"`
	Description string              `json:"description,omitempty"`
	Operation   string              `json:"operation_id,omitempty"`
	Protocol    string              `json:"protocol,omitempty"`
	Version     string              `json:"version"`
	Default     string              `json:"default_version,omitempty"`
	Versions    []string            `json:"versions,omitempty"`
	Method      string              `json:"method,omitempty"`
	URL         string              `json:"url,omitempty"`
	Query       []string            `json:"query,omitempty"`
	Headers     map[string]string   `json:"headers,omitempty"`
	Body        *bodyOutline        `json:"body,omitempty"`
	Auth        string              `json:"auth,omitempty"`
	Extract     []string            `json:"extract,omitempty"`
	Checks      []string            `json:"checks,omitempty"`
	Hooks       map[string][]string `json:"hooks,omitempty"`
	Reads       []string            `json:"reads,omitempty"`
	Writes      []string            `json:"writes,omitempty"`
	UsedBy      []string            `json:"used_by,omitempty"`
	Tags        []string            `json:"tags,omitempty"`
	Status      string              `json:"status,omitempty"`
	Statement   string              `json:"statement,omitempty"`
	Next        []string            `json:"next,omitempty"`
}

// bodyOutline says what a body is without showing it: its kind, its size, and the names of its fields.
type bodyOutline struct {
	Kind  string   `json:"kind"`
	Bytes int      `json:"bytes,omitempty"`
	Keys  []string `json:"keys,omitempty"`
	File  string   `json:"file,omitempty"`
	Note  string   `json:"note,omitempty"`
}

func (m *mcpTools) getRequest(c model.Collection, r model.Request, a getArgs) (mcp.Result, error) {
	v, f := m.pickVersion(r, a.Version)
	if f != nil {
		return mcp.Result{}, f
	}
	if a.Detail == "full" {
		return m.fullDefinition("request "+r.Path, kindRequestDefinition, r.Path, func() ([]byte, error) { return m.w.store.EncodeRequest(r) }, v.Label, a.Version != "")
	}
	out := requestOut{Kind: exploreRequest, Path: r.Path, Name: shownName(r.Name, r.Path), ID: string(r.ID), Description: exploreClipText(r.Description, getMaxDescribe),
		Operation: r.Operation, Version: v.Label, Tags: c.RequestTags(r), Status: c.RequestStatus(r).Name}
	if len(r.Versions) > 1 {
		out.Default = exploreVersion(r).Label
		for _, ver := range r.Versions {
			method, target := requestEndpoint(ver)
			out.Versions = append(out.Versions, ver.Label+": "+strings.TrimSpace(method+" "+exploreClipText(target, getMaxLine)))
		}
	}
	m.fillProtocol(&out, v)
	out.Hooks, out.Checks = hookAndCheckNames(r, v)
	out.Extract = exploreExtractNames(v)
	out.Reads, out.Writes = exploreFiles(r, v)
	out.UsedBy = m.requestUsedBy(c, r)
	out.Next = m.getNext(exploreRequest, r.Path)
	return m.result("request "+r.Path, out)
}

// pickVersion returns the version asked for, or the one the request opens on. An unknown label names the real ones.
func (m *mcpTools) pickVersion(r model.Request, label string) (model.RequestVersion, *mcp.Failure) {
	if label == "" {
		return exploreVersion(r), nil
	}
	for _, v := range r.Versions {
		if v.Label == label {
			return v, nil
		}
	}
	labels := make([]string, 0, len(r.Versions))
	for _, v := range r.Versions {
		labels = append(labels, v.Label)
	}
	f := mcp.Fail(mcp.CodeNotFound, "request %s has no version %q", r.Path, label).Suggesting(labels...)
	return model.RequestVersion{}, m.next(f, "flowi_get", map[string]any{"ref": r.Path}, "the default version")
}

// fillProtocol puts what the version sends in the summary: for HTTP the method, URL, query names, headers and body
// outline; for the other protocols their own few facts.
func (m *mcpTools) fillProtocol(out *requestOut, v model.RequestVersion) {
	switch {
	case v.Async != nil:
		out.Protocol = "async " + v.Async.Protocol
		out.Method = v.Async.Action()
		out.URL = exploreClipText(redactURL(v.Async.Server)+" "+v.Async.Channel, getMaxLine)
		out.Headers = shownHeaders(v.Headers)
		return
	case v.GRPC != nil:
		out.Protocol = "grpc"
		out.Method = "GRPC"
		out.URL = redactURL(v.GRPC.Server) + " " + v.GRPC.Method
		out.Headers = shownHeaders(v.Headers)
		out.Body = outlineBody(v.GRPC.Body)
		return
	case v.Dataset != nil:
		out.Protocol = "database " + v.Dataset.Driver
		out.Statement = exploreClipText(redactText(v.Dataset.Query), getMaxQuery)
		return
	case v.File != nil:
		out.Protocol = "data file " + v.File.Format
		out.URL = v.File.Path
		out.Statement = exploreClipText(redactText(v.File.Query), getMaxQuery)
		return
	}
	out.Method, out.URL = v.Method, redactURL(v.URL)
	for _, q := range v.Query {
		if !q.Disabled {
			out.Query = append(out.Query, q.Key)
		}
	}
	out.Headers = shownHeaders(v.Headers)
	out.Body = outlineBody(v.Body)
	if v.Auth != nil {
		out.Auth = v.Auth.Type
		if v.Auth.Use != "" {
			out.Auth = "named " + v.Auth.Use
		}
	}
}

// shownHeaders lists the headers that are on, with their values, but a credential's value is (redacted).
func shownHeaders(list []model.KeyValue) map[string]string {
	out := map[string]string{}
	for _, h := range list {
		if h.Disabled {
			continue
		}
		if len(out) == getMaxHeaders {
			out["…"] = fmt.Sprintf("+%d more: flowi_get detail=full", len(list)-getMaxHeaders)
			break
		}
		out[h.Key] = exploreClipText(showValue(h.Key, h.Value), getMaxLine)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// outlineBody says what a body is. The field names of a JSON body are shown, never its values.
func outlineBody(b model.Body) *bodyOutline {
	switch {
	case b.Empty():
		return nil
	case b.JSON != "":
		o := &bodyOutline{Kind: "json", Bytes: len(b.JSON)}
		var v any
		if json.Unmarshal([]byte(b.JSON), &v) != nil {
			o.Note = "has templates where a value goes, so it is not plain JSON until sent"
			return o
		}
		if obj, ok := v.(map[string]any); ok {
			o.Keys = slices.Sorted(maps.Keys(obj))
			o.Keys = capKeys(o.Keys)
		} else {
			o.Note = "not an object"
		}
		return o
	case b.GraphQL != nil:
		return &bodyOutline{Kind: "graphql", Bytes: len(b.GraphQL.Query), Note: strings.TrimSpace("operation " + b.GraphQL.Operation)}
	case len(b.Form) > 0:
		o := &bodyOutline{Kind: "form"}
		for _, kv := range b.Form {
			o.Keys = append(o.Keys, kv.Key)
		}
		o.Keys = capKeys(o.Keys)
		return o
	case len(b.Multipart) > 0:
		o := &bodyOutline{Kind: "multipart"}
		for _, f := range b.Multipart {
			o.Keys = append(o.Keys, f.Key)
		}
		o.Keys = capKeys(o.Keys)
		return o
	case b.File != "":
		return &bodyOutline{Kind: "file", File: b.File}
	}
	return &bodyOutline{Kind: "text", Bytes: len(b.Text)}
}

func capKeys(keys []string) []string {
	if len(keys) > getMaxKeys {
		return append(keys[:getMaxKeys:getMaxKeys], fmt.Sprintf("+%d more", len(keys)-getMaxKeys))
	}
	return keys
}

func exploreExtractNames(v model.RequestVersion) []string {
	var out []string
	for _, e := range v.Extract {
		out = append(out, e.Name)
	}
	return out
}

// hookAndCheckNames lists the hooks by phase and the checks of a version, by name: what a person sees listed beside the
// request, without the code in them. A check is an assert line, the expected status, or an assert step in a hook.
func hookAndCheckNames(r model.Request, v model.RequestVersion) (hooks map[string][]string, checks []string) {
	hooks = map[string][]string{}
	for phase, steps := range map[string][]model.HookStep{
		"pre":     append(slices.Clone(r.Hooks.Pre), v.Hooks.Pre...),
		"post":    append(slices.Clone(r.Hooks.Post), v.Hooks.Post...),
		"message": append(slices.Clone(r.Hooks.Message), v.Hooks.Message...),
	} {
		for _, st := range steps {
			if st.Flow != nil {
				hooks[phase] = append(hooks[phase], "flow "+refName(*st.Flow))
				continue
			}
			for n := range model.Walk(st.Inline) {
				hooks[phase] = append(hooks[phase], n.ID+" ("+string(n.Type)+")")
				if n.Type == "assert" {
					checks = append(checks, "hook "+n.ID)
				}
			}
		}
	}
	if len(hooks) == 0 {
		hooks = nil
	}
	if v.Expect != "" {
		checks = append([]string{"expect " + v.Expect}, checks...)
	}
	for _, line := range v.Assert {
		checks = append(checks, exploreClipText(line, getMaxLine))
	}
	return hooks, checks
}

func refName(r model.Ref) string {
	if r.Path != "" {
		return r.Path
	}
	return string(r.ID)
}

// exploreFiles lists the files a request reads (a body file, a multipart file, a proto, a data file) and writes (what a
// save step of its hooks keeps), as paths inside the collection or workspace; nothing outside is named.
func exploreFiles(r model.Request, v model.RequestVersion) (reads, writes []string) {
	add := func(list *[]string, p string) {
		if p != "" && !slices.Contains(*list, p) {
			*list = append(*list, p)
		}
	}
	add(&reads, v.Body.File)
	for _, f := range v.Body.Multipart {
		add(&reads, multipartFile(f.Value))
	}
	if v.GRPC != nil {
		for _, p := range v.GRPC.Proto {
			add(&reads, p)
		}
		add(&reads, v.GRPC.Body.File)
	}
	if v.File != nil {
		add(&reads, v.File.Path)
	}
	for _, steps := range [][]model.HookStep{r.Hooks.Pre, r.Hooks.Post, r.Hooks.Message, v.Hooks.Pre, v.Hooks.Post, v.Hooks.Message} {
		for _, st := range steps {
			for n := range model.Walk(st.Inline) {
				if n.Type == "save" {
					add(&writes, savedFile(n))
				}
			}
		}
	}
	return reads, writes
}

// multipartFile is the file a multipart part sends, "" when the part is a plain value.
func multipartFile(v any) string {
	switch x := v.(type) {
	case []model.Field:
		for _, f := range x {
			if f.Key == "file" {
				s, _ := f.Value.(string)
				return s
			}
		}
	case map[string]any:
		s, _ := x["file"].(string)
		return s
	}
	return ""
}

// savedFile names what a save step keeps: saved/<key>, under the workspace's data folder.
func savedFile(n model.Node) string {
	for _, p := range n.Params {
		if p.Key == "key" {
			if key, ok := p.Value.(string); ok && key != "" {
				return "saved/" + key
			}
		}
	}
	return ""
}

// requestUsedBy lists the flows of this collection that run the request, and the hooks that do.
func (m *mcpTools) requestUsedBy(c model.Collection, r model.Request) []string {
	t := RequestTarget{Collection: c.Manifest.ID, Request: r.ID}
	return usedBy(c, m.w.Analysis().Callers([]RequestTarget{t})[t])
}

func usedBy(c model.Collection, callers []analysis.Caller) []string {
	var out []string
	for _, cl := range callers {
		if cl.CollectionID != c.Manifest.ID {
			continue
		}
		switch {
		case cl.Flow != "":
			out = append(out, "flow "+cl.Flow+" step "+cl.Node)
		case cl.Hook != "":
			out = append(out, cl.Hook)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) > getMaxUsedBy {
		out = append(out[:getMaxUsedBy], fmt.Sprintf("+%d more", len(out)-getMaxUsedBy))
	}
	return out
}

// getNext suggests what to call after reading something, only with tools that are on.
func (m *mcpTools) getNext(kind, path string) []string {
	var next []string
	add := func(tool, hint string) {
		if m.has(tool) {
			next = append(next, tool+" "+hint)
		}
	}
	if kind == exploreRequest {
		add("flowi_send", `{"request":"`+path+`"}`)
		add("flowi_impact", `{"request":"`+path+`"} before changing it`)
	} else {
		add("flowi_run_flow", `{"flow":"`+path+`"}`)
	}
	add("flowi_history", `{"ref":"`+path+`"} for recent runs`)
	return next
}

// kindRequestDefinition and kindFlowDefinition say which file a full definition is read from.
const (
	kindRequestDefinition = "request"
	kindFlowDefinition    = "flow"
)

// fullDefinition returns what the file of a request or flow says, as JSON, with credential values hidden. Over the
// budget it is kept under a handle with its outline, as every large result is.
func (m *mcpTools) fullDefinition(label, kind, path string, encode func() ([]byte, error), version string, onlyVersion bool) (mcp.Result, error) {
	data, err := encode()
	if err != nil {
		return mcp.Result{}, fmt.Errorf("encoding %s: %w", label, err)
	}
	doc, err := yamldoc.Decode(data)
	if err != nil {
		return mcp.Result{}, fmt.Errorf("reading %s: %w", label, err)
	}
	def, _ := redactDefinition(doc).(map[string]any)
	if versions, ok := def["versions"].(map[string]any); ok && onlyVersion {
		def["versions"] = map[string]any{version: versions[version]}
	}
	out := map[string]any{"kind": kind, "path": path, "definition": def}
	return m.result("definition of "+label, out)
}

// flowOut is the summary of a flow.
type flowOut struct {
	Kind        string   `json:"kind"`
	Path        string   `json:"path"`
	Name        string   `json:"name,omitempty"`
	ID          string   `json:"id"`
	Description string   `json:"description,omitempty"`
	Prefer      string   `json:"prefer_version,omitempty"`
	Inputs      []string `json:"inputs,omitempty"`
	Outputs     []string `json:"outputs,omitempty"`
	Steps       []string `json:"steps"`
	StepCount   int      `json:"step_count"`
	StepsMore   int      `json:"steps_omitted,omitempty"`
	Requests    []string `json:"requests,omitempty"`
	Subflows    []string `json:"subflows,omitempty"`
	Reads       []string `json:"reads,omitempty"`
	Writes      []string `json:"writes,omitempty"`
	UsedBy      []string `json:"used_by,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Status      string   `json:"status,omitempty"`
	Next        []string `json:"next,omitempty"`
}

func (m *mcpTools) getFlow(c model.Collection, f model.Flow, a getArgs) (mcp.Result, error) {
	if a.Detail == "full" {
		return m.fullDefinition("flow "+f.Path, kindFlowDefinition, f.Path, func() ([]byte, error) { return m.w.store.EncodeFlowBody(f) }, "", false)
	}
	out := flowOut{Kind: exploreFlow, Path: f.Path, Name: shownName(f.Name, f.Path), ID: string(f.ID), Description: exploreClipText(f.Description, getMaxDescribe),
		Prefer: f.PreferVersion, Tags: c.FlowTags(f), Status: c.FlowStatus(f).Name, Steps: []string{}}
	for _, in := range f.Inputs {
		out.Inputs = append(out.Inputs, strings.TrimSuffix(in.Name+":"+in.Type, ":"))
	}
	for _, o := range f.Outputs {
		out.Outputs = append(out.Outputs, o.Name)
	}
	for _, n := range f.Nodes {
		if len(out.Steps) == getMaxSteps {
			out.StepsMore = len(f.Nodes) - getMaxSteps
			break
		}
		out.Steps = append(out.Steps, m.stepLine(c, n))
	}
	m.collectFlowUse(c, f, &out)
	t := FlowTarget{Collection: c.Manifest.ID, Flow: f.ID}
	out.UsedBy = usedBy(c, m.w.Analysis().FlowCallers([]FlowTarget{t})[t])
	out.Next = m.getNext(exploreFlow, f.Path)
	return m.result("flow "+f.Path, out)
}

// stepLine is one top-level step as "id (type) target": what it is and what it runs.
func (m *mcpTools) stepLine(c model.Collection, n model.Node) string {
	line := n.ID + " (" + string(n.Type) + ")"
	switch {
	case n.Request != nil:
		line += " " + requestPathFor(c, n.Request.Request)
		if n.Request.Version != "" {
			line += " v" + n.Request.Version
		}
	case n.Subflow != nil:
		line += " " + flowPathFor(c, n.Subflow.Flow)
	}
	if n.Skipped {
		line += " [skipped]"
	}
	return line
}

// requestPathFor is the path of the request a step names: by its id when the collection has it, else the hint it keeps.
func requestPathFor(c model.Collection, r model.Ref) string {
	for _, x := range c.Requests {
		if x.ID == r.ID {
			return x.Path
		}
	}
	return refName(r)
}

func flowPathFor(c model.Collection, r model.Ref) string {
	for _, x := range c.Flows {
		if x.ID == r.ID {
			return x.Path
		}
	}
	return refName(r)
}

// collectFlowUse lists, across all steps at any depth, the requests and subflows the flow runs, and the files they read
// and those its save steps write.
func (m *mcpTools) collectFlowUse(c model.Collection, f model.Flow, out *flowOut) {
	for n := range model.Walk(f.Nodes) {
		switch {
		case n.Request != nil && n.Request.Request.Collection == "":
			p := requestPathFor(c, n.Request.Request)
			out.Requests = appendOnce(out.Requests, p)
			for _, r := range c.Requests {
				if r.Path == p {
					reads, _ := exploreFiles(r, exploreVersion(r))
					for _, rd := range reads {
						out.Reads = appendOnce(out.Reads, rd)
					}
				}
			}
		case n.Subflow != nil:
			out.Subflows = appendOnce(out.Subflows, flowPathFor(c, n.Subflow.Flow))
		case n.Type == "save":
			if p := savedFile(n); p != "" {
				out.Writes = appendOnce(out.Writes, p)
			}
		}
	}
	sort.Strings(out.Requests)
	sort.Strings(out.Subflows)
}

func appendOnce(list []string, s string) []string {
	if s == "" || slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}
