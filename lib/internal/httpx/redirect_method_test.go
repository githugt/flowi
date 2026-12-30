// SPDX-License-Identifier: Apache-2.0

package httpx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestClient_Given_a_redirect_of_each_kind_When_a_POST_with_a_body_follows_it_Then_the_method_and_body_are_what_the_status_means(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/r/")); err == nil {
			http.Redirect(w, r, "/final", code)
			return
		}
		data, _ := io.ReadAll(r.Body)
		_, _ = w.Write([]byte(r.Method + " " + string(data)))
	}))
	defer srv.Close()
	tests := []struct {
		status int
		want   string
	}{
		{http.StatusMovedPermanently, "GET "}, // 301, 302 and 303 turn a POST into a GET without the body
		{http.StatusFound, "GET "},
		{http.StatusSeeOther, "GET "},
		{http.StatusTemporaryRedirect, `POST {"a":1}`}, // 307 and 308 repeat the request
		{http.StatusPermanentRedirect, `POST {"a":1}`},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.status), func(t *testing.T) {
			// Act
			attempts, err := newClient(t, defaultOptions()).Do(context.Background(), Request{
				Method: http.MethodPost, URL: srv.URL + "/r/" + strconv.Itoa(tt.status), Header: http.Header{},
				Body: BytesBody([]byte(`{"a":1}`), "application/json"),
			})

			// Assert
			a := attempts[0]
			if err != nil || a.Err != nil || a.Response.Status != 200 || len(a.Response.Redirects) != 1 || a.Response.Redirects[0].Status != tt.status {
				t.Fatalf("err %v attempt %+v", err, a)
			}
			if string(a.Response.Body) != tt.want {
				t.Errorf("the redirected request was %q, want %q", a.Response.Body, tt.want)
			}
		})
	}
}
