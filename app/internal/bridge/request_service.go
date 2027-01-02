// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/bugreport"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/respdiff"
	"github.com/githugt/flowi/lib/serve/replay"

	"github.com/githugt/flowi/app/internal/vm"
)

// ResponseView is what a request screen shows of its latest send.
type ResponseView struct {
	Rev   int    `json:"rev"` // changes whenever anything else here does
	Title string `json:"title"`
	At    string `json:"at"`
	Took  string `json:"took"` // how long the send took, "" when not measured
	Size  string `json:"size"` // the body's size, "" when unknown
	// Detail is how the response came: the protocol and compression for the strip, and the rows of the popover that opens
	// from the compression. Hops are the redirects it passed through, one line each.
	Detail   vm.ResponseDetail `json:"detail"`
	Hops     []string          `json:"hops"`
	Passed   bool              `json:"passed"`
	Status   string            `json:"status"` // the engine's status: passed, failed, error…
	Code     string            `json:"code"`   // what the Response tab shows after its name: the HTTP status, the gRPC code, or the engine's status
	Reason   string            `json:"reason"` // the HTTP status in words ("Not Found"); "" for another kind of code
	Origin   string            `json:"origin"` // where a response that was not sent just now came from; "" otherwise
	Sent     []PartView        `json:"sent"`
	Received []PartView        `json:"received"`
	Diags    []string          `json:"diags"`
	// Conformance is what the response check (validate_responses) said about this response, apart from Diags.
	Conformance  []vm.ConformanceFinding `json:"conformance"`
	CheckResults []CheckEvalView         `json:"checkResults"`       // what the send itself said about each check it ran, in order
	Checks       []string                `json:"checks"`             // the checks (assert lines) this response judged; ones added or edited since are untried
	Extracted    []ExtractedView         `json:"extracted"`          // what each extraction the send tried took from the response; ones added or renamed since are absent
	BodyJSON     any                     `json:"bodyJson,omitempty"` // the parsed JSON body, for the tree; absent for other bodies and large ones
	BodyXML      string                  `json:"bodyXml,omitempty"`  // the body text of an XML response (not HTML), for the tree and the multi-status list; absent otherwise and when large
	Phases       []PhaseView             `json:"phases"`
	Network      vm.NetworkView          `json:"network"` // what happened on the way (the Network tab)
	Messages     []MessageView           `json:"messages"`
	Table        *TableView              `json:"table,omitempty"`    // the rows of a dataset response
	BodyNote     string                  `json:"bodyNote,omitempty"` // why no body shows: it was large and went to a file
	// BodyKind says what the body is, for picking a viewer: none, json, xml, html, image, pdf, text or binary; ""
	// for a response with no single body (messages, gRPC, a query). ContentType is the type it came as.
	BodyKind    string `json:"bodyKind"`
	ContentType string `json:"contentType,omitempty"`
	BodyImage   string `json:"bodyImage,omitempty"` // a picture as a data address, when it is small enough to draw
	BodyHTML    string `json:"bodyHtml,omitempty"`  // a page's source, for the sandboxed preview, when it is small enough
	BodyHex     string `json:"bodyHex,omitempty"`   // the first bytes of a binary body as a hex dump
	// Diagnosis says in plain words why a failed send failed, with the evidence and what could fix it; absent when the
	// send passed or the failure is not one vm.Diagnose can explain (the window then shows the response as it is).
	Diagnosis *vm.Diagnosis `json:"diagnosis,omitempty"`
	// NoReply is set when the send failed and left nothing of an answer (see vm.NoReply): the window shows why it failed
	// and no result card, timings or body toolbar.
	NoReply bool `json:"noReply,omitempty"`
	// Older is set when the send after this response was refused or failed without a response of its own, so this one
	// is the previous response, kept on screen.
	Older bool `json:"older,omitempty"`
	// ShowsPrevious is set when the response under a failed send's banner is an older one that is really shown (Older, and
	// with something to see): the banner then speaks of "the previous response" and the response is dimmed.
	ShowsPrevious bool `json:"showsPrevious,omitempty"`
	// HeaderCount is how many header rows the response lists (the headers, and a gRPC call's trailers).
	HeaderCount int `json:"headerCount"`
}

// RequestView is an open request as its screen shows it.
type RequestView struct {
	Node         string               `json:"node"`
	Name         string               `json:"name"`
	Description  string               `json:"description"` // the request's own, a line about what it is for
	Path         string               `json:"path"`
	Kind         string               `json:"kind"`  // http, async, grpc or dataset
	Type         string               `json:"type"`  // the id of its type in Types: http, grpc, async:ws, db:postgres, file:csv
	Types        []TypeChoice         `json:"types"` // every type it can be switched to
	Verb         string               `json:"verb"`  // GET, POST …, or the protocol (MQTT, GRPC …): what the tab and pickers colour
	Versions     []string             `json:"versions"`
	VersionNames []string             `json:"versionNames"` // each version's title, "" when it has none; in the order of Versions
	Selected     string               `json:"selected"`
	Default      string               `json:"default"`
	Dirty        bool                 `json:"dirty"`
	Pasted       *PastedView          `json:"pasted,omitempty"` // values pasted with a command and not saved
	OnDisk       bool                 `json:"onDisk"`           // the file changed on disk
	NeedsDrop    bool                 `json:"needsDrop"`
	Error        string               `json:"error,omitempty"`
	Current      model.RequestVersion `json:"current"`
	FullURL      string               `json:"fullUrl"`    // the URL with its query rows, as typed in the URL bar
	PlusNote     string               `json:"plusNote"`   // how a + in a query value is sent; "" when there is none
	LinkedWith   string               `json:"linkedWith"` // the connection the address starts with, "" for none (see model.Connection)
	ReplayPath   string               `json:"replayPath"` // the path the replayer answers this request on (HTTP only)
	HookChain    []string             `json:"hookChain"`
	BodyKind     string               `json:"bodyKind"`   // none, text, form, file or graphql
	BodyFormat   string               `json:"bodyFormat"` // json, xml, yaml or raw
	Multipart    bool                 `json:"multipart"`
	Auth         AuthView             `json:"auth"`
	Sending      bool                 `json:"sending"`
	SendPhase    string               `json:"sendPhase"` // while sending: where the request is (dns, connect, tls, waiting, receiving); "" when not known
	SendError    string               `json:"sendError,omitempty"`
	Response     *ResponseView        `json:"response,omitempty"`
	ResponseKept int                  `json:"responseKept,omitempty"` // in an event: the rev of the response left out because it was sent before
	// BodyKept is "json" or "text" in the echo of an edit of the body's text: Current's body text is left out, because
	// the window sent it a moment ago and holds it. Every other view carries the body.
	BodyKept       string            `json:"bodyKept,omitempty"`
	Snippet        SnippetView       `json:"snippet"`
	Pipeline       []PipelineRowView `json:"pipeline"`
	Live           []MessageView     `json:"live"`           // messages received so far by a running request
	ShowingHistory bool              `json:"showingHistory"` // the response is an earlier exchange, not the latest send
	Exchanges      []ExchangeChoice  `json:"exchanges"`      // this request's sends of the session, newest first, for the response picker
	InScratch      bool              `json:"inScratch"`      // a try-out request in the Scratch draft: saving it asks where to keep it
	Async          *AsyncInfo        `json:"async,omitempty"`
	GRPC           *GRPCInfo         `json:"grpc,omitempty"`
	Dataset        *DatasetInfo      `json:"dataset,omitempty"`
	GraphQL        *vm.GraphQLInfo   `json:"graphql,omitempty"`    // for a GraphQL body: its operations, the one that runs and what is wrong
	Connection     *ConnectionView   `json:"connection,omitempty"` // for a message or database request: the Test connection button and its last result

	// Parts are the parts of a multipart form body, for its editor.
	Parts []MultipartPartView `json:"parts"`

	// JSONRPC is set when the JSON body is a JSON-RPC 2.0 call: the editor then offers its method and id.
	JSONRPC *JSONRPCView `json:"jsonrpc,omitempty"`

	FlowiOverlay      string             `json:"flowiOverlay"`      // the flowi overlay laid over the version ("" for none)
	FlowiOverlays     []FlowiOverlayView `json:"flowiOverlays"`     // those of the collection
	FlowiOverlayNotes []string           `json:"flowiOverlayNotes"` // what the chosen one does not fit or has drifted from
	FlowiOverlayMarks []FlowiOverlayMark `json:"flowiOverlayMarks"` // the header and query rows the chosen overlays set

	// What the editor and the response pane decide from this request, worked out in vm (requestrules.go).
	Sections      vm.EditorSections `json:"sections"`      // the sections it has: all, the ones drawn as tabs, the ones Simple names
	CheckContext  string            `json:"checkContext"`  // what a check or an extract on it can read
	CheckExample  string            `json:"checkExample"`  // the example the checks' help gives
	SimpleBody    string            `json:"simpleBody"`    // the choice Simple mode's body picker shows
	Hooks         vm.HookSummary    `json:"hooks"`         // how the hooks of the last send went
	ShowsMessages bool              `json:"showsMessages"` // the response pane has a Messages tab
}

// ExchangeChoice is one send of the request in the response picker.
type ExchangeChoice struct {
	ID      int    `json:"id"`
	Label   string `json:"label"`   // "14:02:11 · 200 · 340 ms · 1.2 KB"
	Version string `json:"version"` // the version of the request that was sent ("" when not known): a send of another one can be a baseline too
	Current bool   `json:"current"` // the one the pane shows
}

// maxExchangeChoices is how many sends the picker lists: the newest.
const maxExchangeChoices = 30

// exchangesOf lists the sends of t in the history, newest first, marking the one shown (o.shown, else the latest).
func exchangesOf(items []vm.Exchange, t flowi.RequestTarget, shown *vm.Exchange) []ExchangeChoice {
	out := []ExchangeChoice{}
	var sent []*engine.Record // the record behind each choice, nil for a send with none
	for _, ex := range items {
		if ex.Target != t {
			continue
		}
		label := ex.At.Local().Format(time.TimeOnly) + " · " + string(ex.Result.Status)
		if rec := ex.Result.Record; rec != nil {
			label = ex.At.Local().Format(time.TimeOnly) + " · " + codeOf(rec, string(ex.Result.Status))
			if took := vm.TookText(rec.Timings.Total); took != "" {
				label += " · " + took
			}
			if size := sizeOf(rec); size != "" {
				label += " · " + size
			}
		}
		sent = append(sent, ex.Result.Record)
		out = append(out, ExchangeChoice{ID: ex.ID, Label: label, Version: ex.Version, Current: (shown == nil && len(out) == 0) || (shown != nil && shown.ID == ex.ID)})
		if len(out) == maxExchangeChoices {
			break
		}
	}
	tellApart(out, sent)
	return out
}

// widestPath is how much of a sent path a choice of the history shows.
const widestPath = 40

// tellApart adds to each choice the environment and the address it was sent to, when the listed sends differ in them.
//
// Before: past sends were only a time, a status, a duration and a size, and two of them to different places looked alike.
func tellApart(out []ExchangeChoice, sent []*engine.Record) {
	envs, paths, hosts := make([]string, len(sent)), make([]string, len(sent)), make([]string, len(sent))
	for i, rec := range sent {
		if rec == nil {
			continue
		}
		envs[i] = rec.Env
		if u, err := url.Parse(rec.Request.URL); err == nil {
			paths[i], hosts[i] = u.RequestURI(), u.Host
		}
	}
	add := func(values []string) {
		for i, v := range values {
			if r := []rune(v); len(r) > widestPath {
				v = string(r[:widestPath]) + "…"
			}
			if v != "" {
				out[i].Label += " · " + v
			}
		}
	}
	if differ(envs, sent) {
		add(envs)
	}
	// A different host is only worth saying when the paths do not already tell the sends apart.
	switch {
	case differ(paths, sent):
		add(paths)
	case differ(hosts, sent):
		add(hosts)
	}
}

// differ says whether the sends that have a record do not all have the same value.
func differ(values []string, sent []*engine.Record) bool {
	first := -1
	for i, v := range values {
		switch {
		case sent[i] == nil:
		case first < 0:
			first = i
		case v != values[first]:
			return true
		}
	}
	return false
}

type openRequest struct {
	req    *vm.Request
	snip   *vm.Snippet
	format vm.ViewFormat
	shown  *vm.Exchange // an exchange of the history the user opened, instead of the latest send
	live   *vm.Live     // the connection kept open from the screen of a message request
	// askPasted is true while a send waits for an answer about pasted values that are not saved (request_pasted.go).
	askPasted bool
	askHooks  string // the hooks that send was to run
	// capture is the recording of that connection; made when the first call asks for it (request_capture.go).
	capture *vm.Capture

	echoBody  string           // "json" or "text" while the body text just typed is applied: its echo leaves the text out
	rendered  renderedResponse // the response last rendered
	published int              // the rev of the response last sent to the window
}

// RequestService is the set of requests open in the window.
type RequestService struct {
	responses int // how many responses were rendered: the next one's rev

	app  *App
	reqs map[string]*openRequest // by tree node id; used on the actor only
}

// Open opens the request of a tree node, or returns the one already open.
// Every change to it, and every send of it, publishes the "request" event.
func (s *RequestService) Open(node string) (RequestView, error) {
	var v RequestView
	var err error
	var read func() func()
	var coll model.ID
	s.app.actor.Do(func() { coll = s.toOpen(node) })
	pre := s.prefetch(coll) // reads the disk: not on the UI goroutine
	s.app.actor.Do(func() { read, err = s.openDoc(node, pre) })
	if err != nil {
		return v, err
	}
	// The saved response goes in the first view, read here, off the UI goroutine. Before: it followed in an event, which
	// a window that is still starting can miss, and the tab said "Not sent".
	show := func() {}
	if read != nil {
		show = read()
	}
	s.app.actor.Do(func() {
		show()
		v, err = s.open(node)
	})
	return v, err
}

// open is Open for a caller on the UI goroutine: a saved response follows in an event.
func (s *RequestService) open(node string) (RequestView, error) {
	read, err := s.openDoc(node, nil)
	if err != nil {
		return RequestView{}, err
	}
	if read != nil {
		vm.Run(s.app.worker, read, func(show func()) { show() })
	}
	return s.view(node, s.reqs[node]), nil
}

// docPrefetch is what a new request tab reads from the library before it is made: the "Leave secrets out" setting of
// its snippet and the overlays of its collection.
type docPrefetch struct {
	exclude  bool
	overlays []model.Overlay
}

// toOpen is the collection of node when its request is not open yet, else "". Called on the UI goroutine.
func (s *RequestService) toOpen(node string) model.ID {
	if _, ok := s.reqs[node]; ok {
		return ""
	}
	if n := s.app.workspace.Node(node); n.Kind == vm.NodeRequest {
		return n.Collection
	}
	return ""
}

// prefetch reads a docPrefetch for a request of coll; nil for "". It calls the library: not on the UI goroutine.
func (s *RequestService) prefetch(coll model.ID) *docPrefetch {
	if coll == "" {
		return nil
	}
	p := &docPrefetch{exclude: s.snippetExcludesSecrets()}
	if list, err := s.app.backend.Overlays(coll); err == nil {
		p.overlays = list
	}
	return p
}

// openDoc makes the open request of node, unless there is one. For a new one it returns how to read the saved
// response (see vm.Send.ReadSaved). pre is what Open read off the UI goroutine; a caller already on it passes nil, and
// the tab reads it through the worker. Before: openDoc read the settings and the overlays here, on the UI goroutine.
func (s *RequestService) openDoc(node string, pre *docPrefetch) (func() func(), error) {
	if _, ok := s.reqs[node]; ok {
		return nil, nil
	}
	n := s.app.workspace.Node(node)
	if n.Kind != vm.NodeRequest {
		return nil, fmt.Errorf("%q is not a request", node)
	}
	c, ok := s.app.workspace.Collection(n.Collection)
	if !ok {
		return nil, fmt.Errorf("collection of %q is not loaded", node)
	}
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == n.Request })
	if i < 0 {
		return nil, fmt.Errorf("request of %q not found", node)
	}
	req := vm.NewRequest(s.app.backend, s.app.worker, c, c.Requests[i])
	req.SetScheduler(s.app.scheduler)
	exclude := true // until the setting is read, secrets stay out of the snippet
	if pre != nil {
		exclude = pre.exclude
	}
	o := &openRequest{req: req, format: vm.ViewJSON, snip: vm.NewSnippet(s.app.backend, s.app.worker, s.app.workspace, req, exclude), live: vm.NewLive(s.app.backend, s.app.worker)}
	o.live.OnChange(func() { s.app.emit("live", liveViewOf(node, o.live)) })
	o.live.OnRecord(func(t flowi.RequestTarget, version string, rec *engine.Record, err error) {
		if err != nil {
			s.app.emit("notice", Notice{Level: "error", Text: "The messages of the connection could not be saved: " + vm.ErrorText(err)})
		}
		if rec != nil {
			s.app.send.AddRecord(t, version, rec)
		}
	})
	req.OnChange(func() {
		s.app.workspace.SetLabel(node, shownLabel(s.app.workspace, node, req))
		s.publish(node, o)
	})
	req.OnEdit(o.snip.RefreshSoon)
	o.snip.OnChange(func() { s.publish(node, o) })
	o.snip.Refresh()
	s.reqs[node] = o
	// The tab's first view lists the overlays: an event sent after it could be lost while the window is still starting.
	if pre != nil {
		req.SetOverlays(pre.overlays)
	} else {
		coll := c.Manifest.ID
		vm.Run(s.app.worker, func() *docPrefetch { return s.prefetch(coll) }, func(p *docPrefetch) {
			if s.reqs[node] != o {
				return // closed, or opened again, while it was read
			}
			req.SetOverlays(p.overlays)
			if p.exclude != exclude {
				o.snip.SetExclude(p.exclude) // publishes
				return
			}
			s.publish(node, o)
		})
	}
	return s.app.send.ReadSaved(req), nil
}

// Close forgets the open request of a tree node; unsaved edits stay in its
// autosaved working copy.
func (s *RequestService) Close(node string) {
	s.app.actor.Do(func() {
		if o, ok := s.reqs[node]; ok {
			o.live.Disconnect() // a connection kept open does not outlive the tab that shows it
			o.req.Abandon()
			o.snip.Close()
			delete(s.reqs, node)
		}
	})
}

// targetOf is what a call to the library about the open request node needs: its target and its selected version. It is
// read on the actor, and the library is then called off it. ok is false when the request is not open.
// Before: those calls (the cookies, the stored responses, the kept values, the schemas) ran inside the actor's function
// and the app logged "library call ... on the UI goroutine".
func (s *RequestService) targetOf(node string) (t flowi.RequestTarget, version string, ok bool) {
	s.with(node, func(o *openRequest) { t, version, ok = o.req.Target(), o.req.SelectedLabel(), true })
	return t, version, ok
}

func (s *RequestService) with(node string, f func(o *openRequest)) {
	s.app.actor.Do(func() {
		if o, ok := s.reqs[node]; ok {
			f(o)
		}
	})
}

// Edit replaces the selected version's content (its label stays). The
// request autosaves its working copy.
func (s *RequestService) Edit(node string, v model.RequestVersion) {
	s.with(node, func(o *openRequest) {
		o.req.Edit(func(cur *model.RequestVersion) {
			v.Label = cur.Label
			*cur = v
		})
	})
}

// SelectVersion shows another version.
func (s *RequestService) SelectVersion(node, label string) {
	s.with(node, func(o *openRequest) { o.req.SelectVersion(label) })
}

// SetDefault makes the selected version the default.
func (s *RequestService) SetDefault(node string) {
	s.with(node, func(o *openRequest) { o.req.SetDefault() })
}

// NewVersion adds a version copied from the selected one.
func (s *RequestService) NewVersion(node, label string) error {
	var err error
	s.with(node, func(o *openRequest) { err = o.req.NewVersionFromCurrent(label) })
	return err
}

// DeleteVersion removes the selected version from the request file. It reports
// true, deleting nothing, when the file has comments the rewrite would lose:
// ask, then call it again with dropComments.
func (s *RequestService) DeleteVersion(node string, dropComments bool) (needsConfirm bool, err error) {
	w := s.app.watch()
	done := make(chan error, 1)
	found := false
	s.with(node, func(o *openRequest) {
		found = true
		o.req.DeleteVersion(dropComments, func(err error) { done <- err })
	})
	if !found {
		return false, fmt.Errorf("%q is not open", node) // nothing will answer on done
	}
	err, werr := await(w, done) // the vm answers on the actor, after the save worker is done; this call is not on the actor
	if werr != nil {
		return false, werr
	}
	if vm.IsDropsComments(err) {
		return true, nil
	}
	return false, err
}

// Save writes the request to its file.
func (s *RequestService) Save(node string) {
	s.with(node, func(o *openRequest) { o.req.Save(false) })
}

// Revert reloads the request from disk, dropping edits.
func (s *RequestService) Revert(node string) { s.with(node, func(o *openRequest) { o.req.Revert() }) }

// DiscardEdit throws away the working copy of the selected version.
func (s *RequestService) DiscardEdit(node string) {
	s.with(node, func(o *openRequest) { o.req.DiscardEdit() })
}

// Send sends the request in the selected environment. hooks is all, none,
// skip-pre or skip-post.
func (s *RequestService) Send(node, hooks string) {
	s.with(node, func(o *openRequest) { s.sendAsking(node, o, hooks) })
}

// sendAsking sends, unless a pasted value still waits for an answer: then it asks. Call it on the actor.
func (s *RequestService) sendAsking(node string, o *openRequest, hooks string) {
	if len(s.app.pasted.Unasked(o.req.Current())) > 0 {
		o.askPasted, o.askHooks = true, hooks
		s.publish(node, o)
		return
	}
	s.send(o, hooks)
}

// send starts the request's send; call it on the actor.
func (s *RequestService) send(o *openRequest, hooks string) {
	o.shown = nil // Before: an earlier response opened from the history stayed on screen after a new send
	if hooks == "" {
		hooks = vm.HooksAll
	}
	s.app.send.Send(o.req, vm.SendOptions{Hooks: hooks})
}

// Cancel stops a send in progress.
func (s *RequestService) Cancel(node string) {
	s.with(node, func(o *openRequest) { s.app.send.CancelFor(o.req.Target()) })
}

// SetFormat chooses how response bodies are shown: json, text or raw.
func (s *RequestService) SetFormat(node, format string) {
	s.with(node, func(o *openRequest) {
		o.format = map[string]vm.ViewFormat{"json": vm.ViewJSON, "text": vm.ViewText, "raw": vm.ViewRaw}[format]
		s.publish(node, o)
	})
}

// view builds the RequestView; call it on the actor.
func (s *RequestService) view(node string, o *openRequest) RequestView {
	r := o.req
	d := r.Draft()
	t := r.Target()
	kind := "http"
	switch {
	case r.IsAsync():
		kind = "async"
	case r.IsGRPC():
		kind = "grpc"
	case r.IsDataset():
		kind = "dataset"
	}
	v := RequestView{
		Node: node, Name: d.Name, Description: d.Description, Path: d.Path, Kind: kind, Type: vm.TypeOf(r.Current()), Types: typeChoices(), Verb: vm.Verb(r.Current()), Versions: r.Labels(), VersionNames: versionNamesOf(d), Selected: r.SelectedLabel(), Default: d.Default,
		BodyKind: string(r.BodyKind()), BodyFormat: string(r.BodyFormat()), Multipart: r.Multipart(), Auth: authViewOf(r, s.app.workspace.NamedAuths()),
		Dirty: r.Dirty(), OnDisk: r.ChangedOnDisk(), NeedsDrop: r.NeedsDropConfirm(), Error: r.Err(), Current: emptyCollections(vm.WithOwnQuery(r.Current())), FullURL: vm.URLWithQuery(r.Current().URL, r.Current().Query), HookChain: nonNil(r.HookChain()), Pasted: s.pastedView(o),
		InScratch: s.app.workspace.InScratch(node), Snippet: snippetViewOf(o.snip), Pipeline: pipelineOf(r, s.app.send.TraceFor(t)), Live: liveOf(s.app.send.TraceFor(t)), Async: asyncInfoOf(r), GRPC: grpcInfoOf(r), Dataset: datasetInfoOf(r), GraphQL: r.GraphQLInfo(), Connection: connectionOf(r), Sending: s.app.send.RunningFor(t), SendPhase: s.app.send.TraceFor(t).Phase(), SendError: s.app.send.ErrFor(t),
	}
	v.LinkedWith = s.linkedConnection(o)
	if kind == "http" {
		v.PlusNote = vm.PlusNote(v.Current.Query)
	}
	if o.echoBody != "" {
		v.BodyKept, v.Current.Body.JSON, v.Current.Body.Text = o.echoBody, "", ""
	}
	v.FlowiOverlay, v.FlowiOverlays, v.FlowiOverlayNotes = r.OverlayName(), flowiOverlaysOf(r), nonNil(r.OverlayNotes())
	v.FlowiOverlayMarks = flowiOverlayMarksOf(r)
	v.Parts = multipartPartsOf(r)
	if call, ok := r.JSONRPC(); ok {
		v.JSONRPC = &JSONRPCView{Method: call.Method, ID: call.ID}
	}
	if kind == "http" {
		v.ReplayPath = replay.PathOf(r.Current().URL)
	}
	var last *vm.Exchange
	if ex, ok := s.app.send.LastFor(t); ok {
		last = &ex
	}
	v.Exchanges = exchangesOf(s.app.history.Items(), t, o.shown)
	hasPost := slices.ContainsFunc(v.Pipeline, func(p PipelineRowView) bool { return p.Kind == "section" && strings.EqualFold(p.Title, postHooksTitle) })
	v.Pipeline = append(v.Pipeline, builtInRows(schemasOn(r.Settings(), r.Current()), last, hasPost)...)
	s.decide(&v, r.Settings())
	switch ex, ok := s.app.send.LastFor(t); {
	case o.shown != nil:
		v.Response = s.responseFor(o, *o.shown, true, false)
		v.ShowingHistory = true
		v.SendError = vm.ProblemOf(*o.shown)
	case ok:
		// A send that produced no response of its own leaves an older one on screen.
		v.Response = s.responseFor(o, ex, false, s.app.send.RefusedFor(t))
		if !s.app.send.RefusedFor(t) && vm.OnlyJudged(ex.Result.Record, ex.Result.Diags) {
			v.SendError = ""
		}
	}
	return v
}

// ExtractedView is what one extraction took from the response a request got.
type ExtractedView struct {
	Name  string `json:"name"`
	Value string `json:"value"` // cut for a chip; "" when nothing matched
	Found bool   `json:"found"`
}

// maxTreeBody is the largest JSON body sent to the window as a tree: bigger ones are shown as text.
const maxTreeBody = 1 << 20

// isXMLType says whether a Content-Type is XML: text/xml, application/xml or a +xml type (WebDAV answers are
// application/xml). HTML is not: it is rarely well-formed and has no use for a tree.
func isXMLType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mediaType == "text/xml" || mediaType == "application/xml" || strings.HasSuffix(mediaType, "+xml")
}

func responseOf(ex vm.Exchange, f vm.ViewFormat) *ResponseView {
	rv := &ResponseView{
		Title: ex.Title, At: ex.At.Local().Format(time.TimeOnly), Passed: ex.Result.Status == engine.StatusPassed,
		Status: string(ex.Result.Status), Origin: ex.Kept, Sent: []PartView{}, Received: []PartView{}, Diags: []string{}, Conformance: []vm.ConformanceFinding{}, Checks: append([]string{}, ex.Checks...), CheckResults: []CheckEvalView{}, Phases: []PhaseView{}, Network: vm.NetworkOf(nil, time.Time{}), Messages: []MessageView{}, Hops: []string{}, Detail: vm.ResponseDetail{Rows: []vm.FactRow{}}, Extracted: []ExtractedView{},
	}
	for _, e := range vm.ExtractedOf(ex) {
		rv.Extracted = append(rv.Extracted, ExtractedView{Name: e.Name, Value: e.Value, Found: e.Found})
	}
	rest, conform := vm.SplitConformance(ex.Result.Diags)
	rv.Diags = append(rv.Diags, vm.DiagLines(rest)...)
	rv.Conformance = append(rv.Conformance, conform...)
	for _, c := range ex.Result.Checks {
		rv.CheckResults = append(rv.CheckResults, CheckEvalView{Line: c.Line, Verdict: c.Verdict, Note: c.Note})
	}
	rv.Code = string(ex.Result.Status)
	if rec := ex.Result.Record; rec != nil {
		rv.Code = codeOf(rec, rv.Code)
		rv.Reason = reasonOf(rec)
		detail := vm.NodeDetail{Status: "sent", Record: rec}
		if rec.Body.Parsed() != nil && rec.Body.Size <= maxTreeBody {
			rv.BodyJSON = rec.Body.Parsed()
		}
		if isXMLType(rec.Body.ContentType) && rec.Body.Text != "" && rec.Body.Size <= maxTreeBody {
			rv.BodyXML = rec.Body.Text
		}
		rv.Phases = phasesOf(rec.Timings, rec.Kind)
		rv.Network = vm.NetworkOf(rec, time.Now())
		rv.Took = vm.TookText(rec.Timings.Total)
		rv.Size = sizeOf(rec)
		rv.Detail, rv.Hops = vm.ResponseDetailOf(rec, rv.At, rv.Origin), vm.RedirectLines(rec)
		rv.BodyNote = bodyNoteOf(rec)
		if singleBody(rec) {
			rv.BodyKind, rv.ContentType = string(vm.ResponseKindOf(rec.Body)), rec.Body.ContentType
			rv.BodyImage, rv.BodyHTML = vm.BodyImage(rec.Body), vm.BodyHTML(rec.Body)
			if rv.BodyKind == string(vm.RespBinary) || rv.BodyKind == string(vm.RespPDF) {
				rv.BodyHex = vm.BodyHex(rec.Body)
			}
		}
		rv.Messages = messagesOf(rec.Messages)
		rv.Table = tableOf(rec)
		rv.Sent = partsOf(vm.InputParts(model.Node{}, detail))
		rv.Received = partsOf(vm.OutputParts(model.Node{}, detail, f))
		if !rv.Passed {
			rv.Diagnosis = diagnosisOf(ex)
		}
		rv.NoReply = vm.NoReply(rec, ex.Result.Status)
	}
	rv.HeaderCount = headerCountOf(rv.Received)
	return rv
}

// SaveDroppingComments saves although the file's comments are lost.
func (s *RequestService) SaveDroppingComments(node string) {
	s.with(node, func(o *openRequest) { o.req.ConfirmDrop() })
}

// DeclineDrop gives up a save that would drop comments.
func (s *RequestService) DeclineDrop(node string) {
	s.with(node, func(o *openRequest) { o.req.DeclineDrop() })
}

// ExtractAsVariable adds a value of the response body (by JSONPath) to the
// version's extractions, and saves the request.
func (s *RequestService) ExtractAsVariable(node, name, path string) error {
	var err error
	s.with(node, func(o *openRequest) { err = o.req.ExtractAsVariable(name, path) })
	return err
}

// PinExample saves the response shown as a pinned example named name
// (empty: its status code) and returns the file written.
func (s *RequestService) PinExample(node, name string) (string, error) {
	type result struct {
		file string
		err  error
	}
	w := s.app.watch()
	ch := make(chan result, 1)
	s.with(node, func(o *openRequest) {
		ex, ok := s.shownExchange(o)
		if !ok || ex.Result.Record == nil {
			ch <- result{err: errors.New("send the request first")}
			return
		}
		rec := *ex.Result.Record
		s.app.send.Pin(rec, name, func(file string, err error) {
			if note := engine.PinWarning(rec); err == nil && note != "" {
				s.app.emit("notice", Notice{Level: "warn", Text: note})
			}
			ch <- result{file, err}
		})
	})
	r, werr := await(w, ch)
	if werr != nil {
		return "", werr
	}
	return r.file, r.err
}

// ChangeView is one difference between two responses: a JSON path, "line 12" or a header name.
type ChangeView struct {
	Path string `json:"path"`
	Kind string `json:"kind"` // added, removed or changed
	Old  string `json:"old"`
	New  string `json:"new"`
}

// ResponseDiffView is how the response on screen differs from the one sent before it.
type ResponseDiffView struct {
	Older string `json:"older"` // when and what, "14:02:11 · 200"
	Newer string `json:"newer"`
	Same  bool   `json:"same"`
	// OlderVersion and NewerVersion are the versions of the request the two responses came from; they differ when a send
	// of another version was picked to compare with.
	OlderVersion string       `json:"olderVersion"`
	NewerVersion string       `json:"newerVersion"`
	OldStatus    int          `json:"oldStatus"`
	NewStatus    int          `json:"newStatus"`
	Headers      []ChangeView `json:"headers"`
	Body         []ChangeView `json:"body"`
	BodyMode     string       `json:"bodyMode"` // json (by path), text (by line), binary or ""
	Truncated    int          `json:"truncated"`
	Hidden       int          `json:"hidden"`   // credential-named values left out of the comparison
	Volatile     int          `json:"volatile"` // headers that change on every send, skipped
	Ignored      int          `json:"ignored"`  // changes left out because their field is ignored
}

func changeViews(cs []respdiff.Change) []ChangeView {
	out := make([]ChangeView, len(cs))
	for i, c := range cs {
		out[i] = ChangeView{Path: c.Path, Kind: string(c.Kind), Old: c.Old, New: c.New}
	}
	return out
}

// ComparePrevious compares the response the request shows with the one sent before it (the same request and
// version, from this session's history): the status, the headers, and the body by JSON path or by line.
func (s *RequestService) ComparePrevious(node string) (ResponseDiffView, error) {
	return s.compare(node, 0, nil)
}

// CompareWith compares the response the request shows with another send of the same request, by its id in the
// response picker (the older one is the "before", whichever way round they are). The send may be of another version of
// the request: the person picked it, to see what a version changed in the answer. Without an id the comparison is
// with the send before, of the same version, as it always was.
func (s *RequestService) CompareWith(node string, id int) (ResponseDiffView, error) {
	return s.compare(node, id, nil)
}

// CompareIgnoring is CompareWith that leaves out the fields of the body that ignore names, as JSONPath patterns
// ($.items[*].id): the fields that change on every send. The library parses the patterns and counts what it left out.
func (s *RequestService) CompareIgnoring(node string, id int, ignore []string) (ResponseDiffView, error) {
	return s.compare(node, id, ignore)
}

// compare diffs the shown response with the send before it (with == 0) or with the send called with.
func (s *RequestService) compare(node string, with int, ignore []string) (ResponseDiffView, error) {
	type result struct {
		view ResponseDiffView
		err  error
	}
	w := s.app.watch()
	ch := make(chan result, 1)
	s.with(node, func(o *openRequest) {
		shown, ok := s.shownExchange(o)
		if !ok || shown.Result.Record == nil {
			ch <- result{err: errors.New("send the request first")}
			return
		}
		var other *vm.Exchange
		for _, ex := range s.app.history.Items() {
			if ex.Target != shown.Target || ex.Result.Record == nil || (with == 0 && ex.Version != shown.Version) {
				continue
			}
			if with != 0 {
				if ex.ID == with && ex.ID != shown.ID {
					p := ex
					other = &p
				}
				continue
			}
			if shown.ID != 0 && ex.ID >= shown.ID {
				continue
			}
			if other == nil || ex.ID > other.ID {
				p := ex
				other = &p
			}
		}
		if other == nil {
			ch <- result{err: errors.New("there is no earlier response of this request to compare with")}
			return
		}
		older, newer := *other, shown
		if newer.ID != 0 && older.ID > newer.ID {
			older, newer = newer, older
		}
		d := respdiff.Compare(*older.Result.Record, *newer.Result.Record, respdiff.Options{Ignore: ignore})
		label := func(ex vm.Exchange) string {
			return ex.At.Format("15:04:05") + " · " + strconv.Itoa(ex.Result.Record.Status)
		}
		ch <- result{view: ResponseDiffView{
			Older: label(older), Newer: label(newer), OlderVersion: older.Version, NewerVersion: newer.Version, Same: d.Same(), OldStatus: d.OldStatus, NewStatus: d.NewStatus,
			Headers: changeViews(d.Headers), Body: changeViews(d.Body), BodyMode: d.BodyMode, Truncated: d.Truncated, Hidden: d.Hidden, Volatile: d.Volatile, Ignored: d.Ignored,
		}}
	})
	r, werr := await(w, ch)
	if werr != nil {
		return ResponseDiffView{}, werr
	}
	return r.view, r.err
}

// BugReportView is the Markdown of the last send for a bug report, and what was masked in it.
type BugReportView struct {
	Text   string   `json:"text"`
	Masked []string `json:"masked"`
}

// BugReport writes the request of the last send and its response as Markdown (a cURL line, the headers, and the
// bodies cut to a few KB) with every credential-named header, query parameter and JSON field masked.
func (s *RequestService) BugReport(node string) (BugReportView, error) {
	type result struct {
		view BugReportView
		err  error
	}
	w := s.app.watch()
	ch := make(chan result, 1)
	s.with(node, func(o *openRequest) {
		ex, ok := s.shownExchange(o) // Before: the latest send, even with an older response on screen
		if !ok || ex.Result.Record == nil {
			ch <- result{err: errors.New("send the request first")}
			return
		}
		opts := bugreport.Options{}
		if d := diagnosisOf(ex); d != nil {
			opts.Why = d.Reason
		}
		rep := bugreport.Build(*ex.Result.Record, opts)
		ch <- result{view: BugReportView{Text: rep.Markdown, Masked: append([]string{}, rep.Masked...)}}
	})
	r, werr := await(w, ch)
	if werr != nil {
		return BugReportView{}, werr
	}
	return r.view, r.err
}

// diagnosisOf is why the exchange failed, when it did and the reason is one vm.Diagnose can give.
func diagnosisOf(ex vm.Exchange) *vm.Diagnosis {
	if ex.Result.Record == nil || ex.Result.Status == engine.StatusPassed {
		return nil
	}
	return vm.Diagnose(*ex.Result.Record, ex.Result.Diags)
}

// CheckEvalView is what one check says about the response on screen.
type CheckEvalView struct {
	Line    string `json:"line"`
	Verdict string `json:"verdict"` // passed, failed or unknown (it needs a send: a variable, the environment)
	Note    string `json:"note"`    // for a failed check what it saw; for an unknown one why it cannot be told
}

// CheckEvalsView is a list of checks tried on the response a request shows.
type CheckEvalsView struct {
	At     string          `json:"at"` // when that response was received, "14:02:11"; "" when there is none
	Checks []CheckEvalView `json:"checks"`
}

// EvalChecks tries the given checks on the response the request shows, with no request sent: a check being
// written is judged at once, and a POST that creates data does not create another record to try it.
func (s *RequestService) EvalChecks(node string, lines []string) CheckEvalsView {
	out := CheckEvalsView{Checks: []CheckEvalView{}}
	s.with(node, func(o *openRequest) {
		ex, ok := s.shownExchange(o)
		if !ok || ex.Result.Record == nil {
			return
		}
		out.At = ex.At.Local().Format(time.TimeOnly)
		for _, c := range engine.EvalChecks(*ex.Result.Record, lines) {
			out.Checks = append(out.Checks, CheckEvalView{Line: c.Line, Verdict: c.Verdict, Note: c.Note})
		}
	})
	return out
}

// shownExchange is the exchange whose response the request shows: one opened from the history, else the latest.
func (s *RequestService) shownExchange(o *openRequest) (vm.Exchange, bool) {
	if o.shown != nil {
		return *o.shown, true
	}
	return s.app.send.LastFor(o.req.Target())
}

// ShowExchange shows an exchange of the response history in the request
// (by its id in the history); ShowLatest goes back to the latest send.
func (s *RequestService) ShowExchange(node string, id int) {
	s.with(node, func(o *openRequest) {
		for _, ex := range s.app.history.Items() {
			if ex.ID == id {
				o.shown = &ex
			}
		}
		s.publish(node, o)
	})
}

// ShowLatest goes back to the latest send after ShowExchange.
func (s *RequestService) ShowLatest(node string) {
	s.with(node, func(o *openRequest) {
		o.shown = nil
		s.publish(node, o)
	})
}

// reloadSettings reads the settings of every open request again, off the UI goroutine.
func (s *RequestService) reloadSettings() {
	for _, o := range s.reqs {
		o.req.LoadSettings()
	}
}

// snippetExcludesSecrets is ui.snippet_exclude_secrets: what the "Leave secrets out" toggle of a request's code
// snippet starts as. It was always on, whatever the setting said. It calls the library: not on the UI goroutine.
func (s *RequestService) snippetExcludesSecrets() bool {
	v, ok := s.app.backend.Settings("").Get("ui.snippet_exclude_secrets")
	exclude, _ := v.Value.(bool)
	return ok && exclude
}

// SuggestSavePath is the path offered when a try-out request is kept: its
// name, or for an untitled one its URL as a single dashed name.
func (s *RequestService) SuggestSavePath(node string) string {
	var path string
	s.with(node, func(o *openRequest) {
		path = vm.DefaultSavePath(s.app.workspace.Node(node).Label, o.req.Current().URL)
	})
	return path
}

// SaveTo saves the open request (its pending edits too), then moves it to
// the place a tree row stands for (a collection or a request folder), under
// the name text, unless it is already there; the
// moved request opens in place of this tab ("open" event, then close it).
func (s *RequestService) SaveTo(node, placeRow, text string) {
	s.with(node, func(o *openRequest) {
		to, folder, ok := placeDestination(s.app.workspace, placeRow, "requests")
		if !ok {
			s.app.emit("notice", Notice{Level: "error", Text: "Choose a collection or a folder."})
			return
		}
		dest := placePath(folder, text)
		target := o.req.Target()
		o.req.SaveThen(false, func() {
			if _, r, found := s.app.workspace.Request(target); found && to == target.Collection && r.Path == dest {
				return // saved where it was
			}
			s.app.workspace.MoveRequest(target, to, dest, func(newRow string) {
				if newRow == node {
					// Kept in its own collection under a new name: the row, and so the tab, are the same one. Opening
					// and closing it raced, and left a tab with nothing in it ("not ported to the new window yet").
					return
				}
				s.app.emit("open", newRow)
				s.app.emit("close", node)
			}, func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
		})
	})
}

// SuggestCopyName is the name offered for a copy of the open request: its own with "-copy".
func (s *RequestService) SuggestCopyName(node string) string {
	return path.Base(s.app.workspace.Node(node).Path) + "-copy"
}

// PlaceOf is the tree row of the folder the request is in (its collection's row at the top): the
// place a copy starts from.
func (s *RequestService) PlaceOf(node string) string {
	n := s.app.workspace.Node(node)
	row := "c:" + string(n.Collection)
	if dir := path.Dir(n.Path); dir != "." {
		row += "/requests/" + dir
	}
	return row
}

// SaveAsNew copies the open request, as last saved, to the place a tree row stands for (a
// collection or a request folder) under the name text, and opens the copy. The original and its
// tab stay as they are, unsaved edits included: they are not in the copy.
func (s *RequestService) SaveAsNew(node, placeRow, text string) {
	s.with(node, func(o *openRequest) {
		to, folder, ok := placeDestination(s.app.workspace, placeRow, "requests")
		if !ok || strings.TrimSpace(text) == "" {
			s.app.emit("notice", Notice{Level: "error", Text: "Choose a collection or a folder, and a name."})
			return
		}
		s.app.workspace.DuplicateRequestTo(o.req.Target(), to, placePath(folder, text),
			func(row string) { s.app.emit("open", row) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
}

// shownLabel is what the tree and the tab call the request while it is open: a try-out request's URL, else the name as
// typed (the file's last part when the name is cleared), so a name shows as it is written and not only once saved.
// "" when that is what the tree already shows.
//
// Before: a name typed in the request bar reached the sidebar and the tab only after Save.
func shownLabel(ws *vm.Workspace, node string, req *vm.Request) string {
	if u := untitledName(ws, node, req); u != "" {
		return u
	}
	d := req.Draft()
	want := d.Name
	if want == "" {
		want = path.Base(d.Path)
	}
	if want == ws.Node(node).Label {
		return ""
	}
	return want
}

// untitledName is what names a try-out request in the tree and its tab: its
// URL without the scheme, as httpie does. "" when the request keeps its own name.
func untitledName(ws *vm.Workspace, node string, req *vm.Request) string {
	n := ws.Node(node)
	url := req.Current().URL
	if !ws.InDraft(node) || !strings.HasPrefix(n.Label, "untitled") || url == "" {
		return ""
	}
	for _, p := range []string{"https://", "http://"} {
		if rest, ok := strings.CutPrefix(url, p); ok {
			return rest
		}
	}
	return url
}

// bodyNoteOf says where a large body went. A body over the stream threshold is written to a file and not kept in the
// record, so the Body tab has nothing to draw. Before, it was empty and nothing said why.
func bodyNoteOf(rec *engine.Record) string {
	if rec.Body.File == "" {
		return ""
	}
	return vm.SizeText(rec.Body.Size) + " saved to " + rec.Body.File + ". It is not shown here, and checks and extracts do not see it."
}

// sizeOf is the size of the body a send got back. Messages, gRPC calls and queries have no single body, so they show
// none: a query shows its rows.
func sizeOf(rec *engine.Record) string {
	if !singleBody(rec) {
		return ""
	}
	return vm.SizeText(rec.Body.Size)
}

// singleBody says whether the record has one response body: messages, gRPC calls and queries do not.
func singleBody(rec *engine.Record) bool {
	return !rec.HasMessages() && rec.Kind != engine.KindGRPC && rec.Kind != engine.KindDataset
}

// codeOf is the short status of a record: a gRPC code, an HTTP status, or the fallback (messages: the outcome).
func codeOf(rec *engine.Record, fallback string) string {
	switch {
	case rec.Kind == engine.KindGRPC:
		return rec.GRPCCode
	case rec.HasMessages(), rec.Kind == engine.KindDataset:
		return rec.Outcome
	case rec.Status != 0:
		return strconv.Itoa(rec.Status)
	}
	return fallback
}

// reasonOf is the HTTP status in words, for the response's headline. Another protocol's code is already a word.
func reasonOf(rec *engine.Record) string {
	if rec.Kind == engine.KindGRPC || rec.HasMessages() || rec.Kind == engine.KindDataset {
		return ""
	}
	return http.StatusText(rec.Status)
}

// versionNamesOf are the titles of the request's versions, in order.
func versionNamesOf(r model.Request) []string {
	out := make([]string, len(r.Versions))
	for i, v := range r.Versions {
		out[i] = v.Name
	}
	return out
}

// JSONRPCView is the method and id of the JSON-RPC call a JSON body holds.
type JSONRPCView struct {
	Method string `json:"method"`
	ID     string `json:"id"` // "" for a notification
}

// MultipartPartView is one part of a multipart body: text, or a file by its path.
type MultipartPartView struct {
	Name        string `json:"name"`
	File        bool   `json:"file"`
	Value       string `json:"value"` // the text, or the file's path
	ContentType string `json:"contentType"`
}

func multipartPartsOf(r *vm.Request) []MultipartPartView {
	out := []MultipartPartView{}
	if !r.Multipart() {
		return out
	}
	for _, p := range r.Parts() {
		out = append(out, MultipartPartView{Name: p.Name, File: p.File, Value: p.Value, ContentType: p.ContentType})
	}
	return out
}
