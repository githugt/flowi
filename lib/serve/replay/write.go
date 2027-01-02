// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// deliver writes an answer. It is false when the answer was cut short on purpose and the connection must be closed.
func (h *Handler) deliver(w http.ResponseWriter, r *http.Request, a answer) (whole bool) {
	hd := w.Header()
	hd.Set(HeaderMatch, a.match)
	if a.route != nil {
		hd.Set("X-Flowi-Request", a.route.req.Path)
		hd.Set("X-Flowi-Version", a.route.ver.Label)
	}
	if len(a.allow) > 0 {
		hd.Set("Allow", strings.Join(a.allow, ", "))
	}
	if a.resp == nil {
		writeJSONAs(w, r, a.status, "application/problem+json", a.problem)
		return true
	}
	hd.Set("X-Flowi-Example", a.resp.name)
	hd.Set(HeaderSource, a.resp.source)
	if !writeHead(w, *a.resp) || r.Method == http.MethodHead {
		return true // the caller hung up, or asked for no body
	}
	body := a.resp.body
	if a.cut {
		body = body[:len(body)/2]
	}
	h.writeBody(w, r, body, a.bodyRate)
	if a.cut {
		// What was written is still in the server's buffer, which closing the connection would throw away.
		_ = http.NewResponseController(w).Flush()
	}
	return !a.cut
}

// slowStep is how often a slowed body sends its next piece.
const slowStep = 100 * time.Millisecond

// writeBody writes the body at once, or, with a rate, a piece at a time until it is sent or the caller has gone.
func (h *Handler) writeBody(w http.ResponseWriter, r *http.Request, body []byte, rate int) {
	if rate <= 0 {
		_, _ = w.Write(body) // the caller hung up: nothing to do about it
		return
	}
	piece := max(1, rate/int(time.Second/slowStep))
	flush := http.NewResponseController(w)
	for len(body) > 0 {
		n := min(piece, len(body))
		if _, err := w.Write(body[:n]); err != nil {
			return
		}
		_ = flush.Flush()
		body = body[n:]
		// The wait is what these bytes take at the rate, so a rate under ten bytes a second is kept too.
		if len(body) > 0 && h.opts.Sleep(r.Context(), time.Duration(n)*time.Second/time.Duration(rate)) != nil {
			return
		}
	}
}

// hasBody says whether an answer of this status carries a body.
func hasBody(status int) bool {
	return status != http.StatusNoContent && status != http.StatusNotModified
}

// writeHead writes the status and headers of a saved response, and says whether a body follows.
func writeHead(w http.ResponseWriter, resp response) bool {
	hd := w.Header()
	for _, h := range resp.header {
		if safeHeader(h) {
			hd.Add(h.name, h.value)
		}
	}
	if hd.Get("Content-Type") == "" {
		hd.Set("Content-Type", contentTypeOf(resp))
	}
	follows := hasBody(resp.status)
	if follows {
		hd.Set("Content-Length", strconv.Itoa(len(resp.body)))
	}
	w.WriteHeader(resp.status)
	return follows
}

func contentTypeOf(resp response) string {
	switch resp.kind {
	case bodyJSON:
		return "application/json"
	case bodyBytes:
		return "application/octet-stream"
	}
	return "text/plain; charset=utf-8"
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	writeJSONAs(w, r, status, "application/json", v)
}

func writeJSONAs(w http.ResponseWriter, r *http.Request, status int, contentType string, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		body = []byte(`{"flowi":true,"error":"could not encode the answer"}`)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) // the caller hung up: nothing to do about it
	}
}
