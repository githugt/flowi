// SPDX-License-Identifier: Apache-2.0

package secprobe

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Before: n/a. Flowi did not try an API for these mistakes.

const (
	userA = "token-of-user-a-0001"
	userB = "token-of-user-b-0002"
)

// shop is an API with mistakes on purpose.
func shop(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	known := token == userA || token == userB
	switch r.URL.Path {
	case "/safe":
		if !known {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.WriteString(w, `{"owner":"`+token[len(token)-6:]+`","request_id":"`+r.URL.RawQuery+`"}`)
	case "/order": // any signed-in user reads any order
		if !known {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"id":"7","customer":"user A"}`)
	case "/admin": // no check at all, and it repeats the origin
		if o := r.Header.Get("Origin"); o != "" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "abc123"})
		_, _ = io.WriteString(w, `{"users":[]}`)
	case "/search":
		if strings.Contains(r.URL.RawQuery, "%27") {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "Traceback (most recent call last):\n  boom")
			return
		}
		_, _ = io.WriteString(w, `[]`)
	}
}

func run(t *testing.T, url string, o Options) map[Check]Cell {
	t.Helper()
	p := New(o)
	client := &http.Client{Transport: p.Wrap(http.DefaultTransport)}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+userA)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	cells, ok := p.Cells()
	if !ok {
		t.Fatal("no cells")
	}
	out := map[Check]Cell{}
	for _, c := range cells {
		out[c.Check] = c
	}
	return out
}

func TestProber_Given_an_api_with_mistakes_When_checked_Then_each_one_is_found(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(shop))
	defer srv.Close()
	all := Options{Checks: All(), OtherToken: userB, OtherName: "other_token"}

	safe, order, admin, search := run(t, srv.URL+"/safe", all), run(t, srv.URL+"/order", all), run(t, srv.URL+"/admin", all), run(t, srv.URL+"/search?q=a", all)

	for _, c := range []Check{NoToken, Altered, Other, CORS, Headers, Leaks} {
		if safe[c].Verdict != Held {
			t.Errorf("safe %s = %s (%s)", c, safe[c].Verdict, safe[c].Why)
		}
	}
	if safe[Cookies].Verdict != None {
		t.Errorf("safe cookies %s", safe[Cookies].Verdict)
	}
	if order[Other].Verdict != Open || order[NoToken].Verdict != Held || order[Headers].Verdict != Weak {
		t.Errorf("order %+v", order)
	}
	if admin[NoToken].Verdict != Open || admin[Altered].Verdict != Open || admin[CORS].Verdict != Open || admin[Cookies].Verdict != Weak {
		t.Errorf("admin %+v", admin)
	}
	if search[Leaks].Verdict != Open {
		t.Errorf("search leaks %+v", search[Leaks])
	}
	evidence := order[Other].Finding
	if evidence.Set["Authorization"] != "Bearer {{secret.other_token}}" {
		t.Errorf("set %v", evidence.Set)
	}
	for _, cells := range []map[Check]Cell{order, admin, search} {
		for _, c := range cells {
			if c.Finding == nil {
				continue
			}
			if text := c.Finding.Sent + c.Finding.Got; strings.Contains(text, userA) || strings.Contains(text, userB) {
				t.Errorf("%s shows a token: %s", c.Check, text)
			}
		}
	}
}

func TestProber_Given_a_request_that_does_not_work_Then_the_access_checks_say_so(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer srv.Close()

	got := run(t, srv.URL, Options{Checks: []Check{NoToken, Altered}})

	if got[NoToken].Verdict != Skipped || got[Altered].Verdict != Skipped {
		t.Errorf("%+v", got)
	}
}

func TestAlteredTokens_Given_a_signed_token_Then_it_is_also_tried_unsigned(t *testing.T) {
	got := alteredTokens("Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJlLWhlcmU")

	if len(got) != 2 || !strings.HasSuffix(got[1], ".") || got[0] == "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJlLWhlcmU" {
		t.Errorf("%q", got)
	}
}

func TestEmpty_Given_an_answer_with_no_data_Then_two_users_cannot_be_told_apart(t *testing.T) {
	for body, want := range map[string]bool{"": true, `[]`: true, `{"results":[],"next":null}`: true, `{"id":"7"}`: false, `ok`: false} {
		if got := empty([]byte(body)); got != want {
			t.Errorf("empty(%q) = %v", body, got)
		}
	}
}

func TestProber_Given_only_a_kept_cookie_When_the_call_answers_without_it_Then_it_is_not_called_open(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/private" {
			if c, err := r.Cookie("session"); err != nil || c.Value != "kept" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	check := func(path string, kept []string) Cell {
		p := New(Options{Checks: []Check{NoToken}, KeptCookies: kept})
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: "session", Value: "kept"})
		res, err := (&http.Client{Transport: p.Wrap(http.DefaultTransport)}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		cells, _ := p.Cells()
		return cells[0]
	}

	public, private, written := check("/health", []string{"session"}), check("/private", []string{"session"}), check("/health", nil)

	if public.Verdict != Skipped || public.Finding != nil || private.Verdict != Held || written.Verdict != Open {
		t.Errorf("public %s, private %s, written %s", public.Verdict, private.Verdict, written.Verdict)
	}
}
