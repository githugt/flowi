// SPDX-License-Identifier: Apache-2.0

package grpcx

import (
	"context"
	"net"
	"sync"
	"time"

	"google.golang.org/grpc/credentials"

	"github.com/githugt/flowi/lib/internal/httpx"
)

// recorder wraps the call's transport credentials to note what the connection looked like: the addresses and, over TLS,
// what the handshake agreed on. gRPC connects lazily and on its own goroutines, so the facts are kept as the handshake
// happens and read once the call is over.
type recorder struct {
	credentials.TransportCredentials
	mu   sync.Mutex
	conn *httpx.Conn
	took time.Duration
	now  func() time.Time
}

func newRecorder(inner credentials.TransportCredentials, now func() time.Time) *recorder {
	return &recorder{TransportCredentials: inner, now: now}
}

// ClientHandshake runs the inner handshake and notes its outcome.
func (r *recorder) ClientHandshake(ctx context.Context, authority string, raw net.Conn) (net.Conn, credentials.AuthInfo, error) {
	began := r.now()
	conn, info, err := r.TransportCredentials.ClientHandshake(ctx, authority, raw)
	if err != nil {
		return conn, info, err
	}
	c := &httpx.Conn{Host: authority, Remote: raw.RemoteAddr().String(), Local: raw.LocalAddr().String()}
	if t, ok := info.(credentials.TLSInfo); ok {
		state := t.State
		c.TLS = httpx.TLSInfoOf(&state)
	}
	r.mu.Lock()
	r.conn, r.took = c, r.now().Sub(began)
	r.mu.Unlock()
	return conn, info, nil
}

// Clone hands back the recorder itself, so a handshake made through a clone is still noted.
func (r *recorder) Clone() credentials.TransportCredentials { return r }

// seen is what the handshake noted: nil when no connection was made.
func (r *recorder) seen() (*httpx.Conn, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conn, r.took
}
