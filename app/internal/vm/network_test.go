// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

// netNow is the moment the certificates' days are counted from.
func netNow() time.Time { return time.Date(2026, 12, 15, 4, 0, 0, 0, time.UTC) }

func tlsRecord() *engine.Network {
	return &engine.Network{
		Host: "api.example.test", Addrs: []string{"203.0.113.7", "2001:db8::7"}, Remote: "203.0.113.7:443", Local: "192.0.2.10:50000", Wrote: 30 * time.Millisecond,
		TLS: &engine.TLSRecord{Version: "TLS 1.3", Cipher: "TLS_AES_128_GCM_SHA256", ALPN: "h2", ServerName: "api.example.test", Verified: true, Chain: []engine.CertRecord{
			{Subject: "CN=*.example.test", Issuer: "C=US, O=Some CA, CN=CA One", NotBefore: netNow().AddDate(0, 0, -10), NotAfter: netNow().AddDate(0, 0, 81), Key: "EC P-256", Names: []string{"*.example.test"}},
			{Subject: "C=US, O=Some CA, CN=CA One", Issuer: "CN=Root", NotAfter: netNow().AddDate(2, 0, 0)},
			{Subject: "CN=Root", Issuer: "CN=Root", NotAfter: netNow().AddDate(9, 0, 0)},
		}},
	}
}

func httpRecord() *engine.Record {
	return &engine.Record{
		Status: 200, Proto: "HTTP/2.0", Request: engine.SentRequest{Method: "GET", URL: "https://api.example.test/v1/items?x=1"},
		Body:    engine.Body{Size: 3400, RawSize: 1200, Encoding: "gzip"},
		Timings: engine.Timings{DNS: 12 * time.Millisecond, Connect: 20 * time.Millisecond, TLS: 40 * time.Millisecond, TTFB: 180 * time.Millisecond, Total: 200 * time.Millisecond},
		Network: tlsRecord(), Attempts: []engine.AttemptRecord{{Status: 200}},
	}
}

func stages(v vm.NetworkView) []string {
	var out []string
	for _, s := range v.Steps {
		out = append(out, s.Stage)
	}
	return out
}

func section(v vm.NetworkView, id string) *vm.NetSection {
	for i := range v.Sections {
		if v.Sections[i].ID == id {
			return &v.Sections[i]
		}
	}
	return nil
}

func fact(s *vm.NetSection, label string) *vm.NetFact {
	if s == nil {
		return nil
	}
	for i := range s.Facts {
		if s.Facts[i].Label == label {
			return &s.Facts[i]
		}
	}
	return nil
}

func TestNetworkOf_Given_an_HTTPS_response_Then_the_story_runs_from_the_lookup_to_the_response_and_the_facts_explain_it(t *testing.T) {
	v := vm.NetworkOf(httpRecord(), netNow())

	if got, want := stages(v), []string{"lookup", "connect", "tls", "request", "wait", "response"}; !slices.Equal(got, want) {
		t.Fatalf("steps %v, want %v", got, want)
	}
	if v.Kind != "http" || v.Headline != "HTTP/2 over TLS 1.3 · 203.0.113.7:443" || v.Tone != vm.NetOK {
		t.Fatalf("kind %q headline %q tone %q", v.Kind, v.Headline, v.Tone)
	}
	if f := fact(section(v, "route"), "Resolved to"); f == nil || f.Value != "203.0.113.7" || !slices.Equal(f.More, []string{"2001:db8::7"}) {
		t.Fatalf("resolved %+v", f)
	}
	if f := fact(section(v, "security"), "Trust"); f == nil || f.Tone != vm.NetOK {
		t.Fatalf("trust %+v", f)
	}
	if f := fact(section(v, "transfer"), "Compression"); f == nil || f.Tone != vm.NetOK {
		t.Fatalf("compression %+v", f)
	}
	if len(v.Certs) != 3 || v.Certs[0].Role != "Server" || v.Certs[1].Role != "Intermediate" || v.Certs[2].Role != "Root" {
		t.Fatalf("chain %+v", v.Certs)
	}
	if c := v.Certs[0]; c.Subject != "*.example.test" || c.Issuer != "CA One" || c.Expiry != "expires in 81 days" {
		t.Fatalf("leaf %+v", c)
	}
}

func TestNetworkOf_Given_a_reused_connection_Then_there_is_no_lookup_connect_or_handshake_step(t *testing.T) {
	rec := httpRecord()
	rec.Network.Reused = true
	rec.Timings.DNS, rec.Timings.Connect, rec.Timings.TLS = 0, 0, 0

	v := vm.NetworkOf(rec, netNow())

	if got, want := stages(v), []string{"connect", "request", "wait", "response"}; !slices.Equal(got, want) {
		t.Fatalf("steps %v, want %v", got, want)
	}
	if v.Steps[0].Title != "Reused an open connection" {
		t.Fatalf("first step %+v", v.Steps[0])
	}
}

func TestNetworkOf_Given_plain_HTTP_Then_security_warns_that_nothing_is_encrypted(t *testing.T) {
	rec := httpRecord()
	rec.Request.URL = "http://api.example.test/"
	rec.Network.TLS = nil

	v := vm.NetworkOf(rec, netNow())

	if f := fact(section(v, "security"), "Encryption"); f == nil || f.Tone != vm.NetWarn || v.Tone != vm.NetWarn {
		t.Fatalf("encryption %+v tone %q", f, v.Tone)
	}
	if len(v.Certs) != 0 {
		t.Fatalf("certs %+v", v.Certs)
	}
}

func TestNetworkOf_Given_an_expired_and_a_nearly_expired_certificate_Then_they_are_bad_and_warn(t *testing.T) {
	rec := httpRecord()
	rec.Network.TLS.Chain[0].NotAfter = netNow().AddDate(0, 0, -3)
	rec.Network.TLS.Chain[1].NotAfter = netNow().AddDate(0, 0, 5)

	v := vm.NetworkOf(rec, netNow())

	if c := v.Certs[0]; c.Tone != vm.NetBad || c.Expiry != "expired 3 days ago" {
		t.Fatalf("leaf %+v", c)
	}
	if c := v.Certs[1]; c.Tone != vm.NetWarn || c.Expiry != "expires in 5 days" {
		t.Fatalf("intermediate %+v", c)
	}
}

func TestNetworkOf_Given_redirects_and_a_retry_Then_each_is_a_step_and_a_credential_forwarded_warns(t *testing.T) {
	rec := httpRecord()
	rec.Redirects = []engine.Hop{{Status: 301, URL: "https://a.test/", Location: "https://b.test/", Forwarded: []string{"Authorization"}}}
	rec.Attempts = []engine.AttemptRecord{{Error: "timed out after 5s", Duration: 5 * time.Second, Wait: time.Second}, {Status: 200}}

	v := vm.NetworkOf(rec, netNow())

	if got := stages(v)[:2]; !slices.Equal(got, []string{"attempt", "redirect"}) {
		t.Fatalf("steps %v", stages(v))
	}
	if s := v.Steps[1]; s.Tone != vm.NetWarn {
		t.Fatalf("redirect %+v", s)
	}
	if f := fact(section(v, "connection"), "Attempts"); f == nil || f.Value != "2 attempts" || f.Tone != vm.NetWarn {
		t.Fatalf("attempts %+v", f)
	}
}

func TestNetworkOf_Given_a_server_error_Then_the_response_step_and_the_whole_tab_are_bad(t *testing.T) {
	rec := httpRecord()
	rec.Status = 503

	v := vm.NetworkOf(rec, netNow())

	if last := v.Steps[len(v.Steps)-1]; last.Tone != vm.NetBad || v.Tone != vm.NetBad {
		t.Fatalf("last %+v tone %q", last, v.Tone)
	}
}

func TestNetworkOf_Given_a_response_with_no_connection_of_ours_Then_it_says_so_and_invents_nothing(t *testing.T) {
	rec := httpRecord()
	rec.Network = nil

	v := vm.NetworkOf(rec, netNow())

	if v.Note == "" || section(v, "route") != nil || section(v, "security") != nil {
		t.Fatalf("note %q sections %+v", v.Note, v.Sections)
	}
}

func TestNetworkOf_Given_a_gRPC_call_Then_it_shows_the_route_the_handshake_and_the_status(t *testing.T) {
	rec := &engine.Record{
		Kind: engine.KindGRPC, Request: engine.SentRequest{Method: "GRPC", URL: "grpcs://orders.example.test:443/shop.Orders/Get"},
		GRPCCode: "NOT_FOUND", GRPCMessage: "no such order", Network: tlsRecord(),
		Timings:  engine.Timings{Connect: 25 * time.Millisecond, TLS: 15 * time.Millisecond, Total: 90 * time.Millisecond},
		Messages: []engine.RecordMessage{{Direction: "sent"}},
	}

	v := vm.NetworkOf(rec, netNow())

	if v.Kind != "grpc" || v.Tone != vm.NetBad {
		t.Fatalf("kind %q tone %q", v.Kind, v.Tone)
	}
	if f := fact(section(v, "call"), "Method"); f == nil || f.Value != "/shop.Orders/Get" {
		t.Fatalf("method %+v", f)
	}
	if f := fact(section(v, "call"), "Status"); f == nil || f.Tone != vm.NetBad {
		t.Fatalf("status %+v", f)
	}
	if f := fact(section(v, "route"), "Server"); f == nil || f.Value != "orders.example.test:443" {
		t.Fatalf("server %+v", f)
	}
	if len(v.Certs) != 3 {
		t.Fatalf("chain %+v", v.Certs)
	}
}

func TestNetworkOf_Given_a_plaintext_gRPC_call_Then_security_warns(t *testing.T) {
	rec := &engine.Record{Kind: engine.KindGRPC, GRPCCode: "OK", Request: engine.SentRequest{Method: "GRPC", URL: "grpc://localhost:50051/a.B/C"},
		Network: &engine.Network{Remote: "127.0.0.1:50051", Local: "127.0.0.1:40000"}}

	v := vm.NetworkOf(rec, netNow())

	if f := fact(section(v, "security"), "Encryption"); f == nil || f.Tone != vm.NetWarn {
		t.Fatalf("encryption %+v", f)
	}
}

func TestNetworkOf_Given_a_message_request_Then_it_counts_traffic_by_direction_and_the_outcome_sets_the_tone(t *testing.T) {
	at := netNow()
	rec := &engine.Record{
		Kind: engine.KindAsync, Outcome: engine.OutcomeTimeout, Request: engine.SentRequest{Method: "MQTT", URL: "mqtt://broker.example.test:1883/sensors"},
		Timings: engine.Timings{Total: 3 * time.Second},
		Messages: []engine.RecordMessage{
			{Direction: "sent", At: at, Body: engine.Body{Size: 10}},
			{Direction: "received", At: at.Add(time.Second), Body: engine.Body{Size: 2000}},
			{Direction: "received", At: at.Add(2 * time.Second), Body: engine.Body{Size: 1000}},
		},
	}

	v := vm.NetworkOf(rec, netNow())

	if v.Kind != "async" || v.Tone != vm.NetBad {
		t.Fatalf("kind %q tone %q", v.Kind, v.Tone)
	}
	if f := fact(section(v, "traffic"), "Received"); f == nil || f.Value != "2 messages · 3.0 KB" {
		t.Fatalf("received %+v", f)
	}
	if v.Note == "" {
		t.Fatal("it should say what it does not record")
	}
}

func TestNetworkOf_Given_a_database_query_and_a_data_file_Then_each_is_told_apart(t *testing.T) {
	db := &engine.Record{Kind: engine.KindDataset, Proto: "postgres", Request: engine.SentRequest{Method: "POSTGRES", URL: "postgres://db.example.test/shop"},
		Timings: engine.Timings{Total: 8 * time.Millisecond}, Body: engine.Body{JSON: map[string]any{"row_count": 2, "truncated": true, "rows": []any{1, 2}}, Size: 40}}
	file := &engine.Record{Kind: engine.KindDataset, Proto: "csv", Request: engine.SentRequest{Method: "CSV", URL: "data/items.csv"}, Timings: engine.Timings{Total: time.Millisecond}}

	dv, fv := vm.NetworkOf(db, netNow()), vm.NetworkOf(file, netNow())

	if dv.Kind != "db" || fv.Kind != "file" {
		t.Fatalf("kinds %q %q", dv.Kind, fv.Kind)
	}
	if f := fact(section(dv, "result"), "Limit"); f == nil || f.Tone != vm.NetWarn {
		t.Fatalf("limit %+v", f)
	}
	if dv.Note == "" || fv.Note != "" {
		t.Fatalf("notes %q %q", dv.Note, fv.Note)
	}
}

func TestNetworkOf_Given_no_record_Then_the_view_is_empty_but_never_null(t *testing.T) {
	v := vm.NetworkOf(nil, netNow())

	if v.Steps == nil || v.Sections == nil || v.Certs == nil || v.Kind != "" {
		t.Fatalf("%+v", v)
	}
}

func TestNetworkOf_Given_a_message_run_that_failed_before_any_message_Then_it_does_not_say_it_connected(t *testing.T) {
	rec := &engine.Record{Kind: engine.KindAsync, Outcome: engine.OutcomeError, Request: engine.SentRequest{Method: "NATS", URL: "nats://gone.example.test:4222"},
		Attempts: []engine.AttemptRecord{{Error: "connection refused"}}}

	v := vm.NetworkOf(rec, netNow())

	if s := v.Steps[0]; s.Title != "Could not connect" || s.Tone != vm.NetBad || s.Detail != "nats://gone.example.test:4222 · connection refused" {
		t.Fatalf("first step %+v", s)
	}
}

func TestNetworkOf_Given_a_watched_plaintext_message_run_Then_it_shows_the_address_and_warns_it_was_not_encrypted_and_drops_the_note(t *testing.T) {
	rec := &engine.Record{Kind: engine.KindAsync, Outcome: engine.OutcomeOK, Request: engine.SentRequest{Method: "MQTT", URL: "mqtt://broker.example.test:1883/t"},
		Timings: engine.Timings{Connect: 9 * time.Millisecond, Total: time.Second},
		Network: &engine.Network{Remote: "198.51.100.5:1883", Local: "192.0.2.10:41000"}}

	v := vm.NetworkOf(rec, netNow())

	if v.Steps[0].Title != "Connected" || v.Steps[0].Detail != "to 198.51.100.5:1883" || v.Steps[0].Took != "9 ms" {
		t.Fatalf("first step %+v", v.Steps[0])
	}
	if f := fact(section(v, "security"), "Encryption"); f == nil || f.Tone != vm.NetWarn {
		t.Fatalf("encryption %+v", f)
	}
	if f := fact(section(v, "route"), "Connected to"); f == nil || f.Value != "198.51.100.5:1883" {
		t.Fatalf("route %+v", f)
	}
	if v.Note != "" || v.Headline != "MQTT · 198.51.100.5:1883" {
		t.Fatalf("note %q headline %q", v.Note, v.Headline)
	}
}

func TestNetworkOf_Given_a_watched_TLS_message_run_Then_the_handshake_and_the_chain_are_shown(t *testing.T) {
	rec := &engine.Record{Kind: engine.KindAsync, Outcome: engine.OutcomeOK, Request: engine.SentRequest{Method: "NATS", URL: "tls://n.example.test:4222"}, Network: tlsRecord()}

	v := vm.NetworkOf(rec, netNow())

	if got := stages(v)[:2]; !slices.Equal(got, []string{"connect", "tls"}) {
		t.Fatalf("steps %v", stages(v))
	}
	if f := fact(section(v, "security"), "Trust"); f == nil || f.Tone != vm.NetOK || len(v.Certs) != 3 || v.Headline != "NATS over TLS 1.3 · 203.0.113.7:443" {
		t.Fatalf("trust %+v certs %d headline %q", f, len(v.Certs), v.Headline)
	}
}

func TestNetworkOf_Given_a_watched_database_query_and_a_local_SQLite_file_Then_the_first_has_a_route_and_neither_has_a_note(t *testing.T) {
	db := &engine.Record{Kind: engine.KindDataset, Proto: "postgres", Request: engine.SentRequest{URL: "postgres://db.example.test/shop"},
		Network: &engine.Network{Remote: "198.51.100.9:5432", Local: "192.0.2.10:42000"}}
	lite := &engine.Record{Kind: engine.KindDataset, Proto: "sqlite", Request: engine.SentRequest{URL: "data/app.db"}}

	dv, lv := vm.NetworkOf(db, netNow()), vm.NetworkOf(lite, netNow())

	if f := fact(section(dv, "route"), "Connected to"); f == nil || dv.Note != "" || section(dv, "security") == nil {
		t.Fatalf("db route %+v note %q", f, dv.Note)
	}
	if lv.Note != "" {
		t.Fatalf("a local file has no network to apologise for: %q", lv.Note)
	}
}
