// SPDX-License-Identifier: Apache-2.0

// Package tracequery reads a trace back from a tracing backend (the Tempo HTTP API or the Jaeger query API) and checks
// the spans of it against a request's trace: assertions.
package tracequery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Span is one span of a trace, in the terms the checks use.
type Span struct {
	Name     string
	Service  string
	Duration time.Duration
	// Error is true when the span has error status.
	Error bool
	// Attrs are the span's attributes and its resource's, as text (the span's own win).
	Attrs map[string]string
}

// Trace is what a backend holds of one trace so far.
type Trace struct{ Spans []Span }

// ErrNotFound means the backend has no spans of the trace (yet).
var ErrNotFound = errors.New("the tracing backend has no such trace")

// ErrRefused means the backend turned the request away (401 or 403): waiting will not help.
var ErrRefused = errors.New("the tracing backend refused the request")

// Backend reads traces.
type Backend interface {
	// Fetch returns the trace with the id (32 lower-case hex), or ErrNotFound.
	Fetch(ctx context.Context, traceID string) (Trace, error)
}

// Kinds of backend.
const (
	KindTempo  = "tempo"
	KindJaeger = "jaeger"
)

// Config says which backend, where, and how to sign in.
type Config struct {
	Kind   string
	URL    string
	Header http.Header
	HTTP   *http.Client
}

const (
	maxResponse    = 32 << 20
	requestTimeout = 15 * time.Second
)

// New checks cfg and returns the backend it names.
func New(cfg Config) (Backend, error) {
	u, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("the tracing backend address %q is not an http(s) URL", cfg.URL)
	}
	h := cfg.HTTP
	if h == nil {
		h = &http.Client{Timeout: requestTimeout}
	}
	c := apiClient{base: u, header: cfg.Header, http: h}
	switch cfg.Kind {
	case KindTempo, "":
		return tempo{c}, nil
	case KindJaeger:
		return jaeger{c}, nil
	}
	return nil, fmt.Errorf("trace.backend %q is not tempo or jaeger", cfg.Kind)
}

type apiClient struct {
	base   *url.URL
	header http.Header
	http   *http.Client
}

// get reads a JSON answer from path under the backend's address; a 404 is ErrNotFound.
func (c apiClient) get(ctx context.Context, path string, out any) error {
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawPath = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return fmt.Errorf("calling the tracing backend: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	for name, values := range c.header {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error // net/http puts the URL in its errors, and a URL may hold credentials
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("calling the tracing backend: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("reading the tracing backend's answer: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w (%d): check trace.headers", ErrRefused, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("the tracing backend answered %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("the tracing backend's answer is not the trace JSON of its API: %w", err)
	}
	return nil
}
