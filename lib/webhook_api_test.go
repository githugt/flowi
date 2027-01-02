// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/webhook"
)

// Before: n/a. Flowi could not sign a webhook with a stored secret.

func TestSendingSendWebhook_Given_a_stored_secret_When_sent_Then_the_receiver_accepts_the_genuine_event(t *testing.T) {
	// Arrange
	ws := demoWorkspace(t)
	key := webhook.Key{Style: webhook.GitHub, Secret: "demo"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if check, _ := key.Verify(r.Header, body, time.Now()); check.Verdict != webhook.Verified {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	target := WebhookTarget{Env: "local", Address: srv.URL + "/hooks", Style: webhook.GitHub, Secret: "password"}

	// Act
	names, err := ws.Sending().WebhookSecrets("local")
	if err != nil {
		t.Fatal(err)
	}
	sent, err := ws.Sending().SendWebhook(context.Background(), target, []byte(`{"a":1}`), []webhook.Kind{webhook.WrongSecret})
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	if !slices.Contains(names, "password") {
		t.Errorf("names %q", names)
	}
	if len(sent.Deliveries) != 2 || sent.Deliveries[0].Outcome != webhook.Accepted || sent.Deliveries[1].Outcome != webhook.Refused {
		t.Errorf("sent %+v", sent)
	}
}

func TestSendingSendWebhook_Given_a_secret_without_a_value_Then_nothing_is_sent(t *testing.T) {
	// Arrange
	ws := demoWorkspace(t)
	if err := ws.Secrets().Unset("local", "password"); err != nil {
		t.Fatal(err)
	}
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer srv.Close()

	// Act
	_, err := ws.Sending().SendWebhook(context.Background(), WebhookTarget{Env: "local", Address: srv.URL, Style: webhook.GitHub, Secret: "password"}, nil, nil)
	_, injected := ws.Sending().SendWebhook(context.Background(), WebhookTarget{Env: "local", Address: srv.URL, Style: webhook.GitHub, Secret: "a}} {{env.base_url"}, nil, nil)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "password") || injected == nil || called {
		t.Errorf("err %v, injected %v, called %v", err, injected, called)
	}
}

func TestSendingNewWebhookRequest_Given_a_received_webhook_Then_it_is_kept_without_credential_headers(t *testing.T) {
	// Arrange
	ws := demoWorkspace(t)
	got := webhook.Received{Method: http.MethodPost, Header: http.Header{"X-Github-Event": {"push"}, "Authorization": {"Bearer abc123"}, "Content-Length": {"7"}}, Body: []byte(`{"a":1}`)}

	// Act
	target, err := ws.Sending().NewWebhookRequest("http://127.0.0.1:8530/hook", got)
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := ws.requestFor(target)
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	v := r.Versions[0]
	if v.Method != http.MethodPost || v.Body.JSON != `{"a":1}` || len(v.Headers) != 1 || v.Headers[0].Key != "X-Github-Event" {
		t.Errorf("version %+v", v)
	}
}
