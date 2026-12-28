// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/importers/har"
	"github.com/githugt/flowi/lib/model"
)

// KeepOptions say what Keep makes of the session.
type KeepOptions struct {
	// Folder is the folder of the collection's requests the recording goes into ("recorded", "api/recorded").
	Folder string
	// Keys are the requests to keep. Nil keeps all of them.
	Keys []string
	// Examples pins an example for each status an endpoint answered with a JSON body.
	Examples bool
	// Flow, when it is not empty, is the name of a flow that replays the session's calls in order.
	Flow string
	// BaseURL, when it is not empty ("{{env.base_url}}"), replaces the upstream's address in the URL of each request.
	BaseURL string
	// Taken are the paths the collection's requests already have: a request that is kept as its own never takes one.
	Taken []string
}

// Plan is what Keep makes of a session: the new requests, their examples and the flow (a Result), and what is done to
// requests that already are: replaced, given another version, given a scenario.
type Plan struct {
	importers.Result
	Changes []importers.Change
}

// Keep is Plan without the changes: the requests, examples and flow of what is kept as new.
func (s *Session) Keep(o KeepOptions) (importers.Result, diag.List) {
	p, diags := s.Plan(o)
	return p.Result, diags
}

// role is what a kept request turns into.
type role struct {
	req    Request
	action string // "" for a request of its own; else a change, or ActionExample
	base   string // the path of the request it is a change of, when that is the collection's
	baseOf string // the key of the recorded request it is a change of, when that is a request of this keep
}

// Plan makes what the person chose into requests, examples, a flow and changes, through the HAR importer: the same
// grouping, ids as {{id}}, credentials as placeholders and body redaction as importing a HAR file. Nothing is written;
// the caller applies it.
func (s *Session) Plan(o KeepOptions) (Plan, diag.List) {
	s.mu.Lock()
	reqs := s.requests()
	placed := s.place()
	byKey := map[string][]*Call{}
	var order []*Call
	for _, c := range s.calls {
		if pl, ok := placed[c]; ok {
			byKey[pl.key] = append(byKey[pl.key], c)
			order = append(order, c)
		}
	}
	edits := make(map[string]Edit, len(s.edits))
	for k, e := range s.edits {
		edits[k] = e
	}
	upstream := s.opts.Upstream
	s.mu.Unlock()

	wanted := func(key string) bool { return o.Keys == nil || slices.Contains(o.Keys, key) }
	roles := s.rolesOf(reqs, wanted)
	folder := cleanFolder(o.Folder)
	used := map[string]bool{}
	for _, p := range o.Taken {
		used[p] = true
	}
	pathOf := map[string]string{}   // request key → the path it is written at
	endpoint := map[string]string{} // endpoint key → the path of its first request, for the flow
	var plan Plan
	var diags diag.List
	run := func(r Request, calls []*Call, examples bool, path func(method, host, tpl string) string) (importers.Result, bool) {
		doc, err := harOf(calls)
		if err != nil {
			diags = append(diags, diag.New(diag.CodeImportInvalid, diag.Location{}, map[string]string{"detail": err.Error()}))
			return importers.Result{}, false
		}
		res, d := har.ImportWith(doc, flowStem(o.Flow)+".har", har.Options{
			ExamplesPerStatus: examples,
			Path:              path,
			Customize: func(req *model.Request, _, _, _ string) {
				req.Name = r.Name
				req.Status = edits[r.Key].Status
				if o.BaseURL != "" && upstream != nil {
					for i := range req.Versions {
						req.Versions[i].URL = baseURLOf(req.Versions[i].URL, upstream, o.BaseURL)
					}
				}
			},
		})
		diags = append(diags, d...)
		return res, true
	}
	uniquePath := func(r Request) func(method, host, tpl string) string {
		return func(method, _, tpl string) string {
			sub := edits[r.Key].Folder
			if sub == "" {
				sub = defaultFolder(tpl)
			}
			p := joinPath(folder, sub, importers.FileName(strings.ToLower(method)+"-"+slugOf(tpl)))
			for n, free := 2, p; used[free]; n++ {
				free = p + "-" + strconv.Itoa(n)
				if !used[free] {
					p = free
					break
				}
			}
			used[p] = true
			return p
		}
	}

	// What is kept as a request of its own, in the order the requests came.
	for _, ro := range roles {
		if ro.action != "" {
			continue
		}
		res, ok := run(ro.req, byKey[ro.req.Key], o.Examples, uniquePath(ro.req))
		if !ok || len(res.Requests) == 0 {
			continue
		}
		plan.Requests = append(plan.Requests, res.Requests...)
		plan.Examples = append(plan.Examples, res.Examples...)
		plan.Items = append(plan.Items, res.Items...)
		pathOf[ro.req.Key] = res.Requests[0].Path
		ep := strings.SplitN(ro.req.Key, "#", 2)[0]
		if _, seen := endpoint[ep]; !seen {
			endpoint[ep] = res.Requests[0].Path
		}
	}

	// What is kept as a change to a request.
	for _, ro := range roles {
		if ro.action == "" {
			continue
		}
		base := ro.base
		if ro.baseOf != "" {
			base = pathOf[ro.baseOf]
		}
		if base == "" {
			continue // its base was not kept as a request
		}
		res, ok := run(ro.req, byKey[ro.req.Key], true, func(string, string, string) string { return "member" })
		if !ok || len(res.Requests) == 0 {
			continue
		}
		version := res.Requests[0].Versions[0]
		for _, ex := range res.Examples {
			ex.RequestPath = base
			if !slices.ContainsFunc(plan.Examples, func(x importers.Example) bool { return x.RequestPath == base && x.Name == ex.Name }) {
				plan.Examples = append(plan.Examples, ex)
			}
		}
		if ro.action != ActionExample {
			plan.Changes = append(plan.Changes, importers.Change{Source: importers.SourceRecording, Action: ro.action, Base: base, Name: ro.req.Name, Title: titleOf(ro.req.Why), Version: version})
		}
	}

	if o.Flow == "" {
		return plan, diags
	}
	var flowCalls []*Call
	for _, c := range order {
		if p, ok := endpoint[placed[c].endpoint]; ok && placed[c].variation == 0 && p != "" {
			flowCalls = append(flowCalls, c)
		}
	}
	doc, err := harOf(flowCalls)
	if err != nil {
		return plan, append(diags, diag.New(diag.CodeImportInvalid, diag.Location{}, map[string]string{"detail": err.Error()}))
	}
	res, d := har.ImportWith(doc, flowStem(o.Flow)+".har", har.Options{
		Path: func(method, host, tpl string) string {
			ep := har.Endpoint{Method: method, Host: host, Path: tpl}
			return endpoint[ep.Key()]
		},
	})
	diags = append(diags, d...)
	for i := range res.Flows {
		res.Flows[i].Name = o.Flow
		res.Flows[i].Path = joinPath(folder, importers.FileName(o.Flow))
	}
	plan.Flows = res.Flows
	return plan, diags
}

// rolesOf says what each kept request turns into. A request that is not the base of a set takes the action it has; one
// whose base is not kept becomes a request of its own, since there is nothing to change.
func (s *Session) rolesOf(reqs []Request, wanted func(key string) bool) []role {
	kept := map[string]bool{}
	for _, r := range reqs {
		if wanted(r.Key) && (r.Set == "" || r.Base || r.Action != ActionLeave) {
			kept[r.Key] = true
		}
	}
	baseOfSet := map[string]string{}
	for _, r := range reqs {
		if r.Base {
			baseOfSet[r.Set] = r.Key
		}
	}
	var out []role
	for _, r := range reqs {
		if !wanted(r.Key) {
			continue
		}
		if r.Set == "" || r.Base {
			out = append(out, role{req: r})
			continue
		}
		ro := role{req: r, action: r.Action}
		switch r.Action {
		case ActionLeave:
			continue
		case ActionSeparate, "":
			ro.action = ""
		default:
			switch {
			case r.Saved != nil:
				ro.base = r.Saved.Path
			case kept[baseOfSet[r.Set]]:
				ro.baseOf = baseOfSet[r.Set]
			default:
				ro.action = ""
			}
		}
		out = append(out, ro)
	}
	return out
}

// titleOf names a version or a scenario from what differs ("priority: normal → vip" is "priority vip").
func titleOf(why string) string {
	first, _, _ := strings.Cut(why, ";")
	name, rest, ok := strings.Cut(first, ":")
	if !ok {
		return ""
	}
	_, after, _ := strings.Cut(rest, "→")
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "?") + " " + strings.TrimSpace(after))
}

func flowStem(flow string) string {
	if flow == "" {
		return "recording"
	}
	return flow
}

func joinPath(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "/")
}

func slugOf(tpl string) string {
	plain := strings.NewReplacer("{{", "", "}}", "").Replace(tpl)
	return strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, plain), "-")
}

// baseURLOf replaces the upstream's address at the start of a request URL.
func baseURLOf(raw string, upstream *url.URL, base string) string {
	prefix := upstream.Scheme + "://" + upstream.Host + strings.TrimSuffix(upstream.Path, "/")
	if rest, ok := strings.CutPrefix(raw, prefix); ok {
		return base + rest
	}
	return raw
}

// harDoc is the part of a HAR file the importer reads.
type harDoc struct {
	Log struct {
		Entries []harEntry `json:"entries"`
	} `json:"log"`
}

type harEntry struct {
	Resource string `json:"_resourceType"`
	Started  string `json:"startedDateTime"`
	Request  struct {
		Method      string    `json:"method"`
		URL         string    `json:"url"`
		Headers     []harPair `json:"headers"`
		QueryString []harPair `json:"queryString"`
		PostData    *struct {
			MimeType string `json:"mimeType"`
			Text     string `json:"text"`
		} `json:"postData,omitempty"`
	} `json:"request"`
	Response struct {
		Status  int       `json:"status"`
		Headers []harPair `json:"headers"`
		Content struct {
			MimeType string `json:"mimeType"`
			Text     string `json:"text"`
			Encoding string `json:"encoding,omitempty"`
		} `json:"content"`
	} `json:"response"`
}

type harPair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// harOf writes the calls as a HAR document for the importer. Every entry says it is an API call (xhr), so the importer
// does not take an HTML answer for a page; the person already chose what is kept.
func harOf(calls []*Call) ([]byte, error) {
	var d harDoc
	d.Log.Entries = []harEntry{}
	for _, c := range calls {
		var e harEntry
		e.Resource = "xhr"
		e.Started = c.At.UTC().Format(time.RFC3339Nano)
		e.Request.Method, e.Request.URL = c.Method, c.URL
		e.Request.Headers = pairs(c.ReqHeader)
		e.Request.QueryString = queryPairs(c.Query)
		if len(c.ReqBody) > 0 {
			e.Request.PostData = &struct {
				MimeType string `json:"mimeType"`
				Text     string `json:"text"`
			}{MimeType: c.ReqHeader.Get("Content-Type"), Text: string(c.ReqBody)}
		}
		e.Response.Status = c.Status
		e.Response.Headers = pairs(c.ResHeader)
		e.Response.Content.MimeType = c.ResHeader.Get("Content-Type")
		if utf8.Valid(c.ResBody) {
			e.Response.Content.Text = string(c.ResBody)
		} else {
			e.Response.Content.Text, e.Response.Content.Encoding = base64.StdEncoding.EncodeToString(c.ResBody), "base64"
		}
		d.Log.Entries = append(d.Log.Entries, e)
	}
	return json.Marshal(d)
}

func pairs(h map[string][]string) []harPair {
	out := []harPair{}
	for name, values := range h {
		for _, v := range values {
			out = append(out, harPair{Name: name, Value: v})
		}
	}
	slices.SortFunc(out, func(a, b harPair) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// queryPairs reads a raw query in the order it was written.
func queryPairs(raw string) []harPair {
	out := []harPair{}
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		name, value, _ := strings.Cut(part, "=")
		n, err1 := url.QueryUnescape(name)
		v, err2 := url.QueryUnescape(value)
		if err1 != nil || err2 != nil {
			n, v = name, value
		}
		out = append(out, harPair{Name: n, Value: v})
	}
	return out
}

// WriteHAR writes every call with an answer as a HAR file, in order, ignored ones too: the session as it happened.
// Credentials are replaced already. version is Flowi's, written as the creator.
func (s *Session) WriteHAR(w io.Writer, version string) error {
	s.mu.Lock()
	var records []engine.Record
	for _, c := range s.calls {
		if c.Status == 0 || c.state == StateUnsupported && len(c.ResBody) == 0 && c.ResHeader == nil {
			continue
		}
		records = append(records, recordOf(c))
	}
	s.mu.Unlock()
	return engine.WriteHAR(w, records, version)
}

func recordOf(c *Call) engine.Record {
	rec := engine.Record{
		At: c.At, Status: c.Status, Proto: c.Proto, Timings: engine.Timings{Total: c.Took},
		Request: engine.SentRequest{Method: c.Method, URL: c.URL, Header: engineHeaders(c.ReqHeader)},
		Header:  engineHeaders(c.ResHeader), Body: bodyOf(c.ResBody, c.ResHeader.Get("Content-Type")),
	}
	if len(c.ReqBody) > 0 {
		b := bodyOf(c.ReqBody, c.ReqHeader.Get("Content-Type"))
		rec.Request.Body = &b
	}
	return rec
}

func engineHeaders(h map[string][]string) []engine.Header {
	var out []engine.Header
	for name, values := range h {
		for _, v := range values {
			out = append(out, engine.Header{Name: name, Value: v})
		}
	}
	slices.SortFunc(out, func(a, b engine.Header) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func bodyOf(body []byte, contentType string) engine.Body {
	b := engine.Body{Size: int64(len(body)), ContentType: contentType}
	switch {
	case len(body) == 0:
	case strings.Contains(strings.ToLower(contentType), "json") && json.Valid(body):
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var v any
		if dec.Decode(&v) == nil {
			b.JSON = v
		} else {
			b.Text = string(body)
		}
	case utf8.Valid(body):
		b.Text = string(body)
	default:
		b.Base64 = base64.StdEncoding.EncodeToString(body)
	}
	return b
}

// SecretsOf lists the secrets the requests of a result read ({{secret.x_api_key}}), in the order they first appear.
func SecretsOf(res importers.Result) []string { return secretNames(res.Requests, nil) }

// SecretNames lists the secrets the plan's requests and changes read.
func (p Plan) SecretNames() []string { return secretNames(p.Requests, p.Changes) }

func secretNames(requests []model.Request, changes []importers.Change) []string {
	var names []string
	add := func(text string) {
		for _, m := range secretRef.FindAllStringSubmatch(text, -1) {
			if !slices.Contains(names, m[1]) {
				names = append(names, m[1])
			}
		}
	}
	each := func(v model.RequestVersion) {
		add(v.URL)
		for _, kv := range slices.Concat(v.Headers, v.Query) {
			add(kv.Value)
		}
	}
	for _, r := range requests {
		for _, v := range r.Versions {
			each(v)
		}
	}
	for _, c := range changes {
		each(c.Version)
	}
	return names
}

var secretRef = regexp.MustCompile(`\{\{secret\.([a-z0-9_]+)\}\}`)

// SecretValues are the credentials named, as the last call that carried each sent it, by the name of the secret. Calls only
// held them in memory; they are for storing in an environment's vault, never for a file.
func (s *Session) SecretValues(want []string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for _, c := range slices.Backward(s.calls) {
		for _, name := range want {
			if v, ok := c.secretVals[name]; ok && out[name] == "" {
				out[name] = v
			}
		}
	}
	return out
}
