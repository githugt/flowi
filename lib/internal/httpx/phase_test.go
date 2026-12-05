// SPDX-License-Identifier: Apache-2.0

package httpx

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// phaseLog collects what OnPhase reports; the callback arrives from the transport's goroutines.
type phaseLog struct {
	mu  sync.Mutex
	got []Phase
}

func (l *phaseLog) add(_ int, p Phase) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.got = append(l.got, p)
}

func (l *phaseLog) phases() []Phase {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.got)
}

func TestClient_Given_a_plain_server_When_sending_Then_phases_are_told_in_order_without_tls(t *testing.T) {
	// Before: the phases were only collected and returned with the finished response, so a send in flight could not
	// say whether it was connecting or waiting.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer srv.Close()
	var log phaseLog
	o := defaultOptions()
	o.OnPhase = log.add
	c := newClient(t, o)
	defer c.Close()

	a := get(t, c, srv.URL)

	if a.Err != nil {
		t.Fatal(a.Err)
	}
	want := []Phase{PhaseConnect, PhaseWaiting, PhaseReceiving}
	if got := log.phases(); !slices.Equal(got, want) {
		t.Fatalf("phases %v, want %v", got, want)
	}
}

func TestClient_Given_a_tls_server_When_sending_Then_the_handshake_is_a_phase(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	srv.EnableHTTP2 = false
	srv.StartTLS()
	defer srv.Close()
	var log phaseLog
	o := defaultOptions()
	o.OnPhase = log.add
	o.Version, o.CAFiles = "1.1", []string{tlsCAFile(t, srv)}
	c := newClient(t, o)
	defer c.Close()

	a := get(t, c, srv.URL)

	if a.Err != nil {
		t.Fatal(a.Err)
	}
	want := []Phase{PhaseConnect, PhaseTLS, PhaseWaiting, PhaseReceiving}
	if got := log.phases(); !slices.Equal(got, want) {
		t.Fatalf("phases %v, want %v", got, want)
	}
}

func TestTiming_Given_a_late_earlier_phase_When_told_Then_it_is_dropped(t *testing.T) {
	// Parallel dials can report the connect of a slower address after the request was written; a phase never goes back.
	var got []Phase
	tm := newTiming(time.Now, func(p Phase) { got = append(got, p) })

	tm.phase(PhaseConnect)
	tm.phase(PhaseWaiting)
	tm.phase(PhaseConnect)
	tm.phase(PhaseWaiting)
	tm.phase(PhaseReceiving)

	want := []Phase{PhaseConnect, PhaseWaiting, PhaseReceiving}
	if !slices.Equal(got, want) {
		t.Fatalf("phases %v, want %v", got, want)
	}
}
