// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Limits of FetchImportSource: a spec is text, and the server is the user's
// own choice, but a wrong URL must not hang the import or fill memory.
const (
	fetchTimeout = 30 * time.Second
	fetchMaxSize = 16 << 20
)

// newFetchClient follows redirects like the default client but never from https to http: a spec fetched over TLS
// must not be handed to a plaintext hop on the way. With sameHost it also stays with the host and port it was given.
func newFetchClient(sameHost bool) *http.Client {
	return &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
			return fmt.Errorf("redirected from https to %s, which is not encrypted", req.URL.Redacted())
		}
		if sameHost && !sameService(via[0].URL, req.URL) {
			// Only the scheme and host are named: the rest of the address was chosen by the server.
			return fmt.Errorf("it redirects to another host, %s://%s, which is not followed; record that address instead if you trust it", req.URL.Scheme, req.URL.Host)
		}
		return nil
	}}
}

// sameService reports whether next is the host and port of first, or its https twin on the default port.
func sameService(first, next *url.URL) bool {
	if !strings.EqualFold(first.Hostname(), next.Hostname()) {
		return false
	}
	if first.Scheme == next.Scheme {
		return portOr(first) == portOr(next)
	}
	return first.Scheme == "http" && next.Scheme == "https" && portOr(first) == "80" && portOr(next) == "443"
}

func portOr(u *url.URL) string {
	switch {
	case u.Port() != "":
		return u.Port()
	case u.Scheme == "https":
		return "443"
	}
	return "80"
}

// IsImportURL reports whether ref is an http or https URL to fetch rather than
// a file to read.
func IsImportURL(ref string) bool {
	return strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://")
}

// FetchImportSource downloads the document at rawURL (an OpenAPI or AsyncAPI
// description served by an API, say) and returns it with a name for reports,
// the last segment of the URL path ("openapi.json"). It sends no credentials
// and follows redirects (never from https to http); a web page (text/html) is refused, since a description is
// never one; a status other than 200 is an error. It is for an address the person gave: see fetchRecordedSource.
func FetchImportSource(ctx context.Context, rawURL string) (data []byte, name string, err error) {
	return fetchSource(ctx, rawURL, false)
}

// fetchRecordedSource is FetchImportSource for an address read from a file and fetched on an assistant's say: what was
// checked about the address (not on a private network) holds for its host only, so a redirect to another is refused.
func fetchRecordedSource(ctx context.Context, rawURL string) (data []byte, name string, err error) {
	return fetchSource(ctx, rawURL, true)
}

func fetchSource(ctx context.Context, rawURL string, sameHost bool) (data []byte, name string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil || !IsImportURL(rawURL) || u.Host == "" {
		return nil, "", fmt.Errorf("%q is not an http or https URL", rawURL)
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("fetching %s: %w", u.Redacted(), err)
	}
	req.Header.Set("Accept", "application/json, application/yaml, text/yaml, */*;q=0.5")
	resp, err := newFetchClient(sameHost).Do(req) //nolint:gosec // the URL is the one the user asked to import from
	if err != nil {
		// Go's own wrapper repeats the address it was on, which after a redirect is one the server chose, query and all.
		var on *url.Error
		if errors.As(err, &on) {
			err = on.Err
		}
		return nil, "", fmt.Errorf("fetching %s: %w", u.Redacted(), err)
	}
	defer resp.Body.Close() //nolint:errcheck // a body already read
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("fetching %s: the server answered %s", u.Redacted(), resp.Status)
	}
	if mt, _, perr := mime.ParseMediaType(resp.Header.Get("Content-Type")); perr == nil && mt == "text/html" {
		return nil, "", fmt.Errorf("fetching %s: the server answered with a web page, not an API description", u.Redacted())
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, fetchMaxSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("reading %s: %w", u.Redacted(), err)
	}
	if len(data) > fetchMaxSize {
		return nil, "", fmt.Errorf("%s is larger than %d MiB", u.Redacted(), fetchMaxSize>>20)
	}
	if base := path.Base(u.Path); base != "." && base != "/" {
		name = base
	}
	return data, name, nil
}
