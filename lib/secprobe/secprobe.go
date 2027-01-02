// SPDX-License-Identifier: Apache-2.0

// Package secprobe tries the usual mistakes of an API against one request as it goes on the wire: without its
// credentials, with an altered token, as another user, from another origin, with a broken input. It sends only copies
// of the request it is given, to the same address, and says what came back.
package secprobe

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/githugt/flowi/lib/importers"
)

// Check is one thing that is tried.
type Check string

// The checks, in the order they are shown.
const (
	NoToken Check = "token"
	Altered Check = "altered"
	Other   Check = "other"
	CORS    Check = "cors"
	Cookies Check = "cookies"
	Headers Check = "headers"
	Leaks   Check = "leaks"
)

// All lists the checks in order.
func All() []Check { return []Check{NoToken, Altered, Other, CORS, Cookies, Headers, Leaks} }

// Calls is the most requests a check adds to the one that is sent as it is.
func (c Check) Calls() int {
	switch c {
	case NoToken, Other, CORS, Leaks:
		return 1
	case Altered:
		return 2 // a signed token is tried unsigned as well
	case Cookies, Headers:
	}
	return 0
}

// Verdict is what a check found.
type Verdict string

// The verdicts.
const (
	Held    Verdict = "held"
	Open    Verdict = "open"
	Weak    Verdict = "weak"
	Public  Verdict = "public" // there is no credential to take away
	None    Verdict = "none"   // nothing to look at (no cookie was set)
	Skipped Verdict = "not checked"
)

// Finding is the evidence of an open or weak cell.
type Finding struct {
	Title string
	// Method, URL, Header and Body are the request without its credentials, for sending it once more.
	Method, URL string
	Header      http.Header
	Body        string
	Sent        string // the request, credentials masked
	Got         string // the answer
	// Remove and Set say how the request differed, for keeping it as a test. Set holds placeholders, never a value.
	Remove []string
	Set    map[string]string
}

// Cell is what one check says about one request.
type Cell struct {
	Check   Check
	Verdict Verdict
	Why     string
	Finding *Finding
}

// Options are what to try.
type Options struct {
	Checks []Check
	// OtherToken is another user's token for the Other check, and OtherName the secret it is kept in.
	OtherToken, OtherName string
	// KeptCookies names the cookies in the cookie jar: the client adds them, the request did not write them.
	KeptCookies []string
}

const (
	maxBody  = 256 << 10
	shownMax = 900
	origin   = "https://flowi-probe.example"
)

// Prober watches one request go out and then tries its checks with the same transport.
//
// It is safe for the transport to be used from several goroutines; the checks run once.
type Prober struct {
	opts Options

	mu    sync.Mutex
	done  bool
	cells []Cell
}

// New is a prober for one request.
func New(o Options) *Prober { return &Prober{opts: o} }

// Cells is what was found; ok is false when the request never got an answer to compare with.
func (p *Prober) Cells() (cells []Cell, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cells, p.done
}

// Wrap is the transport that runs the checks when the request's answer arrives.
func (p *Prober) Wrap(next http.RoundTripper) http.RoundTripper {
	return roundTripper(func(req *http.Request) (*http.Response, error) {
		var body []byte
		if req.Body != nil {
			var err error
			body, err = io.ReadAll(req.Body)
			_ = req.Body.Close()
			if err != nil {
				return nil, err
			}
		}
		sent := clone(req.Context(), req, body)
		res, err := next.RoundTrip(clone(req.Context(), req, body))
		if err != nil {
			return nil, err
		}
		// A sign-in that answers a challenge sends twice: wait for the request that carries it.
		challenge := strings.ToLower(res.Header.Get("Www-Authenticate"))
		if res.StatusCode == http.StatusUnauthorized && (strings.HasPrefix(challenge, "digest") || strings.HasPrefix(challenge, "ntlm") || strings.HasPrefix(challenge, "negotiate")) {
			return res, nil
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.done {
			return res, nil
		}
		head, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
		if err != nil {
			_ = res.Body.Close()
			return nil, err
		}
		rest := res.Body
		res.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(head), rest), rest}
		run := probe{transport: next, request: sent, body: body, base: answer{status: res.StatusCode, header: res.Header.Clone(), body: head}, opts: p.opts}
		for _, c := range All() {
			if slices.Contains(p.opts.Checks, c) {
				p.cells = append(p.cells, run.check(c))
			}
		}
		p.done = true
		return res, nil
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// clone is a copy of req that can be sent: its own headers and body, and no compression, so answers can be read.
func clone(ctx context.Context, req *http.Request, body []byte) *http.Request {
	out := req.Clone(ctx)
	out.Header.Set("Accept-Encoding", "identity")
	out.Body, out.GetBody = http.NoBody, nil
	if len(body) > 0 {
		out.Body = io.NopCloser(bytes.NewReader(body))
		out.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	}
	out.ContentLength = int64(len(body))
	return out
}

type answer struct {
	status int
	header http.Header
	body   []byte
}

func (a answer) ok() bool { return a.status >= 200 && a.status < 300 }

func sensitive(name string) bool { return importers.SensitiveHeader(name) }
