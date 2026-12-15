// SPDX-License-Identifier: Apache-2.0

package schemareg

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const avroUser = `{"type":"record","name":"User","namespace":"app","fields":[{"name":"id","type":"long"},{"name":"email","type":["null","string"],"default":null}]}`

const protoOrder = `syntax = "proto3";
package shop;
import "common.proto";
message Ping { string note = 1; }
message Order {
  int64 id = 1;
  string sku = 2;
  repeated string tags = 3;
  common.Money total = 4;
  message Line { int32 qty = 1; }
  Line line = 5;
}`

const protoCommon = `syntax = "proto3";
package common;
message Money { int64 cents = 1; string currency = 2; }`

// fakeRegistry answers like a Confluent Schema Registry: schemas by id, subjects with a latest version, references.
func fakeRegistry(t *testing.T, hits *atomic.Int32, wantAuth string) *httptest.Server {
	t.Helper()
	docs := map[string]any{
		"/schemas/ids/1": map[string]any{"schema": avroUser},
		"/schemas/ids/2": map[string]any{"schemaType": "PROTOBUF", "schema": protoOrder,
			"references": []map[string]any{{"name": "common.proto", "subject": "common", "version": 3}}},
		"/subjects/users-value/versions/latest":  map[string]any{"subject": "users-value", "version": 4, "id": 1, "schema": avroUser},
		"/subjects/orders-value/versions/latest": map[string]any{"subject": "orders-value", "version": 1, "id": 2, "schemaType": "PROTOBUF", "schema": protoOrder, "references": []map[string]any{{"name": "common.proto", "subject": "common", "version": 3}}},
		"/subjects/common/versions/3":            map[string]any{"subject": "common", "version": 3, "id": 9, "schemaType": "PROTOBUF", "schema": protoCommon},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if wantAuth != "" && r.Header.Get("Authorization") != wantAuth {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error_code":40101,"message":"Unauthorized"}`))
			return
		}
		doc, ok := docs[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error_code":40403,"message":"Schema not found"}`))
			return
		}
		w.Header().Set("Content-Type", "application/vnd.schemaregistry.v1+json")
		_ = json.NewEncoder(w).Encode(doc)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newClient(t *testing.T, url string, h http.Header) *Client {
	t.Helper()
	c, err := New(Config{URL: url, Header: h})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestWire_should_frame_with_a_magic_byte_and_a_big_endian_id(t *testing.T) {
	got := Frame(258, []byte("x"))

	id, payload, err := Unframe(got)

	if got[0] != 0 || got[1] != 0 || got[2] != 0 || got[3] != 1 || got[4] != 2 || err != nil || id != 258 || string(payload) != "x" {
		t.Fatalf("got % x, %d, %q, %v", got, id, payload, err)
	}
	if _, _, err := Unframe([]byte("plain text")); err == nil {
		t.Fatal("text is not framed")
	}
}

func TestWire_should_round_trip_avro_through_the_registry(t *testing.T) {
	var hits atomic.Int32
	srv := fakeRegistry(t, &hits, "")
	w := NewWire(newClient(t, srv.URL, nil), WireOptions{Format: "avro"})

	wire, err := w.Encode(context.Background(), "users", []byte(`{"id": 7, "email": "a@b.c"}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := w.Decode(context.Background(), "users", wire)

	if err != nil || wire[0] != 0 || wire[4] != 1 {
		t.Fatalf("wire % x, %v", wire, err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	if m["id"] != float64(7) || m["email"] != "a@b.c" {
		t.Fatalf("got %s", out)
	}
}

func TestWire_should_round_trip_protobuf_with_references_and_message_indexes(t *testing.T) {
	var hits atomic.Int32
	srv := fakeRegistry(t, &hits, "")
	w := NewWire(newClient(t, srv.URL, nil), WireOptions{Format: "protobuf", Subject: "orders-value", Message: "shop.Order"})

	wire, err := w.Encode(context.Background(), "orders", []byte(`{"id": "5", "sku": "A1", "tags": ["x"], "total": {"cents": "250", "currency": "EUR"}, "line": {"qty": 3}}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := w.Decode(context.Background(), "orders", wire)

	// Order is the second message of the file: the index array is [1], written as count 1 then index 1 (zigzag 2 and 2).
	if err != nil || wire[5] != 2 || wire[6] != 2 {
		t.Fatalf("wire % x, %v", wire, err)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	total := m["total"].(map[string]any)
	if m["sku"] != "A1" || total["currency"] != "EUR" || total["cents"] != "250" || m["line"].(map[string]any)["qty"] != float64(3) {
		t.Fatalf("got %s", out)
	}
}

func TestWire_should_write_the_first_message_as_a_single_zero_index_byte(t *testing.T) {
	var hits atomic.Int32
	srv := fakeRegistry(t, &hits, "")
	w := NewWire(newClient(t, srv.URL, nil), WireOptions{Subject: "orders-value"})

	wire, err := w.Encode(context.Background(), "orders", []byte(`{"note": "hi"}`))
	out, derr := w.Decode(context.Background(), "orders", wire)

	if err != nil || derr != nil || wire[5] != 0 || !strings.Contains(string(out), `"note":"hi"`) {
		t.Fatalf("wire % x, %s, %v %v", wire, out, err, derr)
	}
}

func TestClient_should_ask_the_registry_once_per_schema(t *testing.T) {
	var hits atomic.Int32
	srv := fakeRegistry(t, &hits, "")
	c := newClient(t, srv.URL, nil)
	w := NewWire(c, WireOptions{})

	for range 3 {
		wire, err := w.Encode(context.Background(), "users", []byte(`{"id": 1}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Decode(context.Background(), "users", wire); err != nil {
			t.Fatal(err)
		}
	}

	// One call for the subject; the id is then known from it.
	if hits.Load() != 1 || c.Calls() != 1 {
		t.Fatalf("registry hit %d times", hits.Load())
	}
}

func TestClient_should_send_its_headers_and_report_the_registry_error(t *testing.T) {
	var hits atomic.Int32
	srv := fakeRegistry(t, &hits, "Basic dTpw")
	good := newClient(t, srv.URL, http.Header{"Authorization": {"Basic dTpw"}})
	bad := newClient(t, srv.URL, nil)

	_, okErr := good.ByID(context.Background(), 1)
	_, authErr := bad.ByID(context.Background(), 1)
	_, missing := good.ByID(context.Background(), 99)

	if okErr != nil || authErr == nil || !strings.Contains(authErr.Error(), "Unauthorized") || missing == nil || !strings.Contains(missing.Error(), "Schema not found") {
		t.Fatalf("%v / %v / %v", okErr, authErr, missing)
	}
}

func TestWire_should_explain_a_message_that_does_not_fit(t *testing.T) {
	var hits atomic.Int32
	srv := fakeRegistry(t, &hits, "")
	avroWire := NewWire(newClient(t, srv.URL, nil), WireOptions{Format: "protobuf"})
	plain := NewWire(newClient(t, srv.URL, nil), WireOptions{})

	_, wrongType := avroWire.Encode(context.Background(), "users", []byte(`{"id": 1}`))
	_, unframed := plain.Decode(context.Background(), "users", []byte(`{"id": 1}`))
	_, badField := plain.Encode(context.Background(), "users", []byte(`{"id": "no"}`))

	for _, err := range []error{wrongType, unframed, badField} {
		if err == nil {
			t.Fatal("expected errors")
		}
	}
	if !strings.Contains(wrongType.Error(), "value.format") || !strings.Contains(badField.Error(), "$.id") {
		t.Fatalf("%v / %v", wrongType, badField)
	}
}

func TestNew_should_refuse_an_address_that_is_not_http(t *testing.T) {
	if _, err := New(Config{URL: "ftp://x"}); err == nil {
		t.Fatal("no error")
	}
}
