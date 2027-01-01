// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/importers/har"
)

// Where a name came from, for the review to say.
const (
	NameFromYou         = "you"
	NameFromDescription = "description" // the API description of the collection
	NameFromRule        = "rule"        // guessed from the method and the path
	NameFromPath        = "path"        // nothing better than the method and the path
)

// Edit is what the person changed about a request. Zero fields change nothing.
type Edit struct {
	Name   string `json:"name,omitempty"`
	Prefix string `json:"prefix,omitempty"` // put before the name, the person's or the generated one
	Folder string `json:"folder,omitempty"` // a folder path under the recording's folder: orders, orders/admin
	Status string `json:"status,omitempty"` // the development status the request gets
	// Action is what is done with a request that is another look at an endpoint (see the Action constants); blank
	// leaves the proposal.
	Action string `json:"action,omitempty"`
}

// Patch changes some of an Edit: a nil field is left as it is, an empty one clears it.
type Patch struct {
	Name   *string
	Prefix *string
	Folder *string
	Status *string
	Action *string
}

// Request is what the calls of one endpoint make, as the review lists it.
type Request struct {
	Key      string `json:"key"` // method, host and path with ids as {{id}}: what the calls are grouped by
	Method   string `json:"method"`
	Host     string `json:"host"`
	Path     string `json:"path"`
	Name     string `json:"name"`
	NameFrom string `json:"nameFrom"`
	Folder   string `json:"folder"`
	Status   string `json:"status,omitempty"`
	Calls    []int  `json:"calls"`
	Statuses []int  `json:"statuses"`
	Examples []int  `json:"examples"` // the statuses that have a JSON answer, which examples would be pinned for
	Secrets  int    `json:"secrets"`  // how many secrets its calls carried
	Known    bool   `json:"known"`    // the collection already has a request for this endpoint

	// Set is what requests that are one endpoint have in common: the method and the path with every variable as "*", on
	// any host. It is blank for a request that is alone, with nothing like it saved.
	Set string `json:"set,omitempty"`
	// Variation is 0 for the request the calls of an endpoint make, and 1, 2… for another look at it: calls to the same
	// endpoint that send something else. Of is the key of the request it is another look at.
	Variation int    `json:"variation,omitempty"`
	Of        string `json:"of,omitempty"`
	// Saved is the request the collection has for the endpoint, when it does. Base says this request is the one the
	// others of its set are measured against; when the collection has one, it is the base and no recorded request is.
	Saved *SavedRef `json:"saved,omitempty"`
	Base  bool      `json:"base,omitempty"`
	// Action is what happens to a request that is not the base: the person's choice, or the proposal. Proposed is the
	// proposal and Why says it in words ("priority: normal → vip").
	Action   string `json:"action,omitempty"`
	Proposed string `json:"proposed,omitempty"`
	Why      string `json:"why,omitempty"`
}

// SavedRef is a request the collection already has for an endpoint, with what a recording is compared with.
type SavedRef struct {
	Path  string            `json:"path"` // the request's path in the collection: orders/get-orders-id
	Name  string            `json:"name"`
	Label string            `json:"label"`           // the version the recording is measured against: its default one
	Body  string            `json:"body,omitempty"`  // that version's JSON body
	Query map[string]string `json:"query,omitempty"` // and its query
}

// maxVariations is how many other looks at one endpoint are told apart; calls past it are counted with the first.
const maxVariations = 5

// placement says which request a call belongs to.
type placement struct {
	key       string // the request's key; a variation has the endpoint's key and "#2", "#3"…
	endpoint  string // the endpoint's key
	variation int
}

// place says, for every call that is kept, which request it makes: the endpoint's own, or another look at it when the
// call sends something the endpoint's earlier calls did not (apart from ids and times, which differ every time).
func (s *Session) place() map[*Call]placement {
	out := map[*Call]placement{}
	shapes := map[string][]string{}
	for _, c := range s.calls {
		if st, _ := s.stateOf(c); st != StateKept {
			continue
		}
		key, ok := endpointKey(c)
		if !ok {
			continue
		}
		fp := shapeOfCall(c).fingerprint()
		list := shapes[key]
		i := slices.Index(list, fp)
		if i < 0 && len(list) < maxVariations {
			list = append(list, fp)
			shapes[key] = list
			i = len(list) - 1
		}
		i = max(i, 0)
		k := key
		if i > 0 {
			k = key + "#" + strconv.Itoa(i+1)
		}
		out[c] = placement{key: k, endpoint: key, variation: i}
	}
	return out
}

// setOf is the key of the set an endpoint belongs to.
func setOf(method, path string) string {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	for i, s := range segs {
		if strings.Contains(s, "{{") {
			segs[i] = "*"
		}
	}
	return strings.ToUpper(method) + " /" + strings.Join(segs, "/")
}

// SetBase makes the request with this key the base of its set: the one the others are measured against. It has no effect
// on a set the collection has a request for: that one stays the base.
func (s *Session) SetBase(key string) {
	s.mu.Lock()
	for _, r := range s.requests() {
		if r.Key == key && r.Set != "" {
			s.bases[r.Set] = key
		}
	}
	s.mu.Unlock()
	s.changed()
}

func endpointKey(c *Call) (string, bool) {
	ep, ok := har.EndpointOf(c.Method, c.URL)
	if !ok {
		return "", false
	}
	return ep.Key(), true
}

// Update changes what the person set on the requests with these keys.
func (s *Session) Update(keys []string, p Patch) {
	s.mu.Lock()
	for _, key := range keys {
		e := s.edits[key]
		if p.Name != nil {
			e.Name = strings.TrimSpace(*p.Name)
		}
		if p.Prefix != nil {
			e.Prefix = *p.Prefix
		}
		if p.Folder != nil {
			e.Folder = cleanFolder(*p.Folder)
		}
		if p.Status != nil {
			e.Status = strings.TrimSpace(*p.Status)
		}
		if p.Action != nil && ValidAction(*p.Action) {
			e.Action = *p.Action
		}
		if e == (Edit{}) {
			delete(s.edits, key)
		} else {
			s.edits[key] = e
		}
	}
	s.mu.Unlock()
	s.changed()
}

// Remove takes the requests out of the review: their calls, and later calls to the same endpoints, go under Ignored
// with the reason "removed by you".
func (s *Session) Remove(keys ...string) {
	s.mu.Lock()
	for _, key := range keys {
		s.removed[key] = true
	}
	s.mu.Unlock()
	s.changed()
}

// Restore brings removed requests back.
func (s *Session) Restore(keys ...string) {
	s.mu.Lock()
	for _, key := range keys {
		delete(s.removed, key)
	}
	s.mu.Unlock()
	s.changed()
}

// cleanFolder makes a relative folder path of plain segments, or "" when nothing is left.
func cleanFolder(f string) string {
	var segs []string
	for _, seg := range strings.Split(strings.ReplaceAll(f, "\\", "/"), "/") {
		if seg = importers.FileName(strings.TrimSpace(seg)); seg != "" {
			segs = append(segs, seg)
		}
	}
	return strings.Join(segs, "/")
}

// Requests are the requests the kept calls make, in the order their first call came.
func (s *Session) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests()
}

// requests is Requests with s.mu held.
func (s *Session) requests() []Request {
	var out []Request
	byKey := map[string]int{}
	secrets := map[string]map[string]bool{}
	first := map[string]*Call{}
	placed := s.place()
	for _, c := range s.calls {
		pl, ok := placed[c]
		if !ok {
			continue
		}
		ep, _ := har.EndpointOf(c.Method, c.URL)
		i, seen := byKey[pl.key]
		if !seen {
			i = len(out)
			byKey[pl.key] = i
			out = append(out, s.newRequest(ep, pl))
			secrets[pl.key] = map[string]bool{}
			first[pl.key] = c
		}
		r := &out[i]
		r.Calls = append(r.Calls, c.Seq)
		if c.Status > 0 && !slices.Contains(r.Statuses, c.Status) {
			r.Statuses = append(r.Statuses, c.Status)
		}
		if isJSONAnswer(c) && !slices.Contains(r.Examples, c.Status) {
			r.Examples = append(r.Examples, c.Status)
		}
		for _, name := range c.Secrets {
			secrets[pl.key][name] = true
		}
	}
	for i := range out {
		slices.Sort(out[i].Statuses)
		slices.Sort(out[i].Examples)
		out[i].Secrets = len(secrets[out[i].Key])
	}
	s.markSets(out, first)
	return out
}

// markSets finds the requests that are one endpoint (on any host, with a variation of one counting too, and the request
// the collection has) and says which is the base and what happens to the others.
func (s *Session) markSets(out []Request, first map[string]*Call) {
	sets := map[string][]int{}
	var order []string
	for i := range out {
		k := setOf(out[i].Method, out[i].Path)
		if _, ok := sets[k]; !ok {
			order = append(order, k)
		}
		sets[k] = append(sets[k], i)
	}
	for _, k := range order {
		idxs := sets[k]
		var saved *SavedRef
		if s.opts.Saved != nil {
			for _, i := range idxs {
				if ref, ok := s.opts.Saved(out[i].Method, out[i].Host, out[i].Path); ok {
					saved = &ref
					break
				}
			}
		}
		if len(idxs) < 2 && saved == nil {
			continue
		}
		base := -1
		if saved == nil {
			want := s.bases[k]
			for _, i := range idxs {
				if out[i].Key == want {
					base = i
				}
			}
			if base < 0 {
				base = idxs[0]
				for _, i := range idxs {
					if out[i].Variation == 0 {
						base = i
						break
					}
				}
			}
		}
		var baseShape shape
		switch {
		case saved != nil:
			baseShape = shapeOfSaved(*saved)
		default:
			baseShape = shapeOfCall(first[out[base].Key])
		}
		for _, i := range idxs {
			r := &out[i]
			r.Set, r.Saved, r.Base = k, saved, i == base
			if r.Variation > 0 {
				r.Of = strings.SplitN(r.Key, "#", 2)[0]
			}
			if r.Base {
				continue
			}
			r.Proposed, r.Why = Proposal(baseShape, shapeOfCall(first[r.Key]))
			switch {
			case r.Variation > 0:
				// Another look at an endpoint is usually data (a different name, a different amount), not a variant:
				// it is offered and not taken.
				r.Proposed = ActionLeave
			case r.Proposed == ActionExample && len(r.Examples) == 0:
				r.Proposed, r.Why = ActionLeave, "sends what the base sends, and has no JSON answer to keep"
			}
			r.Action = r.Proposed
			if a := s.edits[r.Key].Action; a != "" {
				r.Action = a
			}
		}
	}
}

func (s *Session) newRequest(ep har.Endpoint, pl placement) Request {
	edit := s.edits[pl.key]
	name, from := s.autoName(ep)
	if edit.Name != "" {
		name, from = edit.Name, NameFromYou
	}
	r := Request{
		Key: pl.key, Variation: pl.variation, Method: ep.Method, Host: ep.Host, Path: ep.Path,
		Name: edit.Prefix + name, NameFrom: from, Folder: edit.Folder, Status: edit.Status,
	}
	if r.Folder == "" {
		r.Folder = defaultFolder(ep.Path)
	}
	if s.opts.Known != nil {
		r.Known = s.opts.Known(ep.Method, ep.Host, ep.Path)
	}
	return r
}

// autoName is the name a request gets when the person has not given one.
func (s *Session) autoName(ep har.Endpoint) (string, string) {
	if s.opts.Describe != nil {
		if name, ok := s.opts.Describe(ep.Method, ep.Host, ep.Path); ok && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name), NameFromDescription
		}
	}
	return NameFor(ep.Method, ep.Path)
}

func isJSONAnswer(c *Call) bool {
	if len(c.ResBody) == 0 || !strings.Contains(strings.ToLower(c.ResHeader.Get("Content-Type")), "json") {
		return false
	}
	return json.Valid(c.ResBody)
}

// Ignored is a group of ignored calls with one reason for one endpoint.
type Ignored struct {
	Reason string `json:"reason"`
	Rule   string `json:"rule,omitempty"` // the id of the rule, when a rule did it
	Method string `json:"method"`
	Path   string `json:"path"`
	Key    string `json:"key,omitempty"` // the request key, for a removed request
	Calls  []int  `json:"calls"`
	Status []int  `json:"statuses"`
	Can    bool   `json:"canAdd"` // false for a call that cannot be recorded
}

// Ignored lists the calls that were left out, grouped by reason and endpoint.
func (s *Session) Ignored() []Ignored {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Ignored
	at := map[string]int{}
	for _, c := range s.calls {
		st, reason := s.stateOf(c)
		if st == StateKept {
			continue
		}
		method, p, key := c.Method, c.Path, ""
		if ep, ok := har.EndpointOf(c.Method, c.URL); ok {
			p, key = ep.Path, ep.Key()
		}
		group := reason + "\x00" + method + " " + p
		i, seen := at[group]
		if !seen {
			i = len(out)
			at[group] = i
			ig := Ignored{Reason: reason, Method: method, Path: p, Can: st == StateIgnored}
			if reason == RemovedReason {
				ig.Key = key
			}
			for _, r := range s.rules {
				if st == StateIgnored && r.Label() == reason {
					ig.Rule = r.ID
					break
				}
			}
			out = append(out, ig)
		}
		out[i].Calls = append(out[i].Calls, c.Seq)
		if c.Status > 0 && !slices.Contains(out[i].Status, c.Status) {
			out[i].Status = append(out[i].Status, c.Status)
		}
	}
	for i := range out {
		slices.Sort(out[i].Status)
	}
	return out
}

// Counts is what the bar and the headings say.
type Counts struct {
	Calls       int `json:"calls"`       // every call held
	Requests    int `json:"requests"`    // what the kept calls make
	Known       int `json:"known"`       // of those, the ones the collection has
	Ignored     int `json:"ignored"`     // calls left out, not counting the ones that cannot be recorded
	Unsupported int `json:"unsupported"` // calls Flowi cannot record
	Failed      int `json:"failed"`
	Secrets     int `json:"secrets"`
	Dropped     int `json:"dropped"`
}

// Counts totals the session.
func (s *Session) Counts() Counts {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := Counts{Calls: len(s.calls), Dropped: s.dropped}
	secrets := map[string]bool{}
	for _, c := range s.calls {
		switch st, _ := s.stateOf(c); st {
		case StateIgnored:
			n.Ignored++
		case StateUnsupported:
			n.Unsupported++
		case StateFailed:
			n.Failed++
		default:
			for _, name := range c.Secrets {
				secrets[name] = true
			}
		}
	}
	for _, r := range s.requests() {
		if r.Variation > 0 {
			continue
		}
		n.Requests++
		if r.Known {
			n.Known++
		}
	}
	n.Secrets = len(secrets)
	return n
}

// CallInfo is a call as the list shows it.
type CallInfo struct {
	Seq     int           `json:"seq"`
	At      time.Time     `json:"at"`
	Took    time.Duration `json:"took"`
	Method  string        `json:"method"`
	Path    string        `json:"path"` // with ids as {{id}}
	Query   string        `json:"query,omitempty"`
	Status  int           `json:"status"`
	State   State         `json:"state"`
	Reason  string        `json:"reason,omitempty"`
	Request string        `json:"request,omitempty"` // the key of the request it makes, when it makes one
	Secrets int           `json:"secrets"`
}

// Calls lists the held calls, oldest first.
func (s *Session) Calls() []CallInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CallInfo, 0, len(s.calls))
	for _, c := range s.calls {
		st, reason := s.stateOf(c)
		info := CallInfo{Seq: c.Seq, At: c.At, Took: c.Took, Method: c.Method, Path: c.Path, Query: c.Query, Status: c.Status, State: st, Reason: reason, Secrets: len(c.Secrets)}
		if ep, ok := har.EndpointOf(c.Method, c.URL); ok {
			info.Path = ep.Path
			if st == StateKept {
				info.Request = ep.Key()
			}
		}
		out = append(out, info)
	}
	return out
}

// Header is one header of a held call.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Detail is one held call in full, as the inspector shows it. Credentials are replaced already.
type Detail struct {
	CallInfo
	URL        string   `json:"url"`
	ReqHeaders []Header `json:"reqHeaders"`
	ReqBody    string   `json:"reqBody"`
	ResHeaders []Header `json:"resHeaders"`
	ResBody    string   `json:"resBody"`
	Truncated  bool     `json:"truncated"`
}

// detailLimit is the most of a body the inspector gets.
const detailLimit = 64 << 10

// Call is one held call in full.
func (s *Session) Call(seq int) (Detail, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := sort.Search(len(s.calls), func(i int) bool { return s.calls[i].Seq >= seq })
	if i >= len(s.calls) || s.calls[i].Seq != seq {
		return Detail{}, false
	}
	c := s.calls[i]
	st, reason := s.stateOf(c)
	d := Detail{
		CallInfo: CallInfo{Seq: c.Seq, At: c.At, Took: c.Took, Method: c.Method, Path: c.Path, Query: c.Query, Status: c.Status, State: st, Reason: reason, Secrets: len(c.Secrets)},
		URL:      c.URL, ReqHeaders: headersOf(c.ReqHeader), ResHeaders: headersOf(c.ResHeader),
	}
	var cut1, cut2 bool
	d.ReqBody, cut1 = textOf(c.ReqBody)
	d.ResBody, cut2 = textOf(c.ResBody)
	d.Truncated = cut1 || cut2
	return d, true
}

func headersOf(h map[string][]string) []Header {
	var out []Header
	for name, values := range h {
		for _, v := range values {
			out = append(out, Header{Name: name, Value: v})
		}
	}
	slices.SortFunc(out, func(a, b Header) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func textOf(b []byte) (string, bool) {
	if len(b) > detailLimit {
		return string(b[:detailLimit]), true
	}
	return string(b), false
}

// SecretNames are the credentials the held calls carried, by the name of their {{secret.name}} placeholder, most of
// them headers. A body whose credential-looking values were replaced is not one: it has no placeholder.
func (s *Session) SecretNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, c := range s.calls {
		if st, _ := s.stateOf(c); st != StateKept {
			continue
		}
		for _, name := range c.Secrets {
			if name != "body" && !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}
