// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/transport"
)

const registryUserSchema = `{"type":"record","name":"User","fields":[{"name":"id","type":"long"},{"name":"email","type":["null","string"],"default":null}]}`

// codecBroker stands in for Kafka: what is produced is read back as a consumed message, through the operation's codec,
// as the real transport does (it encodes in produce and decodes in the poller).
type codecBroker struct {
	wire []byte
	got  transport.Operation
}

func (b *codecBroker) Run(ctx context.Context, op transport.Operation) (transport.Result, error) {
	b.got = op
	res := transport.Result{}
	if op.Send != nil {
		sent := *op.Send
		wire, err := op.Codec.Encode(ctx, op.Channel, sent.Body)
		if err != nil {
			return res, &transport.CodecError{Err: err}
		}
		b.wire = wire
		sent.Direction = transport.DirectionSent
		res.Sent = &sent
	}
	if op.Receive != nil {
		body, err := op.Codec.Decode(ctx, op.Channel, b.wire)
		if err != nil {
			return res, &transport.CodecError{Err: err}
		}
		res.Received = append(res.Received, transport.Message{Direction: transport.DirectionReceived, Body: body})
	}
	return res, nil
}

func fakeUserRegistry(t *testing.T, hits *atomic.Int32, seen *atomic.Value) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if seen != nil {
			seen.Store(r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/vnd.schemaregistry.v1+json")
		switch r.URL.Path {
		case "/subjects/users-value/versions/latest":
			_, _ = w.Write([]byte(`{"subject":"users-value","version":1,"id":3,"schema":` + jsonString(registryUserSchema) + `}`))
		case "/schemas/ids/3":
			_, _ = w.Write([]byte(`{"schema":` + jsonString(registryUserSchema) + `}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error_code":40401,"message":"Subject not found."}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func jsonString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func kafkaVersion(binding ...model.KeyValue) model.RequestVersion {
	return model.RequestVersion{Async: &model.Async{
		Protocol: "kafka", Server: "kafka://broker:9092", Channel: "users",
		Send:    &model.AsyncSend{Body: model.Body{JSON: `{"id": 42, "email": "a@b.c"}`}},
		Receive: &model.AsyncReceive{}, Binding: binding,
	}}
}

func sendKafka(t *testing.T, b *codecBroker, v model.RequestVersion, user model.Settings) (SendResult, *fixture) {
	t.Helper()
	f := newFixture(t)
	f.transports = transport.Registry{"kafka": b}
	f.lookup.user = user
	r := f.addRequest("users/created", v)
	res, _ := f.send(f.input(r))
	return res, f
}

func TestSend_Kafka_Given_value_format_avro_Then_it_writes_the_wire_format_and_asserts_on_the_decoded_json(t *testing.T) {
	var hits atomic.Int32
	url := fakeUserRegistry(t, &hits, nil)
	b := &codecBroker{}
	v := kafkaVersion(model.KeyValue{Key: "value.format", Value: "avro"})
	v.Assert = []string{`body.id == 42`, `body.email == "a@b.c"`}
	v.Extract = []model.Extraction{{Name: "uid", From: "body", Path: "$.id"}}

	res, _ := sendKafka(t, b, v, model.Settings{"kafka.registry_url": url})

	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if len(b.wire) < 6 || b.wire[0] != 0 || b.wire[4] != 3 {
		t.Fatalf("wire % x: want the magic byte and schema id 3", b.wire)
	}
	if res.Record.Outputs["uid"] == nil {
		t.Fatalf("outputs %v", res.Record.Outputs)
	}
	if hits.Load() != 1 {
		t.Errorf("registry calls %d: the subject lookup also teaches the id the message names, so one call is enough", hits.Load())
	}
}

func TestSend_Kafka_Given_no_value_format_Then_the_body_goes_as_written(t *testing.T) {
	b := &codecBroker{}
	tr := &scripted{}
	f := newFixture(t)
	f.transports = transport.Registry{"kafka": tr}
	r := f.addRequest("users/plain", kafkaVersion())

	res, _ := f.send(f.input(r))

	if res.Status != StatusPassed || tr.got.Codec != nil || b.wire != nil {
		t.Fatalf("status %s diags %v codec %v", res.Status, res.Diags, tr.got.Codec)
	}
}

func TestSend_Kafka_Given_a_body_that_does_not_fit_the_schema_Then_it_says_where(t *testing.T) {
	var hits atomic.Int32
	url := fakeUserRegistry(t, &hits, nil)
	v := kafkaVersion(model.KeyValue{Key: "value.format", Value: "avro"})
	v.Async.Send.Body.JSON = `{"id": "not a number"}`

	res, _ := sendKafka(t, &codecBroker{}, v, model.Settings{"kafka.registry_url": url})

	if res.Status != StatusError || !hasCode(res.Diags, diag.CodeKafkaRegistry) || !strings.Contains(res.Diags[0].Args["detail"], "$.id") {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestSend_Kafka_Given_no_registry_Then_it_says_to_set_one(t *testing.T) {
	res, _ := sendKafka(t, &codecBroker{}, kafkaVersion(model.KeyValue{Key: "value.format", Value: "avro"}), nil)

	if res.Status != StatusError || !hasCode(res.Diags, diag.CodeKafkaRegistry) {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestSend_Kafka_Given_registry_credentials_Then_they_go_to_the_registry_masked_everywhere_else(t *testing.T) {
	var hits atomic.Int32
	var auth atomic.Value
	url := fakeUserRegistry(t, &hits, &auth)
	v := kafkaVersion(model.KeyValue{Key: "value.format", Value: "avro"}, model.KeyValue{Key: "registry.username", Value: "svc"},
		model.KeyValue{Key: "registry.password", Value: "{{secret.password}}"})

	res, _ := sendKafka(t, &codecBroker{}, v, model.Settings{"kafka.registry_url": url})

	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if got, _ := auth.Load().(string); !strings.HasPrefix(got, "Basic ") {
		t.Fatalf("Authorization %q", got)
	}
}

// Before: a registry URL named by the request was not checked, so a cloned collection could send the vault's secret to
// any host by pointing registry.url there with registry.password set to a secret.
func TestSend_Kafka_Given_a_secret_would_go_to_an_untrusted_registry_Then_it_is_refused(t *testing.T) {
	b := &codecBroker{}
	v := kafkaVersion(model.KeyValue{Key: "value.format", Value: "avro"}, model.KeyValue{Key: "registry.url", Value: "https://registry.evil.example"},
		model.KeyValue{Key: "registry.username", Value: "svc"}, model.KeyValue{Key: "registry.password", Value: "{{secret.password}}"})

	res, _ := sendKafka(t, b, v, nil)

	if res.Status != StatusError || !hasCode(res.Diags, diag.CodeSecretHost) || b.got.Codec != nil {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestSend_Kafka_Given_a_secret_header_setting_Then_it_is_rendered_from_the_vault_and_checked(t *testing.T) {
	var hits atomic.Int32
	var auth atomic.Value
	url := fakeUserRegistry(t, &hits, &auth)
	v := kafkaVersion(model.KeyValue{Key: "value.format", Value: "avro"})

	res, _ := sendKafka(t, &codecBroker{}, v, model.Settings{"kafka.registry_url": url, "kafka.registry_headers": []any{"Authorization=Bearer {{secret.password}}"}})

	if got, _ := auth.Load().(string); res.Status != StatusPassed || got != "Bearer "+secretV {
		t.Fatalf("status %s diags %v auth %q", res.Status, res.Diags, got)
	}
	if data, _ := json.Marshal(res); strings.Contains(string(data), secretV) {
		t.Fatalf("secret in result: %s", data)
	}
}
