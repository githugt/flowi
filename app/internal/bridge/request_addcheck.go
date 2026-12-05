// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// AddCheck adds line to the assert list of the request of tree node and saves the request: "Add check to list" in the
// run inspector, which offers a check at the step where a run first went wrong. It opens the request when it is not
// open (and closes it again once it is saved), so the person does not need its tab. It says whether the check was
// added: false means the list already had it.
//
// Edits already waiting in the request's tab are saved with it, since the file is written from what the tab holds.
//
// Before: the inspector could name the check that would have caught the failure earlier, and the person had to open the
// request, find the Assert tab and type it.
func (s *RequestService) AddCheck(node, line string) (bool, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return false, fmt.Errorf("there is no check to add")
	}
	added := false
	var err error
	s.app.actor.Do(func() {
		_, wasOpen := s.reqs[node]
		if _, err = s.open(node); err != nil {
			return
		}
		o := s.reqs[node]
		checks := o.req.Current().Assert
		if slices.Contains(checks, line) {
			if !wasOpen {
				s.closeOpen(node)
			}
			return
		}
		added = true
		o.req.Edit(func(v *model.RequestVersion) { v.Assert = append(slices.Clone(checks), line) })
		if wasOpen {
			o.req.Save(false)
			return
		}
		// Closed once the file is written; if the save is held (a confirmation, a problem) the request stays open, with the
		// check in its autosaved working copy.
		o.req.SaveThen(false, func() { s.closeOpen(node) })
	})
	return added, err
}

// closeOpen forgets the open request of a tree node, as Close does; it must be called on the actor.
func (s *RequestService) closeOpen(node string) {
	if o, ok := s.reqs[node]; ok {
		o.live.Disconnect()
		o.req.Abandon()
		o.snip.Close()
		delete(s.reqs, node)
	}
}
