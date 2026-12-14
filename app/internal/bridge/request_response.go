// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"time"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

// The response is by far the largest part of a request's view, and it changes only when another one is shown. So it is
// rendered once, numbered, and sent to the window once; later views name the number instead of carrying it.
// Before: every change to a request, each stage of a send included, rendered the whole response again and sent it with
// the rest of the view, so one send pushed it to the window nine times.

// responseKey is everything a rendered response depends on. An exchange does not change once it is made.
type responseKey struct {
	record           *engine.Record
	id               int
	at               time.Time
	title, kept      string
	status           engine.Status
	format           vm.ViewFormat
	history, refused bool
}

// renderedResponse is the last response rendered for an open request.
type renderedResponse struct {
	key  responseKey
	view *ResponseView
}

// responseFor is ex as o's screen shows it. history marks an earlier exchange the person opened; refused a send that
// made no response, which leaves an older one on screen. Call it on the actor.
func (s *RequestService) responseFor(o *openRequest, ex vm.Exchange, history, refused bool) *ResponseView {
	key := responseKey{record: ex.Result.Record, id: ex.ID, at: ex.At, title: ex.Title, kept: ex.Kept, status: ex.Result.Status, format: o.format, history: history, refused: refused}
	if o.rendered.view != nil && o.rendered.key == key {
		return o.rendered.view
	}
	rv := responseOf(ex, o.format)
	if history {
		rv.Title = "History · " + rv.Title
	}
	if refused {
		rv.Diagnosis = nil // what is on screen is not what failed
		rv.Older = true
	}
	rv.ShowsPrevious = vm.ShowsPreviousResponse(rv.Older, rv.NoReply)
	s.responses++
	rv.Rev = s.responses
	o.rendered = renderedResponse{key: key, view: rv}
	return rv
}

// Response is the response an open request shows, for a window that was told of one it does not hold. It is nil when
// the request is not open or shows none.
func (s *RequestService) Response(node string) *ResponseView {
	var r *ResponseView
	s.with(node, func(o *openRequest) { r = s.view(node, o).Response })
	return r
}

// publish sends a request's view to the window, leaving out the response when the window was already sent it. A window
// that does not hold the one named (it was not listening yet) asks for it with Response. Call it on the actor.
func (s *RequestService) publish(node string, o *openRequest) {
	v := s.view(node, o)
	if r := v.Response; r != nil {
		if r.Rev == o.published {
			v.Response, v.ResponseKept = nil, r.Rev
		} else {
			o.published = r.Rev
		}
	}
	s.app.emit("request", v)
}
