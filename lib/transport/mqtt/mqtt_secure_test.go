// SPDX-License-Identifier: Apache-2.0

package mqtt_test

import (
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/mqtt"
)

// testTLS is a certificate for 127.0.0.1 (the one httptest makes) and the settings a client trusts it with.
func testTLS(t *testing.T) (server *tls.Config, client *tls.Config) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return &tls.Config{Certificates: srv.TLS.Certificates, MinVersion: tls.VersionTLS12}, &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
}

func newServer(t *testing.T) *mochi.Server {
	t.Helper()
	srv := mochi.New(&mochi.Options{InlineClient: true, Logger: slog.New(slog.DiscardHandler)})
	_ = srv.AddHook(new(auth.AllowHook), nil)
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

// serve starts the listeners added so far.
func serve(srv *mochi.Server) { go func() { _ = srv.Serve() }() }

// waitListening returns once addr accepts connections: a WebSocket listener opens its socket when it starts serving.
func waitListening(t *testing.T, addr string) {
	t.Helper()
	for {
		c, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
		if err == nil {
			_ = c.Close()
			return
		}
		select {
		case <-t.Context().Done():
			t.Fatalf("nothing listens on %s", addr)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestRun_Given_a_broker_with_TLS_When_the_client_trusts_its_certificate_Then_a_message_goes_through_and_comes_back(t *testing.T) {
	// Arrange
	serverTLS, clientTLS := testTLS(t)
	srv := newServer(t)
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.AddListener(&listener{id: "tls", ln: tls.NewListener(ln, serverTLS)}); err != nil {
		t.Fatal(err)
	}
	serve(srv)
	if err := srv.Publish("secure/topic", []byte("kept"), true, 1); err != nil {
		t.Fatal(err)
	}
	op := transport.Operation{Server: "mqtts://" + ln.Addr().String(), Channel: "secure/topic", TLS: clientTLS, Receive: &transport.Receive{Timeout: 5 * time.Second}}

	// Act
	res, err := mqtt.New().Run(t.Context(), op)

	// Assert
	if err != nil || len(res.Received) != 1 || string(res.Received[0].Body) != "kept" {
		t.Fatalf("err %v received %+v", err, res.Received)
	}
}

func TestRun_Given_a_broker_with_TLS_When_the_client_does_not_trust_its_certificate_Then_the_connection_fails_naming_the_address(t *testing.T) {
	// Arrange
	serverTLS, _ := testTLS(t)
	srv := newServer(t)
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.AddListener(&listener{id: "tls", ln: tls.NewListener(ln, serverTLS)}); err != nil {
		t.Fatal(err)
	}
	serve(srv)
	op := transport.Operation{Server: "mqtts://" + ln.Addr().String(), Channel: "t", Send: &transport.Message{Body: []byte("x")}}

	// Act
	_, err = mqtt.New().Run(t.Context(), op)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "connecting to "+ln.Addr().String()) || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("err %v", err)
	}
}

func TestRun_Given_a_broker_over_WebSocket_When_sending_and_receiving_Then_the_message_is_published_and_a_retained_one_is_read(t *testing.T) {
	// Arrange
	srv := newServer(t)
	free, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := free.Addr().String()
	_ = free.Close() // the WebSocket listener opens its own socket on this port
	if err := srv.AddListener(listeners.NewWebsocket(listeners.Config{ID: "ws", Address: addr})); err != nil {
		t.Fatal(err)
	}
	serve(srv)
	waitListening(t, addr)
	got := make(chan string, 1)
	if err := srv.Subscribe("ws/in", 1, func(_ *mochi.Client, _ packets.Subscription, pk packets.Packet) { got <- string(pk.Payload) }); err != nil {
		t.Fatal(err)
	}
	if err := srv.Publish("ws/out", []byte("retained"), true, 1); err != nil {
		t.Fatal(err)
	}
	send := transport.Operation{Server: "ws://" + addr, Channel: "ws/in", Send: &transport.Message{Body: []byte("hello")}}
	receive := transport.Operation{Server: "ws://" + addr, Channel: "ws/out", Receive: &transport.Receive{Timeout: 5 * time.Second}}

	// Act
	sent, sendErr := mqtt.New().Run(t.Context(), send)
	read, readErr := mqtt.New().Run(t.Context(), receive)

	// Assert
	if sendErr != nil || sent.Sent == nil || readErr != nil {
		t.Fatalf("send %v, receive %v", sendErr, readErr)
	}
	if !slices.Equal([]string{<-got}, []string{"hello"}) || len(read.Received) != 1 || string(read.Received[0].Body) != "retained" {
		t.Fatalf("received %+v", read.Received)
	}
}
