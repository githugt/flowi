// SPDX-License-Identifier: Apache-2.0

package har_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/importers/har"
)

// Before: a HAR could be turned into requests, but not read or tried against another host.

const viewed = `{"log":{"entries":[
 {"startedDateTime":"2027-01-02T09:00:01.000Z","time":2400,"timings":{"wait":2300},
  "request":{"method":"post","url":"https://shop.example.com/api/refund?access_token=abc123&id=7",
   "headers":[{"name":":authority","value":"shop.example.com"},{"name":"Authorization","value":"Bearer abc123"},{"name":"Content-Type","value":"application/json"}],
   "postData":{"mimeType":"application/json","text":"{\"password\":\"abc123\",\"amount\":5}"}},
  "response":{"status":500,"headers":[{"name":"Set-Cookie","value":"sid=abc123"}],"content":{"mimeType":"application/json","text":"{\"error\":\"down\"}"}}},
 {"startedDateTime":"2027-01-02T09:00:00.000Z","time":12,
  "request":{"method":"GET","url":"https://shop.example.com/api/session?token=abc123&page=1","headers":[{"name":"Authorization","value":"Bearer abc123"},{"name":"X-Trace","value":"t1"}]},
  "response":{"status":200,"content":{"mimeType":"application/json","text":"{}"}}},
 {"startedDateTime":"2027-01-02T09:00:02.000Z","time":3,"_resourceType":"image",
  "request":{"method":"GET","url":"https://shop.example.com/logo.png","headers":[]},
  "response":{"status":200,"content":{"mimeType":"image/png","text":"iVBORw0KGgo=","encoding":"base64"}}}
]}}`

func TestRead_Given_a_file_with_credentials_When_read_Then_none_of_them_is_kept(t *testing.T) {
	// Act
	calls, diags := har.Read([]byte(viewed), "x.har")

	// Assert
	if len(diags) != 0 || len(calls) != 3 {
		t.Fatalf("calls %d, %v", len(calls), diags)
	}
	if calls[0].Method != "GET" || calls[1].Status != 500 || calls[1].Path != "/api/refund?access_token="+har.Masked+"&id=7" {
		t.Errorf("order or path wrong: %s %d %q", calls[0].Method, calls[1].Status, calls[1].Path)
	}
	for _, c := range calls {
		all := c.URL + c.Path + c.RequestBody + c.ResponseBody
		for _, h := range append(append([]har.Header{}, c.RequestHeaders...), c.ResponseHeaders...) {
			all += h.Name + h.Value
		}
		if strings.Contains(all, "abc123") || strings.Contains(all, ":authority") {
			t.Errorf("a credential or pseudo-header is left: %q", all)
		}
	}
	if !calls[2].Asset || !calls[2].Binary || calls[0].Asset {
		t.Errorf("asset flags wrong: %+v", calls[2])
	}
}

func TestReplay_Given_recorded_calls_When_sent_to_my_host_Then_only_reads_go_and_no_recorded_credential(t *testing.T) {
	// Arrange
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.String()+" auth="+r.Header.Get("Authorization")+" trace="+r.Header.Get("X-Trace")+string(body))
		mu.Unlock()
		w.WriteHeader(http.StatusTeapot)
	}))
	defer srv.Close()
	calls, _ := har.Read([]byte(viewed), "x.har")

	// Act
	got, err := har.Replay(context.Background(), nil, calls, har.ReplayOptions{Base: srv.URL + "/v2"})

	// Assert
	if err != nil || len(got) != 1 || got[0].Status != http.StatusTeapot || got[0].Index != 0 {
		t.Fatalf("results %+v, %v", got, err)
	}
	if len(seen) != 1 || seen[0] != "GET /v2/api/session?page=1 auth= trace=t1" {
		t.Errorf("sent %q", seen)
	}
}

func TestReplay_Given_writes_ticked_and_my_authorization_When_sent_Then_mine_is_used(t *testing.T) {
	// Arrange
	var mu sync.Mutex
	var auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Method+" "+r.Header.Get("Authorization"))
		mu.Unlock()
	}))
	defer srv.Close()
	calls, _ := har.Read([]byte(viewed), "x.har")

	// Act
	got, err := har.Replay(context.Background(), nil, calls, har.ReplayOptions{Base: srv.URL, Authorization: "Bearer mine", Writes: true})

	// Assert
	if err != nil || len(got) != 2 {
		t.Fatalf("results %+v, %v", got, err)
	}
	if strings.Join(auths, ",") != "GET Bearer mine,POST Bearer mine" {
		t.Errorf("sent %q", auths)
	}
}

func TestReplay_Given_an_address_without_a_scheme_When_sent_Then_it_says_what_one_looks_like(t *testing.T) {
	// Act
	_, err := har.Replay(context.Background(), nil, nil, har.ReplayOptions{Base: "localhost:8080"})

	// Assert
	if err == nil || !strings.Contains(err.Error(), "http://") {
		t.Errorf("err = %v", err)
	}
}
