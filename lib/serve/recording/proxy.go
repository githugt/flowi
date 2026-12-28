// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/importers"
)

var errTooLarge = errors.New("a body is larger than the recording limit")

// ServeHTTP passes the call to the upstream, answers with what came back and holds the call.
func (s *Session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := s.opts.Now()
	call := &Call{
		At: start, Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
		URL: s.target(r).String(), ReqHeader: http.Header{},
	}
	if isUpgrade(r) {
		call.state, call.reason = StateUnsupported, "not supported yet: "+upgradeName(r)
		s.maskRequest(call, r.Header, nil)
		http.Error(w, "Flowi's recorder cannot pass a "+upgradeName(r)+" connection on yet.", http.StatusNotImplemented)
		call.Took = s.opts.Now().Sub(start)
		call.Status = http.StatusNotImplemented
		s.hold(call)
		return
	}
	body, err := readLimited(r.Body, s.opts.MaxBody)
	s.maskRequest(call, r.Header, body)
	if err != nil {
		s.fail(w, call, start, http.StatusRequestEntityTooLarge, err)
		return
	}
	res, err := s.forward(r, body, call.URL)
	if err != nil {
		s.fail(w, call, start, http.StatusBadGateway, err)
		return
	}
	defer res.Body.Close() //nolint:errcheck // the answer has been read or passed on

	call.Status, call.Proto = res.StatusCode, res.Proto
	if strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "text/event-stream") {
		// A stream does not end: pass it on as it comes and do not try to hold it.
		call.state, call.reason = StateUnsupported, "not supported yet: event stream (passed on, not saved)"
		call.ResHeader = maskResponseHeaders(res.Header)
		copyHeaders(w.Header(), res.Header)
		w.WriteHeader(res.StatusCode)
		streamTo(w, res.Body)
		call.Took = s.opts.Now().Sub(start)
		s.hold(call)
		return
	}
	answer, err := readLimited(res.Body, s.opts.MaxBody)
	if err != nil {
		s.fail(w, call, start, http.StatusBadGateway, err)
		return
	}
	copyHeaders(w.Header(), res.Header)
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusNotModified {
		w.Header().Set("Content-Length", fmt.Sprint(len(answer)))
	}
	w.WriteHeader(res.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = w.Write(answer) // the caller hung up: nothing to do about it
	}
	call.Took = s.opts.Now().Sub(start)
	s.maskResponse(call, res.Header, answer)
	s.hold(call)
}

// fail answers a call the upstream could not, and holds it as failed.
func (s *Session) fail(w http.ResponseWriter, call *Call, start time.Time, status int, err error) {
	call.state, call.reason = StateFailed, "upstream: "+err.Error()
	if status == http.StatusRequestEntityTooLarge {
		call.reason = err.Error()
	}
	call.Status = status
	call.Took = s.opts.Now().Sub(start)
	http.Error(w, call.reason, status)
	s.hold(call)
}

// target is the upstream URL a call goes to: the upstream's address and path prefix, then the call's own path.
func (s *Session) target(r *http.Request) *url.URL {
	u := *s.opts.Upstream
	// Clean the call's path on its own first, so ".." cannot climb out of the upstream's path prefix.
	p := path.Clean("/" + r.URL.Path)
	if strings.HasSuffix(r.URL.Path, "/") && p != "/" {
		p += "/"
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + p
	u.RawPath, u.RawQuery = "", r.URL.RawQuery
	return &u
}

func (s *Session) client() *http.Client {
	if s.opts.Client != nil {
		return s.opts.Client
	}
	return &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (s *Session) forward(r *http.Request, body []byte, target string) (*http.Response, error) {
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out.ContentLength = int64(len(body))
	for name, values := range r.Header {
		if forwardable(name) {
			out.Header[name] = slices.Clone(values)
		}
	}
	return s.client().Do(out) //nolint:gosec // the host is the upstream the person chose; a call only supplies the path and query
}

// forwardable says which request headers go upstream: not the hop-by-hop ones, not the host or the encoding
// negotiation (Go decodes gzip itself, so bodies arrive readable) and not Flowi's own.
func forwardable(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "x-flowi-") {
		return false
	}
	switch lower {
	case "host", "accept-encoding", "content-length", "expect", "connection", "keep-alive",
		"proxy-authorization", "proxy-connection", "te", "trailer", "transfer-encoding", "upgrade":
		return false
	}
	return true
}

// copyHeaders passes the answer's headers on, except the ones that describe the connection.
func copyHeaders(dst, src http.Header) {
	for name, values := range src {
		switch strings.ToLower(name) {
		case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer",
			"transfer-encoding", "upgrade", "content-length":
			continue
		}
		dst[name] = slices.Clone(values)
	}
}

func streamTo(w http.ResponseWriter, body io.Reader) {
	rc := http.NewResponseController(w)
	buf := make([]byte, 4096)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			_ = rc.Flush() // a writer that cannot flush still gets the data
		}
		if err != nil {
			return
		}
	}
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("reading a body: %w", err)
	}
	if int64(len(b)) > limit {
		return nil, errTooLarge
	}
	return b, nil
}

func isUpgrade(r *http.Request) bool {
	return r.Header.Get("Upgrade") != "" && strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

func upgradeName(r *http.Request) string {
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return "WebSocket"
	}
	return "connection upgrade"
}

// maskRequest keeps the request as it is held: credential headers as {{secret.name}} placeholders, and the credential-looking
// values of a JSON body replaced.
func (s *Session) maskRequest(c *Call, h http.Header, body []byte) {
	for name, values := range h {
		if strings.HasPrefix(strings.ToLower(name), "x-flowi-") {
			continue
		}
		if importers.SensitiveHeader(name) {
			secret := importers.SecretName(name)
			if !slices.Contains(c.Secrets, secret) {
				c.Secrets = append(c.Secrets, secret)
			}
			c.ReqHeader[name] = []string{"{{secret." + secret + "}}"}
			c.holdSecret(secret, strings.Join(values, ", "))
			continue
		}
		c.ReqHeader[name] = slices.Clone(values)
	}
	if q, err := url.ParseQuery(c.Query); err == nil {
		for name, values := range q {
			if importers.SensitiveHeader(name) && len(values) > 0 {
				c.holdSecret(importers.SecretName(name), values[0])
			}
		}
	}
	var n int
	c.ReqBody, n = maskBody(h.Get("Content-Type"), body)
	if n > 0 && !slices.Contains(c.Secrets, "body") {
		c.Secrets = append(c.Secrets, "body")
	}
}

func (c *Call) holdSecret(name, value string) {
	if value == "" {
		return
	}
	if c.secretVals == nil {
		c.secretVals = map[string]string{}
	}
	c.secretVals[name] = value
}

func (s *Session) maskResponse(c *Call, h http.Header, body []byte) {
	c.ResHeader = maskResponseHeaders(h)
	c.ResBody, _ = maskBody(h.Get("Content-Type"), body)
}

func maskResponseHeaders(h http.Header) http.Header {
	out := http.Header{}
	for name, values := range h {
		if importers.SensitiveHeader(name) {
			out[name] = []string{importers.Redacted}
			continue
		}
		out[name] = slices.Clone(values)
	}
	return out
}

// maskBody replaces the credential-looking values of a JSON body, and says how many there were. Any other body is kept
// as it is.
func maskBody(contentType string, body []byte) ([]byte, int) {
	if len(body) == 0 || !strings.Contains(strings.ToLower(contentType), "json") {
		return body, 0
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil || dec.More() {
		return body, 0
	}
	clean, n := importers.RedactJSON(v)
	if n == 0 {
		return body, 0
	}
	out, err := json.Marshal(clean)
	if err != nil {
		return body, 0
	}
	return out, n
}
