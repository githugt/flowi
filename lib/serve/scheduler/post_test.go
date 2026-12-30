// SPDX-License-Identifier: Apache-2.0

package scheduler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestHTTPPost_Given_a_receiver_that_accepts_Then_the_body_goes_as_json_and_there_is_no_error(t *testing.T) {
	// Arrange
	var gotType, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotType, gotBody = r.Header.Get("Content-Type"), string(data)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	// Act
	err := httpPost(t.Context(), srv.URL+"/hook", []byte(`{"text":"hi"}`))

	// Assert
	if err != nil || gotType != "application/json" || gotBody != `{"text":"hi"}` {
		t.Fatalf("err %v, content type %q, body %q", err, gotType, gotBody)
	}
}

func TestHTTPPost_Given_a_receiver_that_refuses_Then_the_status_is_the_error(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusInternalServerError) }))
	defer srv.Close()

	// Act
	err := httpPost(t.Context(), srv.URL, []byte(`{}`))

	// Assert
	if err == nil || !strings.Contains(err.Error(), "the receiver answered 500") {
		t.Fatalf("err %v", err)
	}
}

func TestHTTPPost_Given_a_redirect_Then_it_is_not_followed_and_counts_as_a_failure(t *testing.T) {
	// Arrange: an alert address that redirects must not make Flowi call somewhere else with the run's text.
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	// Act
	err := httpPost(t.Context(), srv.URL, []byte(`{}`))

	// Assert
	if err == nil || !strings.Contains(err.Error(), "307") || elsewhere.Load() != 0 {
		t.Fatalf("err %v, the redirect target was called %d times", err, elsewhere.Load())
	}
}

func TestHTTPPost_Given_an_address_nobody_listens_on_Then_the_error_does_not_repeat_the_address_and_its_token(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	addr := srv.URL + "/services/SECRET-TOKEN"
	srv.Close()

	// Act
	err := httpPost(t.Context(), addr, []byte(`{}`))

	// Assert
	if err == nil || strings.Contains(err.Error(), "SECRET-TOKEN") || strings.Contains(err.Error(), "/services") {
		t.Fatalf("err %v", err)
	}
}

func TestHTTPPost_Given_a_cancelled_context_or_an_unusable_address_Then_it_fails_at_once(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	cancelled := httpPost(ctx, srv.URL, []byte(`{}`))
	unusable := httpPost(t.Context(), "http://bad host/\x7f", []byte(`{}`))

	// Assert
	if cancelled == nil {
		t.Error("a cancelled run still sent its alert")
	}
	if unusable == nil || unusable.Error() != "the address could not be used" {
		t.Errorf("an address that is not a URL: %v", unusable)
	}
}
