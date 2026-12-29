// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"time"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// A capture file of the collection (a recording saved earlier) can be sent again from the page of the collection, with
// the same dialog as a recording just made. The messages are those of the file; the dialog is told how it goes with the
// "capture" event, under the token ReplayOpen gave it.

// replayMemory keeps the replays that are open, by token. It is read and written on the actor only.
type replayMemory struct{ open map[string]*vm.FileReplay }

// replayToken names the replay of a file of a collection in the "capture" event.
func replayToken(collection model.ID, file string) string {
	return "replay:" + string(collection) + ":" + file
}

// replayViewOf is the dialog's view of a file replay: a recording that is already recorded, with every message ticked.
func replayViewOf(token string, r *vm.FileReplay) CaptureView {
	v := CaptureView{
		Node: token, Phase: string(vm.CaptureRecorded), File: r.File(), Count: r.Count(), Ticked: r.Count(), Problem: r.Problem(), Busy: r.Busy(), Percent: 100,
		Hold: vm.CaptureHold, Messages: []CaptureMessageView{}, Targets: captureTargetViews(r.Targets()),
	}
	if !r.Loaded() {
		v.Busy = "reading"
	}
	v.SentDone, v.SentOf = r.Progress()
	if rep := r.Report(); rep != nil {
		v.Report = captureReportView(rep)
	}
	return v
}

// withReplay runs f on the replay with the token, and says why when it is not open.
func (s *CollectionService) withReplay(token string, f func(r *vm.FileReplay) error) error {
	err := errors.New("the file is not open for sending")
	s.app.actor.Do(func() {
		if r, ok := s.replays.open[token]; ok {
			err = f(r)
		}
	})
	return err
}

// ReplayOpen opens the capture file of the collection (relative to its folder) for sending: it reads the messages and
// returns the dialog's view, which the "capture" event keeps up to date under its Node. It says why the file cannot be
// opened.
func (s *CollectionService) ReplayOpen(collection, file string) (CaptureView, error) {
	clean, err := vm.CaptureFile(file)
	if err != nil {
		return CaptureView{}, err
	}
	var v CaptureView
	s.app.actor.Do(func() {
		col, ok := s.app.workspace.Collection(model.ID(collection))
		if !ok {
			err = errors.New("the collection is not open")
			return
		}
		token := replayToken(col.Manifest.ID, clean)
		if old, ok := s.replays.open[token]; ok {
			old.Close()
		}
		r := vm.NewFileReplay(s.app.backend, s.app.worker, col, clean, s.app.workspace.SelectedEnv, time.Now)
		r.OnChange(func() { s.app.emit("capture", replayViewOf(token, r)) })
		if s.replays.open == nil {
			s.replays.open = map[string]*vm.FileReplay{}
		}
		s.replays.open[token] = r
		r.Load()
		v = replayViewOf(token, r)
	})
	return v, err
}

// ReplaySend sends the messages of the open file, in order and one at a time, each with the message request to (its path
// in the collection), which reads {{payload}}, {{key}}, {{type}} and {{seq}}. first sends only the first this many
// (0: all). With dry it lists what would be sent and sends nothing. How it went arrives with the "capture" event.
func (s *CollectionService) ReplaySend(token, to string, first int, dry bool) error {
	return s.withReplay(token, func(r *vm.FileReplay) error {
		name := to
		for _, t := range r.Targets() {
			if t.Path == to {
				name = t.Name
			}
		}
		return r.Send(vm.SendSpec{To: to, ToName: name, First: first, Dry: dry})
	})
}

// ReplayCancel stops a send that is under way after the message it is on.
func (s *CollectionService) ReplayCancel(token string) {
	_ = s.withReplay(token, func(r *vm.FileReplay) error { r.CancelSend(); return nil })
}

// ReplayDismiss closes the report of a send.
func (s *CollectionService) ReplayDismiss(token string) {
	_ = s.withReplay(token, func(r *vm.FileReplay) error { r.DismissReport(); return nil })
}

// ReplayClose closes the file for sending, stopping a send that is under way.
func (s *CollectionService) ReplayClose(token string) {
	s.app.actor.Do(func() {
		if r, ok := s.replays.open[token]; ok {
			r.Close()
			delete(s.replays.open, token)
		}
	})
}
