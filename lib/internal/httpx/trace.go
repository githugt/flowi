// SPDX-License-Identifier: Apache-2.0

package httpx

import (
	"context"
	"crypto/tls"
	"net"
	"net/http/httptrace"
	"sync"
	"time"
)

// Phase is where an attempt is while it is in flight: the stage the transport has reached, reported as it is reached.
type Phase string

// The phases of an attempt, in the order they happen. A reused connection goes straight to PhaseWaiting; a plain http
// request has no PhaseTLS; an address with no name to look up has no PhaseDNS.
const (
	PhaseDNS       Phase = "dns"       // looking up the host name
	PhaseConnect   Phase = "connect"   // opening the connection
	PhaseTLS       Phase = "tls"       // the TLS handshake
	PhaseWaiting   Phase = "waiting"   // the request is written; waiting for the first byte of the answer
	PhaseReceiving Phase = "receiving" // the answer has begun; reading it
)

// timing collects httptrace callbacks, which can arrive from several
// goroutines (parallel dials), so mu guards every field.
type timing struct {
	now func() time.Time

	// onPhase, when set, hears each phase as it begins, once each and in order: parallel dials (happy eyeballs) can
	// call back out of order, so a phase that is not past the last one told is dropped.
	onPhase func(Phase)

	mu                               sync.Mutex
	told                             int
	dnsStart, connectStart, tlsStart time.Time
	dns, connect, tls                time.Duration
	firstByte                        time.Time
	start                            time.Time
	wrote                            time.Duration
	addrs                            []string
	reused                           bool
	idle                             time.Duration
	remote, local                    string
}

func newTiming(now func() time.Time, onPhase func(Phase)) *timing {
	return &timing{now: now, onPhase: onPhase, start: now()}
}

// phaseOrder numbers the phases in the order a request goes through them.
func phaseOrder(p Phase) int {
	switch p {
	case PhaseDNS:
		return 1
	case PhaseConnect:
		return 2
	case PhaseTLS:
		return 3
	case PhaseWaiting:
		return 4
	case PhaseReceiving:
		return 5
	}
	return 0
}

// phase tells onPhase that p has begun, unless it, or a later one, was told already.
func (t *timing) phase(p Phase) {
	if t.onPhase == nil {
		return
	}
	t.mu.Lock()
	if phaseOrder(p) <= t.told {
		t.mu.Unlock()
		return
	}
	t.told = phaseOrder(p)
	t.mu.Unlock()
	t.onPhase(p) // outside the lock: the listener may take its own
}

func withTrace(ctx context.Context, t *timing) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		DNSStart:             func(httptrace.DNSStartInfo) { t.mark(&t.dnsStart); t.phase(PhaseDNS) },
		DNSDone:              func(i httptrace.DNSDoneInfo) { t.since(&t.dns, t.dnsStart); t.resolved(i.Addrs) },
		GotConn:              func(i httptrace.GotConnInfo) { t.connected(i) },
		ConnectStart:         func(string, string) { t.mark(&t.connectStart); t.phase(PhaseConnect) },
		ConnectDone:          func(string, string, error) { t.since(&t.connect, t.connectStart) },
		TLSHandshakeStart:    func() { t.mark(&t.tlsStart); t.phase(PhaseTLS) },
		WroteRequest:         func(httptrace.WroteRequestInfo) { t.since(&t.wrote, t.start); t.phase(PhaseWaiting) },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { t.since(&t.tls, t.tlsStart) },
		GotFirstResponseByte: func() { t.mark(&t.firstByte); t.phase(PhaseReceiving) },
	})
}

func (t *timing) mark(at *time.Time) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	*at = now
}

func (t *timing) since(d *time.Duration, start time.Time) {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	*d = now.Sub(start)
}

func (t *timing) result(start, end time.Time) Timings {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := Timings{DNS: t.dns, Connect: t.connect, TLS: t.tls, Total: end.Sub(start)}
	if !t.firstByte.IsZero() {
		r.TTFB = t.firstByte.Sub(start)
	}
	return r
}

// resolved keeps the addresses the lookup gave, in order.
func (t *timing) resolved(addrs []net.IPAddr) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.addrs = t.addrs[:0]
	for _, a := range addrs {
		t.addrs = append(t.addrs, a.String())
	}
}

// connected keeps which connection carried the request: its addresses, and whether it was one already open.
func (t *timing) connected(i httptrace.GotConnInfo) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reused, t.idle = i.Reused, i.IdleTime
	if i.Conn != nil {
		t.remote, t.local = i.Conn.RemoteAddr().String(), i.Conn.LocalAddr().String()
	}
}

// conn is what the trace saw of the connection; nil when it saw none (a transport that is not the network).
func (t *timing) conn() *Conn {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.remote == "" {
		return nil
	}
	return &Conn{Addrs: append([]string(nil), t.addrs...), Remote: t.remote, Local: t.local, Reused: t.reused, Idle: t.idle, Wrote: t.wrote}
}
