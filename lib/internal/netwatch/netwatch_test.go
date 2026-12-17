// SPDX-License-Identifier: Apache-2.0

package netwatch_test

import (
	"crypto/tls"
	"net"
	"net/http/httptest"
	"testing"

	"github.com/githugt/flowi/lib/internal/netwatch"
)

func TestWatch_Given_a_dial_to_a_server_Then_it_notes_both_addresses_and_keeps_the_first(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	w := netwatch.New()
	dial := w.Dialer()

	first, err := dial(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := dial(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	c := w.Conn()
	if c == nil || c.Remote != ln.Addr().String() || c.Local != first.LocalAddr().String() {
		t.Fatalf("conn %+v, want remote %s local %s", c, ln.Addr(), first.LocalAddr())
	}
	if c.TLS != nil {
		t.Fatalf("a plain connection has no TLS: %+v", c.TLS)
	}
}

func TestWatch_Given_a_TLS_handshake_through_the_wrapped_config_Then_it_notes_the_version_and_the_chain_and_the_own_check_still_runs(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	defer srv.Close()
	own := 0
	cfg := &tls.Config{InsecureSkipVerify: true, VerifyConnection: func(tls.ConnectionState) error { own++; return nil }} //nolint:gosec // a test server's own certificate
	w := netwatch.New()

	conn, err := (&tls.Dialer{Config: w.TLS(cfg)}).DialContext(t.Context(), "tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	c := w.Conn()
	if c == nil || c.TLS == nil || c.TLS.Version == "" || len(c.TLS.Chain) == 0 || own != 1 {
		t.Fatalf("conn %+v own %d", c, own)
	}
	if c.TLS.Verified {
		t.Fatal("a handshake that skipped verification must not say it verified")
	}
}

func TestWatch_Given_nil_Then_nothing_is_noted_and_nothing_breaks(t *testing.T) {
	var w *netwatch.Watch

	if w.Conn() != nil || w.TLS(nil) != nil || w.Dialer() == nil {
		t.Fatal("a nil Watch must be inert")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if w.TLS(cfg) != cfg {
		t.Fatal("a nil Watch hands the configuration back as it is")
	}
}
