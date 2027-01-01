// SPDX-License-Identifier: Apache-2.0

package yamlcodec

import (
	"reflect"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func TestManifest_should_read_and_write_its_destinations_in_order_without_a_secret_value(t *testing.T) {
	// Arrange
	c := newCodec()
	src := []byte(`format: 1
id: 01J9Z8K3M4N5P6Q7R8S9T0VWXY
destinations:
  - name: team
    kind: slack
    url: "{{secret.slack_hook}}"
  - name: oncall
    kind: pagerduty
    key: "{{secret.pd_key}}"
    severity: critical
  - name: run-log
    description: One row per run
    kind: request
    request: reports/log-run
  - name: own
    kind: webhook
    url: https://hooks.example/any
    headers:
      Authorization: Bearer {{secret.hook_token}}
      X-Source: flowi
`)

	// Act
	m, diags := c.DecodeManifest("flowi.yaml", src)
	out, err := c.EncodeManifest(m)

	// Assert
	requireNoDiagnostics(t, diags)
	want := []model.Destination{
		{Name: "team", Kind: model.DestSlack, URL: "{{secret.slack_hook}}"},
		{Name: "oncall", Kind: model.DestPagerDuty, Key: "{{secret.pd_key}}", Severity: model.SeverityCritical},
		{Name: "run-log", Description: "One row per run", Kind: model.DestRequest, Request: "reports/log-run"},
		{Name: "own", Kind: model.DestWebhook, URL: "https://hooks.example/any", Headers: []model.KeyValue{
			{Key: "Authorization", Value: "Bearer {{secret.hook_token}}"}, {Key: "X-Source", Value: "flowi"},
		}},
	}
	if !reflect.DeepEqual(m.Destinations, want) {
		t.Fatalf("got %+v", m.Destinations)
	}
	if err != nil || string(out) != string(src) {
		t.Fatalf("round trip:\n%s\n%v", out, err)
	}
}

func TestManifest_Given_no_destinations_Then_none_are_written(t *testing.T) {
	c := newCodec()

	out, err := c.EncodeManifest(model.Manifest{Format: 1, Meta: model.Meta{ID: "01J9Z8K3M4N5P6Q7R8S9T0VWXY"}})

	if err != nil || strings.Contains(string(out), "destinations") {
		t.Fatalf("%q %v", out, err)
	}
}

func TestManifest_Given_a_destination_with_an_unknown_key_Then_it_is_reported(t *testing.T) {
	// Before: a typo such as "webhook:" for "url:" would have been ignored and the destination left without an address.
	c := newCodec()

	_, diags := c.DecodeManifest("flowi.yaml", []byte("format: 1\nid: 01J9Z8K3M4N5P6Q7R8S9T0VWXY\ndestinations:\n  - name: team\n    kind: slack\n    webhook: x\n"))

	if len(diags) == 0 || diags[0].Code != diag.CodeYAMLUnknownKey {
		t.Fatalf("got %v", diags)
	}
}
