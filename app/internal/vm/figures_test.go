// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

func TestTookText_should_pick_the_unit_that_reads_best(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   time.Duration
		want string
	}{
		{"nothing measured", 0, ""},
		{"microseconds", 820 * time.Microsecond, "820 µs"},
		{"milliseconds", 142 * time.Millisecond, "142 ms"},
		{"just under a second", 999 * time.Millisecond, "999 ms"},
		{"seconds", 1240 * time.Millisecond, "1.24 s"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := TookText(tc.in)

			if got != tc.want {
				t.Errorf("TookText(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestSizeText_should_scale_bytes_and_show_an_empty_body(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   int64
		want string
	}{
		{"unknown", -1, ""},
		{"empty", 0, "0 B"},
		{"bytes", 512, "512 B"},
		{"kilobytes", 1234, "1.2 KB"},
		{"megabytes", 3_400_000, "3.4 MB"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := SizeText(tc.in)

			if got != tc.want {
				t.Errorf("SizeText(%d) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestResponseDetailOf_Given_a_compressed_redirected_http2_response_Then_the_rows_name_each_fact(t *testing.T) {
	rec := &engine.Record{Proto: "HTTP/2.0", Redirects: []engine.Hop{{Status: 301, URL: "/a", Location: "/b"}, {Status: 302, URL: "/b", Location: "/c"}}}
	rec.Body.Encoding, rec.Body.RawSize, rec.Body.Size = "br", 3000, 40300

	got := ResponseDetailOf(rec, "21:44:14", "saved earlier")

	// Before: one line, "HTTP/2 · br 3.0 KB → 40.3 KB · 2 redirects", that did not say which size was which.
	if got.Proto != "HTTP/2" || got.Encoding != "br" || got.Redirects != "2 redirects" {
		t.Fatalf("strip facts: %+v", got)
	}
	want := map[string]string{
		"Protocol":    "HTTP/2",
		"Compression": "Brotli (br)",
		"On the wire": "3.0 KB",
		"Unpacked":    "40.3 KB (13× smaller on the wire)",
		"Redirects":   "2 redirects",
		"Received":    "21:44:14 saved earlier",
	}
	if len(got.Rows) != len(want) {
		t.Fatalf("rows: %+v", got.Rows)
	}
	for _, r := range got.Rows {
		if want[r.Label] != r.Value || r.Hint == "" {
			t.Errorf("row %q = %q (hint %q), want %q with a hint", r.Label, r.Value, r.Hint, want[r.Label])
		}
	}
}

func TestResponseDetailOf_Given_an_uncompressed_response_Then_the_size_is_one_row_and_there_is_no_encoding(t *testing.T) {
	rec := &engine.Record{Proto: "HTTP/1.1"}
	rec.Body.Size = 10

	got := ResponseDetailOf(rec, "", "")

	if got.Proto != "HTTP/1.1" || got.Encoding != "" || got.Redirects != "" {
		t.Fatalf("strip facts: %+v", got)
	}
	if len(got.Rows) != 2 || got.Rows[1].Label != "Body size" || got.Rows[1].Value != "10 B" {
		t.Fatalf("rows: %+v", got.Rows)
	}
}

func TestResponseDetailOf_Given_no_record_or_a_grpc_call_Then_there_is_nothing_to_say(t *testing.T) {
	for _, rec := range []*engine.Record{nil, {Kind: engine.KindGRPC, Proto: "HTTP/2.0"}} {
		if got := ResponseDetailOf(rec, "10:00:00", ""); got.Proto != "" || len(got.Rows) != 0 || got.Rows == nil {
			t.Fatalf("got %+v", got)
		}
	}
}

func TestRedirectLines_Given_hops_Then_each_is_a_line_and_forwarded_credentials_are_flagged(t *testing.T) {
	rec := &engine.Record{Redirects: []engine.Hop{{Status: 301, URL: "/a", Location: "/b"}, {Status: 307, URL: "/b", Location: "https://other/c", Forwarded: []string{"Authorization"}}}}

	got := RedirectLines(rec)

	if len(got) != 2 || got[0] != "301 /a → /b" || got[1] != "307 /b → https://other/c (credentials forwarded: Authorization)" {
		t.Fatalf("got %q", got)
	}
}
