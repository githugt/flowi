// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"time"

	"github.com/githugt/flowi/app/internal/vm"
)

// LiveMessageView is a message of a connection kept open from a request's screen.
type LiveMessageView struct {
	Seq       int    `json:"seq"`
	Direction string `json:"direction"` // sent or received
	At        string `json:"at"`
	Type      string `json:"type"`
	Body      string `json:"body"`
	Binary    bool   `json:"binary"`
	Size      int    `json:"size"`
	Cut       bool   `json:"cut"`
}

// LiveView is the connection a message request keeps open: published as the "live" event on every change, and
// returned by LiveState.
type LiveView struct {
	Node    string `json:"node"`
	State   string `json:"state"` // idle, connecting, open or ended
	Error   string `json:"error"`
	Target  string `json:"target"`
	CanSend bool   `json:"canSend"`
	Prefill string `json:"prefill"` // the message the request itself would send
	Dropped int    `json:"dropped"` // older messages no longer held
	// Paused says the list is held still; Waiting is how many messages came meanwhile (kept, shown on resume). Unread is how
	// many received messages the person has not seen; the window marks them read while the tab is in front.
	Paused   bool              `json:"paused"`
	Waiting  int               `json:"waiting"`
	Unread   int               `json:"unread"`
	Messages []LiveMessageView `json:"messages"`
}

func liveViewOf(node string, l *vm.Live) LiveView {
	v := LiveView{Node: node, State: string(l.State()), Error: l.Error(), Target: l.Target(), CanSend: l.CanSend(), Prefill: l.Prefill(), Dropped: l.Dropped(), Paused: l.Paused(), Waiting: l.Waiting(), Unread: l.Unread(), Messages: []LiveMessageView{}}
	for _, m := range l.Shown() {
		v.Messages = append(v.Messages, LiveMessageView{Seq: m.Seq, Direction: m.Direction, At: m.At.Format(time.TimeOnly), Type: m.Type, Body: m.Body, Binary: m.Binary, Size: m.Size, Cut: m.Cut})
	}
	return v
}

// LiveState is the kept-open connection of the request now.
func (s *RequestService) LiveState(node string) LiveView {
	v := LiveView{Node: node, State: string(vm.LiveIdle), Messages: []LiveMessageView{}}
	s.with(node, func(o *openRequest) { v = liveViewOf(node, o.live) })
	return v
}

// LiveConnect opens the connection of the request as its screen shows it (the selected version, as edited, in the
// selected environment) and keeps it open; the "live" event follows it. Nothing is sent or saved.
func (s *RequestService) LiveConnect(node string) {
	s.with(node, func(o *openRequest) { o.live.Connect(o.req, s.app.workspace.SelectedEnv()) })
}

// LivePause holds the message list of the request's connection still; messages keep arriving and wait for LiveResume.
func (s *RequestService) LivePause(node string) {
	s.with(node, func(o *openRequest) { o.live.Pause() })
}

// LiveResume lets the list move again, with what came while it was held.
func (s *RequestService) LiveResume(node string) {
	s.with(node, func(o *openRequest) { o.live.Resume() })
}

// LiveRead says the messages received so far were seen, which clears the unread count.
func (s *RequestService) LiveRead(node string) {
	s.with(node, func(o *openRequest) { o.live.MarkRead() })
}

// LiveDisconnect closes the kept-open connection of the request; the messages stay to be read.
func (s *RequestService) LiveDisconnect(node string) {
	s.with(node, func(o *openRequest) { o.live.Disconnect() })
}

// LiveSend sends text, as written, over the kept-open connection and lists it as sent.
func (s *RequestService) LiveSend(node, text string) error {
	err := errors.New("the request is not open")
	s.with(node, func(o *openRequest) { err = o.live.Send(text) })
	return err
}

// LiveClear empties the message list of the connection, keeping the connection.
func (s *RequestService) LiveClear(node string) {
	s.with(node, func(o *openRequest) { o.live.Clear() })
}
