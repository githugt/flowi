// SPDX-License-Identifier: Apache-2.0

package httpx

import (
	"context"
	"crypto/tls"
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
}

func newTiming(now func() time.Time, onPhase func(Phase)) *timing {
	return &timing{now: now, onPhase: onPhase}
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
		DNSDone:              func(httptrace.DNSDoneInfo) { t.since(&t.dns, t.dnsStart) },
		ConnectStart:         func(string, string) { t.mark(&t.connectStart); t.phase(PhaseConnect) },
		ConnectDone:          func(string, string, error) { t.since(&t.connect, t.connectStart) },
		TLSHandshakeStart:    func() { t.mark(&t.tlsStart); t.phase(PhaseTLS) },
		WroteRequest:         func(httptrace.WroteRequestInfo) { t.phase(PhaseWaiting) },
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
