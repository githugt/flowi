// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: a webhook could only be given an address, so a receiver that asks for a token or a key could not be used
// without writing a request for it.
func TestDestinations_Given_a_webhook_with_headers_When_tested_Then_they_are_sent_with_the_secret_read(t *testing.T) {
	isolateTempDir(t)
	got := make(chan http.Header, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got <- r.Header.Clone() }))
	t.Cleanup(srv.Close)
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	want := []model.Destination{{Name: "own", Kind: model.DestWebhook, URL: srv.URL, Headers: []model.KeyValue{
		{Key: "Authorization", Value: "Bearer {{secret.password}}"}, {Key: "X-Source", Value: "flowi"},
	}}}
	if err := w.Collections().SetDestinations(collection, want, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	saved, err := w.Collections().Destinations(collection)
	if err != nil || !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	sent, err := w.Sending().TestDestination(context.Background(), collection, "own", "local")

	if err != nil || !sent.Sent {
		t.Fatalf("test %+v, %v", sent, err)
	}
	if h := <-got; h.Get("Authorization") != "Bearer demo" || h.Get("X-Source") != "flowi" || h.Get("Content-Type") != "application/json" {
		t.Errorf("headers %v", h)
	}
}
