// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/lib/serve/replay"
)

// ReplayerForm is what the user chooses before starting.
type ReplayerForm struct {
	Addr     string `json:"addr"`
	Latency  string `json:"latency"`
	Sequence bool   `json:"sequence"`
	CORS     bool   `json:"cors"`
	// Strict answers a call that breaks the API description with a 400 problem document; not with forwarding.
	Strict bool `json:"strict"`
	// Forward is what happens to a call no saved response can answer: "" not found, "pass" send it to a real API,
	// "save" also save the real answer.
	Forward string `json:"forward"`
	// ForwardTo is one API every forwarded call goes to; ForwardOnly (comma separated) limits which APIs of the saved
	// requests may be forwarded to when ForwardTo is empty.
	ForwardTo    string `json:"forwardTo"`
	ForwardOnly  string `json:"forwardOnly"`
	Env          string `json:"env"`          // the environment the base URLs are worked out in; filled in by the app
	RecordTo     string `json:"recordTo"`     // collection id; "" is the Scratch draft
	RecordFolder string `json:"recordFolder"` // folder inside it; "" is "recorded"
	// RecordHAR is a file the forwarded calls are also written to, in order.
	RecordHAR string `json:"recordHar"`
	// Faults: percentages 0 to 100, the status of an injected error, and up to how much extra delay.
	FaultErrorPercent string `json:"faultErrorPercent"`
	FaultStatus       string `json:"faultStatus"`
	FaultDropPercent  string `json:"faultDropPercent"`
	FaultJitter       string `json:"faultJitter"`
	FaultCutPercent   string `json:"faultCutPercent"`
	FaultBodyRate     string `json:"faultBodyRate"`
}

// TrafficRow is one call the replayer answered.
type TrafficRow struct {
	Seq      int    `json:"seq"`
	At       string `json:"at"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Status   int    `json:"status"`
	Match    string `json:"match"`
	Request  string `json:"request"`
	Duration string `json:"duration"`
	Remote   string `json:"remote"`
	// Which saved answer was given, and the delay added on purpose ("" when there was none).
	Version string `json:"version"`
	Example string `json:"example"`
	Source  string `json:"source"`
	// Synthesized says the answer was built from the API description, not taken from an example or a saved response;
	// SourceNote says so in words ("" for any other answer).
	Synthesized bool   `json:"synthesized"`
	SourceNote  string `json:"sourceNote"`
	Delay       string `json:"delay"`
}

// RecordedView is what the replayer saved as new requests while it forwarded calls no saved request matched.
//
// Before: record mode ended with no result. It wrote request files into the collection and said nothing of how many or
// where.
type RecordedView struct {
	Count    int      `json:"count"`
	Requests []string `json:"requests"` // the saved requests' paths, first call first
	Target   string   `json:"target"`   // where they went: "Payments/recorded"
}

// ReplayerView is the replayer mode.
type ReplayerView struct {
	State   string       `json:"state"` // stopped, starting, running or stopping
	Addr    string       `json:"addr"`
	Error   string       `json:"error,omitempty"`
	Notes   []string     `json:"notes"`
	Form    ReplayerForm `json:"form"`
	Targets []Choice     `json:"targets"` // where recorded requests can be saved
	Traffic []TrafficRow `json:"traffic"` // newest first
	// Recorded is what this run saved as new requests; Count is 0 when nothing was saved.
	Recorded RecordedView `json:"recorded"`
}

const maxTrafficShown = 300

// replayerStateName is the name the window knows a replayer state by.
func replayerStateName(s vm.ReplayerState) string {
	switch s {
	case vm.ReplayerStopped:
		return "stopped"
	case vm.ReplayerStarting:
		return "starting"
	case vm.ReplayerRunning:
		return "running"
	case vm.ReplayerStopping:
		return "stopping"
	}
	return ""
}

// replayerEmitEvery is the shortest time between two replayer views.
const replayerEmitEvery = 33 * time.Millisecond

// ReplayerService runs the replayer of `flowi serve` inside the app and
// shows its traffic.
type ReplayerService struct {
	app   *App
	vm    *vm.Replayer
	first *firstLoad
}

// newReplayerService builds the service for the replayer.
func newReplayerService(a *App) *ReplayerService {
	s := &ReplayerService{app: a, vm: vm.NewReplayer(a.backend, a.worker), first: newFirstLoad(a.opened)}
	// Throttled to about 30 Hz, latest wins: each proxied call changes the view.
	t := newThrottle(a.actor, replayerEmitEvery, func() { a.emit("replayer", s.view()) })
	s.vm.OnChange(func() {
		s.first.mark()
		t.Call()
	})
	return s
}

// State loads the defaults and returns the replayer; changes arrive as the "replayer" event.
func (s *ReplayerService) State() ReplayerView {
	var v ReplayerView
	s.app.actor.Do(s.vm.LoadDefaults)
	s.first.wait()
	s.app.actor.Do(func() { v = s.view() })
	return v
}

// Start starts the replayer with the form's values.
func (s *ReplayerService) Start(f ReplayerForm) {
	s.app.actor.Do(func() {
		f.Env = s.app.workspace.SelectedEnv()
		s.vm.Start(vm.ReplayerForm(f))
	})
}

// ForwardTargetView is one API the saved requests call.
type ForwardTargetView struct {
	Base     string `json:"base"`
	Problem  string `json:"problem,omitempty"`
	Requests int    `json:"requests"`
}

// ForwardPreview is what the preview of the replayer's forwarding needs besides the form: where each API of the saved
// requests is, in the selected environment.
type ForwardPreview struct {
	Env     string              `json:"env"`
	Targets []ForwardTargetView `json:"targets"`
}

// Preview lists the APIs the saved requests call in the selected environment, so the screen can say where forwarded
// calls would go.
func (s *ReplayerService) Preview() ForwardPreview {
	env := ""
	s.app.actor.Do(func() { env = s.app.workspace.SelectedEnv() })
	v := ForwardPreview{Env: env, Targets: []ForwardTargetView{}}
	for _, t := range s.app.backend.ForwardTargets(env) {
		v.Targets = append(v.Targets, ForwardTargetView{Base: t.Base, Problem: t.Problem, Requests: t.Requests})
	}
	return v
}

// Stop asks the replayer to stop; calls in progress finish first.
func (s *ReplayerService) Stop() { s.app.actor.Do(s.vm.Stop) }

// Clear forgets the calls shown.
func (s *ReplayerService) Clear() { s.app.actor.Do(s.vm.Clear) }

// Close stops the replayer and waits for it. The shell calls it on shutdown,
// off the actor.
func (s *ReplayerService) Close() { s.vm.Close() }

func (s *ReplayerService) view() ReplayerView {
	f := s.vm.Form()
	v := ReplayerView{
		State: replayerStateName(s.vm.State()), Addr: s.vm.Addr(), Error: s.vm.Err(), Notes: nonNil(s.vm.Notes()),
		Form: ReplayerForm(f), Targets: s.targets(), Traffic: []TrafficRow{},
	}
	entries := s.vm.Entries()
	v.Recorded = recordedOf(entries, v.Targets, f.RecordTo, f.RecordFolder)
	for i := len(entries) - 1; i >= 0 && len(v.Traffic) < maxTrafficShown; i-- {
		v.Traffic = append(v.Traffic, trafficRowOf(entries[i]))
	}
	return v
}

// recordedOf counts the requests the replayer saved: each call that was forwarded and saved names the request it made,
// and a request several calls matched counts once.
func recordedOf(entries []replay.Entry, targets []Choice, recordTo, folder string) RecordedView {
	v := RecordedView{Requests: []string{}}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Match != replay.MatchRecorded || e.Request == "" || seen[e.Request] {
			continue
		}
		seen[e.Request] = true
		v.Requests = append(v.Requests, e.Request)
	}
	v.Count = len(v.Requests)
	collection := "Scratch"
	for _, t := range targets {
		if t.ID == recordTo && t.ID != "" {
			collection = t.Path
		}
	}
	if strings.TrimSpace(folder) == "" {
		folder = "recorded"
	}
	v.Target = collection + "/" + strings.TrimSpace(folder)
	return v
}

func trafficRowOf(e replay.Entry) TrafficRow {
	row := TrafficRow{
		Seq: e.Seq, At: e.At.Local().Format(time.TimeOnly), Method: e.Method, Path: e.Path, Status: e.Status, Match: e.Match,
		Request: e.Request, Duration: e.Duration.Round(time.Millisecond).String(), Remote: e.Remote,
		Version: e.Version, Example: e.Example, Source: e.Source,
	}
	if e.Source == replay.SourceSynthesized {
		row.Synthesized, row.SourceNote = true, "Made up from the API description: no example or saved response had this status"
	}
	if e.Latency > 0 {
		row.Delay = e.Latency.Round(time.Millisecond).String()
	}
	return row
}

// targets are the collections recorded requests can go to; the Scratch draft comes first.
func (s *ReplayerService) targets() []Choice {
	out := []Choice{{ID: "", Label: "Scratch (drafts, not saved to a folder yet)"}}
	for _, c := range s.app.workspace.Collections() {
		label := c.Manifest.Name
		if s.app.workspace.IsDraftCollection(c.Manifest.ID) {
			if c.Manifest.Name == "Scratch" {
				continue // the first choice
			}
			label += " (draft)"
		}
		out = append(out, Choice{ID: string(c.Manifest.ID), Label: label, Path: c.Manifest.Name})
	}
	return out
}

// CallHeader is one header line of a captured call.
type CallHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// CallPart is one side of a captured call.
type CallPart struct {
	Headers   []CallHeader `json:"headers"`
	Body      string       `json:"body"`
	Truncated bool         `json:"truncated"`
}

// CallView is what a call carried and what it was answered with. Credential values are masked.
type CallView struct {
	Seq      int      `json:"seq"`
	Captured bool     `json:"captured"` // false for a call made before capture was on, or one the log has dropped
	Sent     CallPart `json:"sent"`
	Got      CallPart `json:"got"`
}

// Call returns the headers and bodies of one call by its number.
func (s *ReplayerService) Call(seq int) CallView {
	var v CallView
	s.app.actor.Do(func() {
		e, _ := s.vm.Entry(seq)
		v = callViewOf(e)
	})
	return v
}

func callViewOf(e replay.Entry) CallView {
	v := CallView{Seq: e.Seq}
	if e.Exchange == nil {
		return v
	}
	v.Captured = true
	v.Sent, v.Got = callPartOf(e.Exchange.Sent), callPartOf(e.Exchange.Got)
	return v
}

// callPartOf lists the headers by name, a line for each value.
func callPartOf(m replay.Message) CallPart {
	names := make([]string, 0, len(m.Header))
	for name := range m.Header {
		names = append(names, name)
	}
	slices.Sort(names)
	part := CallPart{Headers: []CallHeader{}, Body: m.Body, Truncated: m.Truncated}
	for _, name := range names {
		for _, value := range m.Header[name] {
			part.Headers = append(part.Headers, CallHeader{Name: name, Value: value})
		}
	}
	return part
}
