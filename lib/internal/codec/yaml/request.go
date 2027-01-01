// SPDX-License-Identifier: Apache-2.0

package yamlcodec

import (
	"cmp"
	"slices"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/version"
)

// DecodeRequest reads a *.req.yaml file. path is the request's path relative
// to requests/ without the suffix, e.g. "auth/login".
func (c *Codec) DecodeRequest(file, path string, data []byte) (model.Request, diag.List) {
	r := model.Request{Path: path, File: file}
	d, root, ok := c.parse(file, data)
	if !ok {
		return r, d.diags
	}
	m, ok := d.mapping(root, "$", "request")
	if !ok {
		return r, d.diags
	}
	r.Meta = m.meta()
	r.Tags = m.stringList("tags")
	r.Status = m.str("status")
	r.Operation = m.str("operation")
	r.Default = m.versionLabel("default")
	r.Versions = c.versions(d, m)
	r.Edit = c.editVersion(d, m)
	r.EditBase = m.versionLabel("edit_base")
	r.EditOverlay = model.PathSafe(m.str("edit_overlay"))
	r.Hooks = m.hooks()
	m.closeStrict()
	return r, d.diags
}

// versions reads the versions mapping in file order. Labels come from the
// raw key text, are validated, and must not compare equal ("1" vs "1.0").
func (c *Codec) versions(d *decoder, m *mapping) []model.RequestVersion {
	e, present := m.take("versions")
	vm, ok := d.mapping(e.value, "$.versions", "versions")
	if !present || !ok || len(vm.entries) == 0 {
		if ok {
			d.add(diag.CodeVersionNone, "$.versions", m.startNode(), nil)
		}
		return nil
	}
	var parsed []version.Label
	var labels []string
	out := make([]model.RequestVersion, 0, len(vm.entries))
	for _, ve := range vm.entries {
		label, err := version.Parse(ve.key)
		if err != nil {
			d.add(diag.CodeVersionInvalid, ve.path, ve.keyNode, map[string]string{"label": ve.key})
		} else if i := slices.IndexFunc(parsed, func(p version.Label) bool { return p.Compare(label) == 0 }); i >= 0 {
			d.add(diag.CodeVersionDuplicate, ve.path, ve.keyNode, map[string]string{"label": ve.key, "other": labels[i]})
		} else {
			parsed, labels = append(parsed, label), append(labels, ve.key)
		}
		vmap, ok := d.mapping(ve.value, ve.path, ve.key)
		if !ok {
			continue
		}
		out = append(out, c.requestVersion(d, vmap, model.PathSafe(ve.key)))
	}
	return out
}

// editVersion reads the dirty edit: a version mapping without a label.
func (c *Codec) editVersion(d *decoder, m *mapping) *model.RequestVersion {
	em, ok := m.child("edit")
	if !ok {
		return nil
	}
	v := c.requestVersion(d, em, "")
	return &v
}

func (c *Codec) requestVersion(d *decoder, m *mapping, label string) model.RequestVersion {
	v := model.RequestVersion{
		Label:      label,
		Name:       m.str("name"),
		Method:     m.str("method"),
		URL:        m.str("url"),
		Connection: m.str("connection"),
		Query:      m.keyValues("query"),
		Headers:    m.keyValues("headers"),
		Body:       m.body(),
		Extract:    m.extractions(),
		Assert:     m.strings("assert"),
		Expect:     m.lenient("expect"),
		Trace:      m.traceChecks(),
		Outcomes:   m.outcomes(),
		Docs:       m.str("docs"), Variables: m.keyValues("variables"),
	}
	m.describe(&v)
	m.switchedOff(&v)
	v.Auth = m.auth()
	v.Async = m.async()
	v.GRPC = m.grpc()
	v.Dataset = m.dataset()
	v.File = m.dataFile()
	v.Settings = c.settingsChild(d, m, settings.LayerRequest)
	v.Hooks = m.hooks()
	m.closeStrict()
	return v
}

// auth reads the auth: block of a version, nil when there is none: the named
// authentication it uses, or its type and then its parameters in file order.
func (m *mapping) auth() *model.Auth {
	am, ok := m.child("auth")
	if !ok {
		return nil
	}
	a := &model.Auth{Use: am.str("use"), Type: am.str("type")}
	for _, e := range am.rest() {
		am.used[e.key] = true
		a.Params = append(a.Params, model.KeyValue{Key: e.key, Value: am.d.scalarString(e.value, e.path, e.key, true)})
	}
	am.closeStrict()
	return a
}

// async reads the async: block of a version, nil when there is none.
func (m *mapping) async() *model.Async {
	am, ok := m.child("async")
	if !ok {
		return nil
	}
	a := &model.Async{
		Protocol: am.str("protocol"), Server: am.str("server"), Channel: am.str("channel"),
		Binding: am.keyValues("binding"),
	}
	if sm, ok := am.child("send"); ok {
		a.Send = &model.AsyncSend{Body: sm.body(), Headers: sm.keyValues("headers")}
		sm.closeStrict()
	}
	if rm, ok := am.child("receive"); ok {
		a.Receive = decodeReceive(rm)
		rm.closeStrict()
	}
	am.closeStrict()
	return a
}

// grpc reads the grpc: block of a version, nil when there is none.
func (m *mapping) grpc() *model.GRPC {
	gm, ok := m.child("grpc")
	if !ok {
		return nil
	}
	g := &model.GRPC{Server: gm.str("server"), Method: gm.str("method"), Body: gm.body(), Proto: gm.strings("proto"), Import: gm.strings("import"), Web: gm.boolean("web")}
	if rm, ok := gm.child("receive"); ok {
		g.Receive = decodeReceive(rm)
		rm.closeStrict()
	}
	gm.closeStrict()
	return g
}

// dataset reads the dataset: block of a version, nil when there is none. Params are text whatever they are written
// as: `- 42` means the text "42", which the store reads back as a number where the column is one.
func (m *mapping) dataset() *model.Dataset {
	dm, ok := m.child("dataset")
	if !ok {
		return nil
	}
	d := &model.Dataset{Driver: dm.str("driver"), Server: dm.str("server"), Query: dm.str("query"), Limit: int(dm.integer("limit")), Writes: dm.boolean("writes")}
	if e, ok := dm.take("params"); ok {
		d.Params = dm.d.lenientStrings(e)
	}
	dm.closeStrict()
	return d
}

// dataFile reads the file: block of a version, nil when there is none.
func (m *mapping) dataFile() *model.DataFile {
	fm, ok := m.child("file")
	if !ok {
		return nil
	}
	f := &model.DataFile{Format: fm.str("format"), Path: fm.str("path"), Query: fm.str("query"), Limit: int(fm.integer("limit")), Writes: fm.boolean("writes")}
	if e, ok := fm.take("params"); ok {
		f.Params = fm.d.lenientStrings(e)
	}
	fm.closeStrict()
	return f
}

// lenientStrings reads a list of scalars as text, numbers and booleans as written.
func (d *decoder) lenientStrings(e entry) []string {
	items, ok := d.sequence(e.value, e.path, e.key)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		out = append(out, d.scalarString(item, indexPath(e.path, i), e.key, true))
	}
	return out
}

// body reads exactly one of json, text, file, form, multipart or graphql.
func (m *mapping) body() model.Body {
	bm, ok := m.child("body")
	if !ok {
		return model.Body{}
	}
	b := model.Body{JSON: bm.str("json"), Text: bm.str("text"), File: bm.str("file"), Form: bm.keyValues("form")}
	if e, ok := bm.take("multipart"); ok {
		b.Multipart = m.d.multipartParts(e)
	}
	b.GraphQL = bm.graphQL()
	bm.closeStrict()
	if countBodyKinds(b) > 1 {
		m.d.typeError(bm.path, bm.startNode(), "body", "one body kind")
	}
	return b
}

// multipartParts reads the parts of a multipart body: a mapping of names to
// values, or, when a name repeats (several files sent as "files"), a list of
// one-entry mappings in order.
func (d *decoder) multipartParts(e entry) []model.Field {
	if e.value.Type() != ast.SequenceType {
		mp, ok := d.mapping(e.value, e.path, "multipart")
		if !ok {
			return nil
		}
		return d.rawFields(mp)
	}
	items, ok := d.sequence(e.value, e.path, "multipart")
	if !ok {
		return nil
	}
	var out []model.Field
	for i, item := range items {
		pm, ok := d.mapping(item, indexPath(e.path, i), "multipart")
		if !ok {
			continue
		}
		if len(pm.entries) != 1 {
			d.typeError(indexPath(e.path, i), item, "multipart", "a part with one name")
			continue
		}
		out = append(out, d.rawFields(pm)...)
	}
	return out
}

// graphQL reads the graphql: block of a body, nil when there is none. An empty block is still a GraphQL body.
func (m *mapping) graphQL() *model.GraphQL {
	gm, ok := m.child("graphql")
	if !ok {
		return nil
	}
	g := &model.GraphQL{Query: gm.str("query"), Variables: gm.str("variables"), Operation: gm.str("operation"), ConnectionParams: gm.str("connection_params")}
	if rm, ok := gm.child("receive"); ok {
		g.Receive = decodeReceive(rm)
		rm.closeStrict()
	}
	gm.closeStrict()
	return g
}

func countBodyKinds(b model.Body) int {
	kinds := []bool{b.JSON != "", b.Text != "", b.File != "", len(b.Form) > 0, len(b.Multipart) > 0, b.GraphQL != nil}
	n := 0
	for _, set := range kinds {
		if set {
			n++
		}
	}
	return n
}

// outcomes reads the outcomes: list of a version, nil when there is none (success and failure then).
func (m *mapping) outcomes() []model.Outcome {
	e, ok := m.take("outcomes")
	if !ok {
		return nil
	}
	items, ok := m.d.sequence(e.value, e.path, "outcomes")
	if !ok || items == nil {
		return nil
	}
	out := make([]model.Outcome, 0, len(items))
	for i, item := range items {
		om, ok := m.d.mapping(item, indexPath(e.path, i), "outcomes")
		if !ok {
			continue
		}
		out = append(out, model.Outcome{Name: om.str("name"), When: om.str("when"), Disabled: om.boolean("disabled"), Color: om.str("color"), Description: om.str("description")})
		om.closeStrict()
	}
	return out
}

func encodeOutcomes(os []model.Outcome) []any {
	var out []any
	for _, x := range os {
		var o omap
		o.put("name", x.Name)
		o.put("when", x.When)
		o.put("disabled", x.Disabled)
		o.put("color", x.Color)
		o.put("description", x.Description)
		out = append(out, o.items)
	}
	return out
}

func (m *mapping) extractions() []model.Extraction {
	em, ok := m.child("extract")
	if !ok {
		return nil
	}
	out := make([]model.Extraction, 0, len(em.entries))
	for _, e := range em.entries {
		xm, ok := m.d.mapping(e.value, e.path, e.key)
		if !ok {
			continue
		}
		out = append(out, model.Extraction{
			Name: e.key, From: xm.str("from"), Path: xm.str("path"),
			Header: xm.str("header"), Cookie: xm.str("cookie"), Regex: xm.str("regex"), Keep: xm.str("keep"),
		})
		xm.closeStrict()
	}
	return out
}

// EncodeRequest writes a request in canonical form, versions sorted by
// version order (invalid labels last, in text order).
func (c *Codec) EncodeRequest(r model.Request) ([]byte, error) {
	var o omap
	putMeta(&o, r.Meta)
	o.put("tags", r.Tags)
	o.put("status", r.Status)
	o.put("operation", r.Operation)
	o.put("default", r.Default)
	var versions yaml.MapSlice
	for _, v := range sortedVersions(r.Versions) {
		versions = append(versions, yaml.MapItem{Key: v.Label, Value: c.encodeVersion(v)})
	}
	o.put("versions", versions)
	// The working copy (r.Edit) is not written: it is kept apart from the tracked file (EncodeEdit), so a commit of
	// the collection never carries a half-typed edit.
	o.put("hooks", encodeHooks(r.Hooks))
	return marshal(o.items)
}

// EncodeEdit is the content of the file that holds a request's working copy: its edit, the version it started from
// and the overlay it was made with. Nil when the request has no edit.
func (c *Codec) EncodeEdit(r model.Request) ([]byte, error) {
	if r.Edit == nil {
		return nil, nil
	}
	var o omap
	o.put("edit", c.encodeVersion(*r.Edit))
	o.put("edit_base", r.EditBase)
	o.put("edit_overlay", r.EditOverlay)
	return marshal(o.items)
}

// DecodeEdit reads what EncodeEdit wrote: the edit, the label of the version it started from and the overlay.
func (c *Codec) DecodeEdit(file string, data []byte) (*model.RequestVersion, string, string, diag.List) {
	d, root, ok := c.parse(file, data)
	if !ok {
		return nil, "", "", d.diags
	}
	m, ok := d.mapping(root, "$", "edit")
	if !ok {
		return nil, "", "", d.diags
	}
	v := c.editVersion(d, m)
	base, overlay := m.versionLabel("edit_base"), m.str("edit_overlay")
	m.closeStrict()
	return v, base, overlay, d.diags
}

func sortedVersions(vs []model.RequestVersion) []model.RequestVersion {
	out := slices.Clone(vs)
	slices.SortStableFunc(out, func(a, b model.RequestVersion) int {
		la, errA := version.Parse(a.Label)
		lb, errB := version.Parse(b.Label)
		switch {
		case errA == nil && errB == nil:
			return la.Compare(lb)
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		}
		return cmp.Compare(a.Label, b.Label)
	})
	return out
}

func (c *Codec) encodeVersion(v model.RequestVersion) yaml.MapSlice {
	var o omap
	o.put("name", v.Name)
	o.put("method", v.Method)
	o.put("url", v.URL)
	o.put("connection", v.Connection)
	if v.Async != nil {
		o.putAlways("async", encodeAsync(v.Async))
	}
	o.put("query", keyValues(v.Query))
	o.put("headers", keyValues(v.Headers))
	if v.Auth != nil {
		o.putAlways("auth", encodeAuth(*v.Auth))
	}
	if v.GRPC != nil {
		o.putAlways("grpc", encodeGRPC(v.GRPC))
	}
	if v.File != nil {
		o.putAlways("file", encodeDataFile(v.File))
	}
	if v.Dataset != nil {
		o.putAlways("dataset", encodeDataset(v.Dataset))
	}
	o.put("body", encodeBody(v.Body))
	o.put("extract", encodeExtractions(v.Extract))
	o.put("assert", stringsToYAML(v.Assert))
	o.put("expect", v.Expect)
	o.put("trace", encodeTraceChecks(v.Trace))
	o.put("outcomes", encodeOutcomes(v.Outcomes))
	o.put("variables", keyValues(v.Variables))
	o.put("docs", v.Docs)
	o.put("notes", encodeNotes(v))
	o.put("disabled", encodeDisabled(v))
	o.put("settings", c.encodeSettings(v.Settings))
	o.put("hooks", encodeHooks(v.Hooks))
	// A version with nothing set is still a version: keep it as {}.
	if o.items == nil {
		return yaml.MapSlice{}
	}
	return o.items
}

func encodeBody(b model.Body) yaml.MapSlice {
	var o omap
	o.put("json", b.JSON)
	o.put("text", b.Text)
	o.put("file", b.File)
	o.put("form", keyValues(b.Form))
	o.put("multipart", multipartToYAML(b.Multipart))
	if g := b.GraphQL; g != nil {
		var gm omap
		gm.put("query", g.Query)
		gm.put("variables", g.Variables)
		gm.put("operation", g.Operation)
		gm.put("connection_params", g.ConnectionParams)
		if g.Receive != nil {
			var r omap
			if g.Receive.Count != 0 {
				r.put("count", countYAML(g.Receive.Count))
			}
			if g.Receive.Timeout != 0 {
				r.put("timeout", g.Receive.Timeout.String())
			}
			r.put("no_timeout", g.Receive.NoTimeout)
			r.put("match", g.Receive.Match)
			gm.putAlways("receive", presentMap(r.items))
		}
		o.putAlways("graphql", gm.items)
	}
	return o.items
}

func encodeExtractions(xs []model.Extraction) yaml.MapSlice {
	var out yaml.MapSlice
	for _, x := range xs {
		var o omap
		o.put("from", x.From)
		o.put("path", x.Path)
		o.put("header", x.Header)
		o.put("cookie", x.Cookie)
		o.put("regex", x.Regex)
		o.put("keep", x.Keep)
		out = append(out, yaml.MapItem{Key: x.Name, Value: o.items})
	}
	return out
}

// describe reads the notes: the descriptions of query parameters, headers
// and variables, kept apart so those mappings stay plain name: value pairs.
func (m *mapping) describe(v *model.RequestVersion) {
	nm, ok := m.child("notes")
	if !ok {
		return
	}
	for key, list := range map[string][]model.KeyValue{"query": v.Query, "headers": v.Headers, "variables": v.Variables} {
		described := nm.keyValues(key)
		for i := range list {
			for _, n := range described {
				if n.Key == list[i].Key {
					list[i].Description = n.Value
					break // names can repeat in a list; the first one takes the note
				}
			}
		}
	}
	nm.closeStrict()
}

// switchedOff reads "disabled": the names of the query parameters and headers that stay in the file but are not sent.
// A name that matches no row is ignored.
func (m *mapping) switchedOff(v *model.RequestVersion) {
	om, ok := m.child("disabled")
	if !ok {
		return
	}
	for key, list := range map[string][]model.KeyValue{"query": v.Query, "headers": v.Headers} {
		for _, name := range om.strings(key) {
			for i := range list {
				if list[i].Key == name {
					list[i].Disabled = true
				}
			}
		}
	}
	om.closeStrict()
}

// encodeDisabled is the disabled mapping of v, empty when every row is on.
func encodeDisabled(v model.RequestVersion) yaml.MapSlice {
	var o omap
	for _, g := range []struct {
		key  string
		list []model.KeyValue
	}{{"query", v.Query}, {"headers", v.Headers}} {
		var names []any
		for _, kv := range g.list {
			if kv.Disabled {
				names = append(names, kv.Key)
			}
		}
		o.put(g.key, names)
	}
	return o.items
}

// encodeNotes is the notes mapping of v, empty when nothing is described.
func encodeNotes(v model.RequestVersion) yaml.MapSlice {
	var o omap
	for _, g := range []struct {
		key  string
		list []model.KeyValue
	}{{"query", v.Query}, {"headers", v.Headers}, {"variables", v.Variables}} {
		var described []model.KeyValue
		for _, kv := range g.list {
			if kv.Description != "" {
				described = append(described, model.KeyValue{Key: kv.Key, Value: kv.Description})
			}
		}
		o.put(g.key, keyValues(described))
	}
	return o.items
}

// encodeAsync is the async mapping of a version, nil for an HTTP one.
func encodeAsync(a *model.Async) yaml.MapSlice {
	if a == nil {
		return nil
	}
	var o omap
	o.put("protocol", a.Protocol)
	o.put("server", a.Server)
	o.put("channel", a.Channel)
	if a.Send != nil {
		var s omap
		s.put("body", encodeBody(a.Send.Body))
		s.put("headers", keyValues(a.Send.Headers))
		o.putAlways("send", presentMap(s.items))
	}
	if a.Receive != nil {
		var r omap
		if a.Receive.Count != 0 {
			r.put("count", countYAML(a.Receive.Count))
		}
		if a.Receive.Timeout != 0 {
			r.put("timeout", a.Receive.Timeout.String())
		}
		r.put("no_timeout", a.Receive.NoTimeout)
		r.put("match", a.Receive.Match)
		o.putAlways("receive", presentMap(r.items))
	}
	o.put("binding", keyValues(a.Binding))
	return presentMap(o.items)
}

// decodeReceive reads a receive mapping (async, GraphQL subscription, gRPC).
func decodeReceive(m *mapping) *model.AsyncReceive {
	return &model.AsyncReceive{Count: m.receiveCount(), Timeout: m.duration("timeout"), NoTimeout: m.boolean("no_timeout"), Match: m.str("match")}
}

// encodeGRPC is the grpc mapping of a version.
func encodeGRPC(g *model.GRPC) yaml.MapSlice {
	var o omap
	o.put("server", g.Server)
	o.put("method", g.Method)
	o.put("body", encodeBody(g.Body))
	o.put("proto", stringsToYAML(g.Proto))
	o.put("import", stringsToYAML(g.Import))
	o.put("web", g.Web)
	if g.Receive != nil {
		var r omap
		if g.Receive.Count != 0 {
			r.put("count", countYAML(g.Receive.Count))
		}
		if g.Receive.Timeout != 0 {
			r.put("timeout", g.Receive.Timeout.String())
		}
		r.put("no_timeout", g.Receive.NoTimeout)
		r.put("match", g.Receive.Match)
		o.putAlways("receive", presentMap(r.items))
	}
	return presentMap(o.items)
}

// encodeDataset is the dataset mapping of a version.
func encodeDataset(d *model.Dataset) yaml.MapSlice {
	var o omap
	o.put("driver", d.Driver)
	o.put("server", d.Server)
	o.put("query", d.Query)
	o.put("params", stringsToYAML(d.Params))
	if d.Limit != 0 {
		o.put("limit", d.Limit)
	}
	if d.Writes {
		o.put("writes", true)
	}
	return presentMap(o.items)
}

// encodeDataFile is the file mapping of a version.
func encodeDataFile(f *model.DataFile) yaml.MapSlice {
	var o omap
	o.put("format", f.Format)
	o.put("path", f.Path)
	o.put("query", f.Query)
	o.put("params", stringsToYAML(f.Params))
	if f.Limit != 0 {
		o.put("limit", f.Limit)
	}
	if f.Writes {
		o.put("writes", true)
	}
	return presentMap(o.items)
}

// presentMap keeps an empty mapping as {} instead of dropping it: a send or
// receive with nothing set still means something.
func presentMap(items yaml.MapSlice) yaml.MapSlice {
	if items == nil {
		return yaml.MapSlice{}
	}
	return items
}

// encodeAuth writes the scheme first, then its parameters.
func encodeAuth(a model.Auth) yaml.MapSlice {
	if a.Use != "" {
		return yaml.MapSlice{{Key: "use", Value: a.Use}}
	}
	out := yaml.MapSlice{{Key: "type", Value: a.Type}}
	for _, kv := range a.Params {
		out = append(out, yaml.MapItem{Key: kv.Key, Value: kv.Value})
	}
	return out
}

// countYAML is how a receive's count is written: the number, or all for a receive that keeps every message.
func countYAML(n int) any {
	if n < 0 {
		return receiveAllWord
	}
	return n
}
