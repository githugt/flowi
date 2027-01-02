// SPDX-License-Identifier: Apache-2.0

package har

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const replayTimeout = 30 * time.Second

// ReplayOptions say where recorded calls are sent again, and what goes with them.
type ReplayOptions struct {
	Base          string // scheme and host, with an optional path prefix: http://localhost:8080
	Authorization string // sent as the Authorization header in place of the recorded one, which is never sent
	Writes        bool   // also send the calls that change data
}

// ReplayResult is what one call got this time.
type ReplayResult struct {
	Index  int // the call's place in what was passed in
	Status int // 0 when nothing answered
	Millis float64
	Error  string // why nothing answered, in words
}

// Writes reports whether a call with this method changes data.
func Writes(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// Replayable lists the calls Replay would send with these options: the page's assets are never sent.
func Replayable(calls []Call, writes bool) []int {
	var out []int
	for i, c := range calls {
		if !c.Asset && (writes || !Writes(c.Method)) {
			out = append(out, i)
		}
	}
	return out
}

// Replay sends the recorded calls to another host, one after another in their order. Redirects are not followed,
// as the file records each hop itself.
func Replay(ctx context.Context, transport http.RoundTripper, calls []Call, o ReplayOptions) ([]ReplayResult, error) {
	base, err := url.Parse(strings.TrimSpace(o.Base))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errors.New("the address to send to starts with http:// or https:// and names a host")
	}
	client := &http.Client{Transport: transport, Timeout: replayTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var out []ReplayResult
	for _, i := range Replayable(calls, o.Writes) {
		if ctx.Err() != nil {
			return out, fmt.Errorf("stopped: %w", ctx.Err())
		}
		r := replayOne(ctx, client, base, calls[i], o.Authorization)
		r.Index = i
		out = append(out, r)
	}
	return out, nil
}

func replayOne(ctx context.Context, client *http.Client, base *url.URL, c Call, authorization string) ReplayResult {
	req, err := http.NewRequestWithContext(ctx, c.Method, target(base, c.Path), strings.NewReader(c.RequestBody))
	if err != nil {
		return ReplayResult{Error: "the recorded address cannot be sent"}
	}
	hadAuthorization := false
	for _, h := range c.RequestHeaders {
		hadAuthorization = hadAuthorization || strings.EqualFold(h.Name, "Authorization")
		if !h.Masked && !ownToTheConnection(h.Name) {
			req.Header.Add(h.Name, h.Value)
		}
	}
	if authorization != "" && hadAuthorization {
		req.Header.Set("Authorization", authorization)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return ReplayResult{Millis: millisSince(start), Error: whyNothing(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody)) // only the status is reported
	return ReplayResult{Status: resp.StatusCode, Millis: millisSince(start)}
}

// target puts a recorded path and query under the base, without the query values that were masked.
func target(base *url.URL, path string) string {
	path, query, _ := strings.Cut(path, "?")
	var kept []string
	for _, pair := range strings.Split(query, "&") {
		if pair != "" && !strings.Contains(pair, Masked) && !strings.Contains(pair, url.QueryEscape(Masked)) {
			kept = append(kept, pair)
		}
	}
	out := base.Scheme + "://" + base.Host + strings.TrimRight(base.EscapedPath(), "/") + path
	if len(kept) > 0 {
		out += "?" + strings.Join(kept, "&")
	}
	return out
}

// ownToTheConnection are the headers that belong to one connection or one server, and are made anew.
func ownToTheConnection(name string) bool {
	switch strings.ToLower(name) {
	case "host", "content-length", "connection", "accept-encoding", "transfer-encoding", "keep-alive", "upgrade", "origin", "referer":
		return true
	}
	return false
}

func millisSince(start time.Time) float64 { return float64(time.Since(start).Microseconds()) / 1000 }

func whyNothing(err error) string {
	var op *net.OpError
	var ne net.Error
	switch {
	case errors.As(err, &ne) && ne.Timeout():
		return "no answer in time"
	case errors.As(err, &op) && op.Op == "dial":
		return "could not connect"
	case errors.Is(err, context.Canceled):
		return "stopped"
	}
	return "the connection failed"
}
