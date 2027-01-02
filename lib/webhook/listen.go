// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	// MaxBody is the most of a received body that is kept.
	MaxBody = 256 << 10
	// MaxKept is how many received requests are kept; the oldest is dropped first.
	MaxKept = 100
	// Path is the path the shown address ends in. Every path is received.
	Path = "/hook"
)

// Received is a request the listener took.
type Received struct {
	ID     int
	At     time.Time
	Method string
	Path   string // with the query
	Header http.Header
	Body   []byte
	Cut    bool // the body was longer than MaxBody
}

// Listener takes webhooks on this machine only and keeps them in memory.
//
// Goroutine ownership: Listen starts one goroutine that serves until Close.
type Listener struct {
	server *http.Server
	addr   string
	done   chan struct{}

	mu   sync.Mutex
	kept []Received
	next int
	now  func() time.Time
	told func()
}

// Listen starts a listener on 127.0.0.1 at port (0 picks a free one). told, when set, is called after each request
// is kept; now is the clock.
func Listen(ctx context.Context, port int, now func() time.Time, told func()) (*Listener, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, errors.New("could not listen on port " + strconv.Itoa(port) + ": another program may be using it")
	}
	l := &Listener{addr: ln.Addr().String(), done: make(chan struct{}), now: now, told: told}
	l.server = &http.Server{Handler: http.HandlerFunc(l.take), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 64 << 10}
	go func() {
		defer close(l.done)
		_ = l.server.Serve(ln) // ends with ErrServerClosed after Close
	}()
	return l, nil
}

// URL is the address to give the sender.
func (l *Listener) URL() string { return "http://" + l.addr + Path }

func (l *Listener) take(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
	if err != nil {
		http.Error(w, "the body could not be read", http.StatusBadRequest)
		return
	}
	got := Received{At: l.now(), Method: r.Method, Path: r.URL.RequestURI(), Header: r.Header.Clone(), Body: body}
	if len(body) > MaxBody {
		got.Body, got.Cut = body[:MaxBody], true
	}
	l.mu.Lock()
	l.next++
	got.ID = l.next
	l.kept = append(l.kept, got)
	if len(l.kept) > MaxKept {
		l.kept = slices.Delete(l.kept, 0, len(l.kept)-MaxKept)
	}
	l.mu.Unlock()
	w.WriteHeader(http.StatusOK)
	if l.told != nil {
		l.told()
	}
}

// Received lists what was taken, oldest first.
func (l *Listener) Received() []Received {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.kept)
}

// Close stops listening and waits for the serving goroutine to end.
func (l *Listener) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := l.server.Shutdown(ctx)
	if err != nil {
		err = l.server.Close()
	}
	<-l.done
	return err
}

// Forward sends a received request on to target as it came: its method, body and headers, signature included. The
// headers that belong to the connection it came over are left out.
func Forward(ctx context.Context, transport http.RoundTripper, target string, got Received) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, got.Method, target, bytes.NewReader(got.Body))
	if err != nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") || req.URL.Host == "" {
		return 0, errors.New("give an address that starts with http:// or https://")
	}
	req.Header = got.Header.Clone()
	for _, name := range []string{"Connection", "Keep-Alive", "Proxy-Authorization", "Proxy-Connection", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length"} {
		req.Header.Del(name)
	}
	res, err := transport.RoundTrip(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return res.StatusCode, nil
}
