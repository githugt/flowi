// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"

	"github.com/githugt/flowi/app/internal/buildinfo"
	"github.com/githugt/flowi/app/internal/vm"
)

// RecorderForm is what the person chooses before a recording starts.
type RecorderForm struct {
	Addr     string `json:"addr"`
	Upstream string `json:"upstream"` // the real API's base URL
	Place    string `json:"place"`    // where the requests are kept: a row of Places, a collection or a folder in one
	Examples bool   `json:"examples"` // pin the answers as examples
	// BaseURL is "{{env.base_url}}" when the requests should take the API's address from the environment; the app fills
	// it in when the real API is one the saved requests already call.
	BaseURL string `json:"baseUrl"`
}

// RecRule is an ignore rule.
type RecRule struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Builtin string `json:"builtin"`
	Kind    string `json:"kind"`
	Op      string `json:"op"`
	Value   string `json:"value"`
	Off     bool   `json:"off"`
}

// RecCall is a held call as the list shows it.
type RecCall struct {
	Seq     int    `json:"seq"`
	At      string `json:"at"`
	Took    string `json:"took"`
	Method  string `json:"method"`
	Path    string `json:"path"`
	Status  int    `json:"status"`
	State   string `json:"state"`
	Reason  string `json:"reason"`
	Request string `json:"request"` // the key of the request it makes
	Secrets int    `json:"secrets"`
}

// RecRequest is a request the kept calls make.
type RecRequest struct {
	Key      string `json:"key"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Name     string `json:"name"`
	NameFrom string `json:"nameFrom"` // you, description, rule or path
	Folder   string `json:"folder"`
	Status   string `json:"status"`
	Calls    int    `json:"calls"`
	Statuses []int  `json:"statuses"`
	Examples []int  `json:"examples"`
	Secrets  int    `json:"secrets"`
	Known    bool   `json:"known"`

	// Set is blank for a request that is alone; else the requests of one endpoint share it. Variation is 0 for the
	// endpoint's own request and 1, 2… for another look at it; Of is the key of the request it is another look at.
	Set       string     `json:"set"`
	Variation int        `json:"variation"`
	Of        string     `json:"of"`
	Saved     *RecSaved2 `json:"saved,omitempty"` // the request the collection has for it
	Base      bool       `json:"base"`            // the one the others in its set are measured against
	Action    string     `json:"action"`          // what happens to it when it is not the base
	Proposed  string     `json:"proposed"`
	Why       string     `json:"why"`
}

// RecSaved2 is a request the collection already has.
type RecSaved2 struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// RecChange says what keeping would do to a request that exists: one line for each thing that differs.
type RecChange struct {
	Request string   `json:"request"`
	Action  string   `json:"action"`
	Lines   []string `json:"lines"`
}

// RecIgnored is a group of ignored calls with one reason.
type RecIgnored struct {
	Reason   string `json:"reason"`
	Rule     string `json:"rule"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Key      string `json:"key"`
	Calls    []int  `json:"calls"`
	Statuses []int  `json:"statuses"`
	CanAdd   bool   `json:"canAdd"`
}

// RecCounts is what the headings and the bar say.
type RecCounts struct {
	Calls       int `json:"calls"`
	Requests    int `json:"requests"`
	Known       int `json:"known"`
	Ignored     int `json:"ignored"`
	Unsupported int `json:"unsupported"`
	Failed      int `json:"failed"`
	Secrets     int `json:"secrets"`
	Dropped     int `json:"dropped"`
}

// RecKept is what the last keep wrote.
type RecKept struct {
	Requests int `json:"requests"`
	Examples int `json:"examples"`
	Flows    int `json:"flows"`
	// Environment is where the credentials were stored, and Secrets which; SecretsError says why others were not.
	Environment  string   `json:"environment,omitempty"`
	Secrets      []string `json:"secrets"`
	SecretsError string   `json:"secretsError,omitempty"`
	// Replaced counts the requests an overwrite changed, Versions the versions it added and Scenarios the scenarios;
	// Notes say what could not be done as chosen. Undoable says there is something Undo puts back.
	Replaced  int      `json:"replaced"`
	Versions  int      `json:"versions"`
	Scenarios []string `json:"scenarios"`
	Notes     []string `json:"notes"`
	Undoable  bool     `json:"undoable"`
	Notice    string   `json:"notice,omitempty"`
}

// RecorderView is the recorder.
type RecorderView struct {
	State     string           `json:"state"` // idle, starting, recording, stopping or review
	Addr      string           `json:"addr"`
	Error     string           `json:"error,omitempty"`
	Form      RecorderForm     `json:"form"`
	Upstreams []RecUpstream    `json:"upstreams"` // the APIs the saved requests call, the most used first
	Places    []MoveTargetView `json:"places"`    // where the requests can be kept: every collection and its request folders
	Statuses  []string         `json:"statuses"`  // what "Set status" offers
	Rules     []RecRule        `json:"rules"`
	Paused    bool             `json:"paused"`
	Counts    RecCounts        `json:"counts"`
	Calls     []RecCall        `json:"calls"` // newest first, the last maxRecCalls
	Requests  []RecRequest     `json:"requests"`
	Ignored   []RecIgnored     `json:"ignored"`
	Kept      *RecKept         `json:"kept,omitempty"`
	// Credentials are the secrets the held calls carried, and Environments the places to store them: the environments
	// of the workspace, the selected one first offered. Keep stores them in the one that is chosen.
	Credentials  []string `json:"credentials"`
	Environments []string `json:"environments"`
	Selected     string   `json:"selected"` // the environment sends use now, or blank
}

// RecHeader is one header of a held call.
type RecHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// RecDetail is a held call in full.
type RecDetail struct {
	RecCall
	URL        string      `json:"url"`
	ReqHeaders []RecHeader `json:"reqHeaders"`
	ReqBody    string      `json:"reqBody"`
	ResHeaders []RecHeader `json:"resHeaders"`
	ResBody    string      `json:"resBody"`
	Truncated  bool        `json:"truncated"`
}

// RecEdit is what to change about requests; a field that is not set is left as it is, an empty one clears it.
type RecEdit struct {
	Name   *string `json:"name"`
	Prefix *string `json:"prefix"`
	Folder *string `json:"folder"`
	Status *string `json:"status"`
	Action *string `json:"action"`
}

const (
	recorderEmitEvery = 33 * time.Millisecond
	maxRecCalls       = 500
	upstreamTargetEnv = "{{env.base_url}}"
)

// RecorderService runs a recording: a proxy on its own port, beside the replayer, that holds the calls it passes on until
// they are reviewed.
type RecorderService struct {
	app   *App
	vm    *vm.Recorder
	first *firstLoad

	// lib is what the library says that the view needs. Asking blocks (it reads the collections), and the view is built on
	// the UI goroutine, so it is asked for before, off that goroutine, and the view reads the last answer.
	libMu sync.Mutex
	lib   recorderLib
}

type recorderLib struct {
	targets    []flowi.ForwardTarget // the APIs the saved requests call
	replayAddr string                // where the replayer listens unless the person says otherwise
}

func newRecorderService(a *App) *RecorderService {
	s := &RecorderService{app: a, vm: vm.NewRecorder(a.backend, a.worker), first: newFirstLoad(a.opened)}
	t := newThrottle(a.actor, recorderEmitEvery, func() { a.emit("recorder", s.view()) })
	s.vm.OnChange(func() {
		s.first.mark()
		t.Call()
	})
	return s
}

// State returns the recorder; changes arrive as the "recorder" event.
func (s *RecorderService) State() RecorderView {
	s.first.mark() // nothing to load: the recorder is ready as soon as the workspace is
	s.first.wait()
	s.refreshLib()
	var v RecorderView
	s.app.actor.Do(func() { v = s.view() })
	return v
}

// refreshLib asks the library what the view needs. It must not run on the UI goroutine.
// Before: the view asked on the UI goroutine, and the thread guard logged a violation for every recorder update.
func (s *RecorderService) refreshLib() {
	var env string
	s.app.actor.Do(func() { env = s.app.workspace.SelectedEnv() })
	l := recorderLib{targets: s.app.backend.ForwardTargets(env), replayAddr: s.app.backend.ServeDefaults().ReplayAddr}
	s.libMu.Lock()
	s.lib = l
	s.libMu.Unlock()
}

func (s *RecorderService) libView() recorderLib {
	s.libMu.Lock()
	defer s.libMu.Unlock()
	return s.lib
}

// SetForm remembers the form while nothing is recording.
func (s *RecorderService) SetForm(f RecorderForm) {
	s.app.actor.Do(func() { s.vm.SetForm(vmForm(f)) })
}

// Start starts recording with the form's values.
func (s *RecorderService) Start(f RecorderForm) {
	s.refreshLib()
	for _, u := range s.upstreams() {
		if u.URL == strings.TrimSpace(f.Upstream) && f.BaseURL == "" {
			f.BaseURL = upstreamTargetEnv // a call the saved requests make already: they take its address from the environment
		}
	}
	s.app.actor.Do(func() {
		vf := vmForm(f)
		// A place nobody chose, or one that has gone, is left blank: Start says to choose where the requests are saved.
		if collection, folder, ok := s.resolve(f.Place); ok {
			vf.Collection, vf.Folder = string(collection), folder
		}
		s.vm.Start(vf)
	})
}

// newFolderPrefix marks the row of a folder that does not exist yet: "recorded" in a collection, made when the
// recording is kept.
const (
	newFolderPrefix = "new:"
	newFolderName   = "recorded"
)

// places are the collections and the request folders in them, each collection offered a "recorded" folder as well when it
// has none yet.
func (s *RecorderService) places() []MoveTargetView {
	all := placeTargets(s.app.workspace, "requests")
	has := map[string]bool{}
	for _, t := range all {
		has[t.Label] = true
	}
	out := make([]MoveTargetView, 0, len(all))
	for _, t := range all {
		out = append(out, t)
		if t.Depth == 0 && !has[t.Label+" / "+newFolderName] {
			out = append(out, MoveTargetView{Row: newFolderPrefix + t.Row, Label: t.Label + " / " + newFolderName + " (new folder)", Depth: 1, Draft: t.Draft})
		}
	}
	return out
}

// resolve turns a row of places into the collection and the folder in it.
func (s *RecorderService) resolve(place string) (collection model.ID, folder string, ok bool) {
	if rest, isNew := strings.CutPrefix(place, newFolderPrefix); isNew {
		collection, _, ok = placeDestination(s.app.workspace, rest, "requests")
		return collection, newFolderName, ok
	}
	if place == "" {
		return "", "", false
	}
	return placeDestination(s.app.workspace, place, "requests")
}

// Pause stops holding calls, or holds them again. They are passed on either way.
func (s *RecorderService) Pause(on bool) {
	s.app.actor.Do(func() {
		if sess := s.vm.Session(); sess != nil {
			sess.Pause(on)
		}
	})
}

// Stop stops listening and goes to the review.
func (s *RecorderService) Stop() { s.app.actor.Do(s.vm.Stop) }

// Resume goes on recording into the session under review, where it listened before.
func (s *RecorderService) Resume() { s.app.actor.Do(s.vm.Resume) }

// Discard throws the recording away.
func (s *RecorderService) Discard() { s.app.actor.Do(s.vm.Discard) }

// Keep writes the chosen requests into the collection. No keys keeps them all.
//
// environment is where the credentials the requests read are stored as secrets; blank stores none.
func (s *RecorderService) Keep(keys []string, flow, environment string) {
	s.app.actor.Do(func() { s.vm.Keep(vm.KeepChoice{Keys: keys, Flow: flow, Environment: environment}) })
}

// SetRules replaces the ignore rules; it returns what is wrong with them, or "".
func (s *RecorderService) SetRules(rules []RecRule) string {
	var msg string
	s.app.actor.Do(func() { msg = s.vm.SetRules(libRules(rules)) })
	return msg
}

// Allow adds ignored calls back; Disallow undoes it.
func (s *RecorderService) Allow(seqs []int) {
	s.app.actor.Do(func() {
		if sess := s.vm.Session(); sess != nil {
			sess.Allow(seqs...)
		}
	})
}

// Disallow takes calls that were added back out again.
func (s *RecorderService) Disallow(seqs []int) {
	s.app.actor.Do(func() {
		if sess := s.vm.Session(); sess != nil {
			sess.Disallow(seqs...)
		}
	})
}

// Remove takes requests out of the review; Restore brings them back.
func (s *RecorderService) Remove(keys []string) {
	s.app.actor.Do(func() {
		if sess := s.vm.Session(); sess != nil {
			sess.Remove(keys...)
		}
	})
}

// Restore brings removed requests back.
func (s *RecorderService) Restore(keys []string) {
	s.app.actor.Do(func() {
		if sess := s.vm.Session(); sess != nil {
			sess.Restore(keys...)
		}
	})
}

// Edit changes the name, prefix, folder or status of requests.
func (s *RecorderService) Edit(keys []string, e RecEdit) {
	s.app.actor.Do(func() {
		if sess := s.vm.Session(); sess != nil {
			sess.Update(keys, recording.Patch{Name: e.Name, Prefix: e.Prefix, Folder: e.Folder, Status: e.Status, Action: e.Action})
		}
	})
}

// SetBase makes a request the base of its set: the one the others are measured against.
func (s *RecorderService) SetBase(key string) {
	s.app.actor.Do(func() {
		if sess := s.vm.Session(); sess != nil {
			sess.SetBase(key)
		}
	})
}

// Changes says what keeping these requests would do to the requests the collection has: what an overwrite would replace,
// and which versions and scenarios would be added. Nothing is written.
func (s *RecorderService) Changes(keys []string, flow string) []RecChange {
	var coll model.ID
	s.app.actor.Do(func() { coll = s.vm.Collection() })
	if coll == "" {
		return []RecChange{}
	}
	taken := s.app.backend.RequestPaths(coll)
	var plan recording.Plan
	s.app.actor.Do(func() { plan, _ = s.vm.PlanOf(keys, flow, taken) })
	out := []RecChange{}
	for _, l := range s.app.backend.PreviewChanges(coll, plan.Changes) {
		out = append(out, RecChange{Request: l.Request, Action: l.Action, Lines: append([]string{}, l.Lines...)})
	}
	return out
}

// Undo puts back what the last keep replaced, and takes away the versions it added.
func (s *RecorderService) Undo() {
	s.app.actor.Do(func() { s.vm.Undo() })
}

// Call is one held call in full; ok is false when it is not held (any more).
func (s *RecorderService) Call(seq int) RecDetail {
	var d RecDetail
	s.app.actor.Do(func() {
		sess := s.vm.Session()
		if sess == nil {
			return
		}
		if got, ok := sess.Call(seq); ok {
			d = detailOf(got)
		}
	})
	return d
}

// RecSaved is the answer of SaveHAR: where the file went ("" when the person cancelled), or what went wrong.
type RecSaved struct {
	Path  string `json:"path"`
	Error string `json:"error,omitempty"`
}

// SaveHAR asks where to save the session as a HAR file, then writes it: every call in order, credentials masked.
func (s *RecorderService) SaveHAR() RecSaved {
	var sess *recording.Session
	s.app.actor.Do(func() { sess = s.vm.Session() })
	if sess == nil {
		return RecSaved{Error: "There is no recording to save."}
	}
	if s.app.pickers.Save == nil {
		return RecSaved{Error: errNoDialogs.Error()}
	}
	path, err := s.app.pickers.Save("Save the recording as a HAR file", "recording.har")
	if err != nil {
		return RecSaved{Error: vm.ErrorText(err)}
	}
	if path == "" {
		return RecSaved{}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // the person chose the file
	if err != nil {
		return RecSaved{Error: vm.ErrorText(err)}
	}
	if err := sess.WriteHAR(f, buildinfo.Version()); err != nil {
		_ = f.Close()
		return RecSaved{Error: vm.ErrorText(err)}
	}
	if err := f.Close(); err != nil {
		return RecSaved{Error: vm.ErrorText(err)}
	}
	return RecSaved{Path: path}
}

// RecPreview is what a rule would ignore among the calls held, or what is wrong with it.
type RecPreview struct {
	Matching int    `json:"matching"`
	Total    int    `json:"total"`
	Error    string `json:"error,omitempty"`
}

// Preview says how many held calls a rule would ignore, without adding it.
func (s *RecorderService) Preview(rule RecRule) RecPreview {
	var out RecPreview
	s.app.actor.Do(func() {
		r := libRules([]RecRule{rule})[0]
		if err := r.Validate(); err != nil {
			out.Error = vm.ErrorText(err)
			return
		}
		if sess := s.vm.Session(); sess != nil {
			out.Matching, out.Total, _ = sess.Preview(r)
		}
	})
	return out
}

// Close stops listening and waits. The shell calls it on shutdown, off the actor.
func (s *RecorderService) Close() { s.vm.Close() }

func vmForm(f RecorderForm) vm.RecorderForm {
	return vm.RecorderForm{Addr: f.Addr, Upstream: f.Upstream, Place: f.Place, Examples: f.Examples, BaseURL: f.BaseURL}
}

// RecUpstream is an API the saved requests call, as the recorder offers it to pass calls on to.
type RecUpstream struct {
	URL      string `json:"url"`
	Requests int    `json:"requests"` // how many saved requests call it
}

// upstreams lists the APIs the saved requests call, the most used first. own are the addresses Flowi itself listens on
// (the replayer, the recorder): requests that call those were made to try Flowi, and recording them would loop.
func (s *RecorderService) upstreams(own ...string) []RecUpstream {
	out := []RecUpstream{}
	for _, t := range s.libView().targets {
		if t.Problem != "" || t.Base == "" || isOwnAddr(t.Base, own) {
			continue
		}
		out = append(out, RecUpstream{URL: t.Base, Requests: t.Requests})
	}
	slices.SortStableFunc(out, func(a, b RecUpstream) int {
		if a.Requests != b.Requests {
			return b.Requests - a.Requests
		}
		return strings.Compare(a.URL, b.URL)
	})
	return out
}

// ownAddrs are the addresses Flowi itself listens on or would: the replayer's (running, typed, or the one settings give)
// and the recorder's.
func (s *RecorderService) ownAddrs(recorder string) []string {
	if recorder == "" {
		recorder = vm.DefaultRecorderAddr
	}
	r := s.app.replayer.vm
	return []string{recorder, r.Addr(), r.Form().Addr, s.libView().replayAddr}
}

// isOwnAddr says whether base is one of addrs on this machine ("localhost" and "127.0.0.1" are the same place).
func isOwnAddr(base string, addrs []string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Port() == "" {
		return false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1", "0.0.0.0":
	default:
		return false
	}
	for _, a := range addrs {
		if a != "" && a[strings.LastIndex(a, ":")+1:] == u.Port() {
			return true
		}
	}
	return false
}

func recorderStateName(s vm.RecorderState) string {
	switch s {
	case vm.RecorderStarting:
		return "starting"
	case vm.RecorderRecording:
		return "recording"
	case vm.RecorderStopping:
		return "stopping"
	case vm.RecorderReview:
		return "review"
	}
	return "idle"
}

func (s *RecorderService) view() RecorderView {
	f := s.vm.Form()
	v := RecorderView{
		State: recorderStateName(s.vm.State()), Addr: s.vm.Addr(), Error: s.vm.Err(),
		Form:  RecorderForm{Addr: f.Addr, Upstream: f.Upstream, Place: f.Place, Examples: f.Examples, BaseURL: f.BaseURL},
		Rules: []RecRule{}, Calls: []RecCall{}, Requests: []RecRequest{}, Ignored: []RecIgnored{},
		Upstreams: s.upstreams(s.ownAddrs(f.Addr)...), Places: s.places(), Statuses: []string{},
		Credentials: []string{}, Environments: slices.Clone(s.app.workspace.Environments()), Selected: s.app.workspace.SelectedEnv(),
	}
	if v.Form.Addr == "" {
		v.Form.Addr = vm.DefaultRecorderAddr
	}
	if v.Form.Place == "" {
		v.Form.Place = onlyPlace(v.Places)
	}
	for _, st := range model.DefaultStatuses() {
		v.Statuses = append(v.Statuses, st.Name)
	}
	for _, r := range s.vm.Rules() {
		v.Rules = append(v.Rules, RecRule{ID: r.ID, Label: r.Label(), Builtin: r.Builtin, Kind: string(r.Kind), Op: string(r.Op), Value: r.Value, Off: r.Off})
	}
	if k := s.vm.Kept(); k != nil {
		v.Kept = &RecKept{Requests: k.Requests, Examples: k.Examples, Flows: k.Flows, Secrets: []string{},
			Replaced: len(k.Overwritten), Versions: len(k.AddedVersions), Scenarios: append([]string{}, k.Scenarios...), Notes: append([]string{}, k.Notes...),
			Undoable: len(k.Overwritten)+len(k.AddedVersions) > 0, Notice: s.vm.Notice()}
		if ks := s.vm.KeptSecretsOf(); ks != nil {
			v.Kept.Environment, v.Kept.Secrets, v.Kept.SecretsError = ks.Environment, append(v.Kept.Secrets, ks.Saved...), ks.Err
		}
	}
	sess := s.vm.Session()
	if sess == nil {
		return v
	}
	v.Paused = sess.Paused()
	v.Credentials = append(v.Credentials, sess.SecretNames()...)
	c := sess.Counts()
	v.Counts = RecCounts{Calls: c.Calls, Requests: c.Requests, Known: c.Known, Ignored: c.Ignored, Unsupported: c.Unsupported, Failed: c.Failed, Secrets: c.Secrets, Dropped: c.Dropped}
	calls := sess.Calls()
	for i := len(calls) - 1; i >= 0 && len(v.Calls) < maxRecCalls; i-- {
		v.Calls = append(v.Calls, callOf(calls[i]))
	}
	for _, r := range sess.Requests() {
		v.Requests = append(v.Requests, RecRequest{
			Key: r.Key, Method: r.Method, Path: r.Path, Name: r.Name, NameFrom: r.NameFrom, Folder: r.Folder, Status: r.Status,
			Calls: len(r.Calls), Statuses: nonNilInts(r.Statuses), Examples: nonNilInts(r.Examples), Secrets: r.Secrets, Known: r.Known,
			Set: r.Set, Variation: r.Variation, Of: r.Of, Base: r.Base, Action: r.Action, Proposed: r.Proposed, Why: r.Why,
		})
		if r.Saved != nil {
			v.Requests[len(v.Requests)-1].Saved = &RecSaved2{Path: r.Saved.Path, Name: r.Saved.Name}
		}
	}
	for _, g := range sess.Ignored() {
		v.Ignored = append(v.Ignored, RecIgnored{Reason: g.Reason, Rule: g.Rule, Method: g.Method, Path: g.Path, Key: g.Key, Calls: g.Calls, Statuses: nonNilInts(g.Status), CanAdd: g.Can})
	}
	return v
}

func nonNilInts(in []int) []int {
	if in == nil {
		return []int{}
	}
	return in
}

func callOf(c recording.CallInfo) RecCall {
	return RecCall{
		Seq: c.Seq, At: c.At.Local().Format(time.TimeOnly), Took: c.Took.Round(time.Millisecond).String(), Method: c.Method, Path: c.Path,
		Status: c.Status, State: string(c.State), Reason: c.Reason, Request: c.Request, Secrets: c.Secrets,
	}
}

func detailOf(d recording.Detail) RecDetail {
	out := RecDetail{RecCall: callOf(d.CallInfo), URL: d.URL, ReqBody: d.ReqBody, ResBody: d.ResBody, Truncated: d.Truncated, ReqHeaders: []RecHeader{}, ResHeaders: []RecHeader{}}
	for _, h := range d.ReqHeaders {
		out.ReqHeaders = append(out.ReqHeaders, RecHeader(h))
	}
	for _, h := range d.ResHeaders {
		out.ResHeaders = append(out.ResHeaders, RecHeader(h))
	}
	return out
}

// libRules reads the rules the window sends. A rule without an id gets one, so a list can tell two of them apart.
func libRules(in []RecRule) []recording.Rule {
	out := make([]recording.Rule, 0, len(in))
	used := map[string]bool{}
	for _, r := range in {
		id := r.ID
		for n := 1; id == "" || used[id]; n++ {
			id = "rule-" + strconv.Itoa(len(out)+n)
		}
		used[id] = true
		out = append(out, recording.Rule{ID: id, Builtin: r.Builtin, Kind: recording.Kind(r.Kind), Op: recording.Op(r.Op), Value: r.Value, Off: r.Off})
	}
	return slices.Clone(out)
}

// onlyPlace is where the requests go when nothing was chosen and there is one collection: its "recorded" folder.
func onlyPlace(places []MoveTargetView) string {
	var top, recorded []MoveTargetView
	for _, p := range places {
		if p.Depth == 0 {
			top = append(top, p)
		} else if strings.HasSuffix(p.Label, " / "+newFolderName) || strings.HasSuffix(p.Label, " / "+newFolderName+" (new folder)") {
			recorded = append(recorded, p)
		}
	}
	if len(top) == 1 && len(recorded) == 1 {
		return recorded[0].Row
	}
	return ""
}
