// SPDX-License-Identifier: Apache-2.0

// Package netwatch notes what a connection looked like while a transport made it: the address it reached and, over
// TLS, what the handshake agreed on. The messaging transports and the database drivers each dial in their own way, but
// all take a dial function and a TLS configuration, so a Watch handed to both sees the connection without any of them
// reporting it. A Watch keeps the first connection of a run (a Kafka client opens several; the first is the one it
// was pointed at) and holds nothing a person would keep secret: addresses, protocol versions, public certificates.
package netwatch

import (
	"context"
	"crypto/tls"
	"net"
	"sync"

	"github.com/githugt/flowi/lib/internal/httpx"
)

// Watch notes one connection. The zero value is not used: make one with New. A nil *Watch is valid and notes nothing, so
// a caller that has none passes it on unchecked.
type Watch struct {
	mu            sync.Mutex
	remote, local string
	state         *tls.ConnectionState
}

// New makes a Watch.
func New() *Watch { return &Watch{} }

// DialContext is d.DialContext, noting the addresses of the connection it makes. On a nil Watch it is d's own.
func (w *Watch) DialContext(d *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if w == nil {
		return d.DialContext
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := d.DialContext(ctx, network, addr)
		if err == nil {
			w.noteAddrs(c)
		}
		return c, err
	}
}

// Dialer is DialContext for a caller that takes a function of no dialer of its own: a default net.Dialer.
func (w *Watch) Dialer() func(ctx context.Context, network, addr string) (net.Conn, error) {
	return w.DialContext(&net.Dialer{})
}

func (w *Watch) noteAddrs(c net.Conn) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.remote == "" && c.RemoteAddr() != nil {
		w.remote = c.RemoteAddr().String()
		if c.LocalAddr() != nil {
			w.local = c.LocalAddr().String()
		}
	}
}

// TLS returns cfg cloned so that the handshake it makes is noted; nil stays nil (no TLS asked for, none to note).
// The configuration's own VerifyConnection still runs, and still decides.
func (w *Watch) TLS(cfg *tls.Config) *tls.Config {
	if w == nil || cfg == nil {
		return cfg
	}
	out := cfg.Clone()
	own := cfg.VerifyConnection
	out.VerifyConnection = func(s tls.ConnectionState) error {
		w.mu.Lock()
		if w.state == nil {
			w.state = &s
		}
		w.mu.Unlock()
		if own != nil {
			return own(s)
		}
		return nil
	}
	return out
}

// Conn is what was noted, as the connection record the window shows; nil when no connection was made.
func (w *Watch) Conn() *httpx.Conn {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.remote == "" && w.state == nil {
		return nil
	}
	return &httpx.Conn{Remote: w.remote, Local: w.local, TLS: httpx.TLSInfoOf(w.state)}
}
