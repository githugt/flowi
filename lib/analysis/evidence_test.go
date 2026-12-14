// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

func sentRecord(request, url string, headers []engine.Header, body any) engine.Record {
	rec := engine.Record{RequestPath: request, Status: 200, Request: engine.SentRequest{Method: "GET", URL: url, Header: headers}}
	if body != nil {
		rec.Request.Body = &engine.Body{JSON: body}
	}
	return rec
}

func TestSentValues_Given_query_header_and_body_reads_When_read_Then_each_comes_from_its_own_place(t *testing.T) {
	// Arrange
	r := model.Request{Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/a"}}}
	r.Versions[0].Body.JSON = `{"order": {"ref": "{{ref}}"}, "note": "hi"}`
	rec := sentRecord("a", "https://x.test/a?page=pg_88213", []engine.Header{{Name: "X-Ref", Value: "hdr_77122"}}, map[string]any{"order": map[string]any{"ref": "bdy_55231"}, "note": "hi"})

	// Act
	got := SentValues(rec, r, "ref", []string{"query page", "header X-Ref", "body"})

	// Assert
	for _, want := range []string{"pg_88213", "hdr_77122", "bdy_55231"} {
		if !got[want] {
			t.Fatalf("missing %q in %v", want, got)
		}
	}
	if got["hi"] {
		t.Fatalf("a value the template does not read as the input: %v", got)
	}
}

func TestDistinctive_Given_values_of_different_kinds_When_asked_Then_only_rare_ones_count(t *testing.T) {
	cases := map[string]bool{"42": false, "true": false, "abc": false, "12345": true, "ord_91f3": true, "pending": true, vault.Mask: false, "": false, "----": false}
	for in, want := range cases {
		// Act
		got := Distinctive(in)

		// Assert
		if got != want {
			t.Errorf("Distinctive(%q) = %v, want %v", in, got, want)
		}
	}
}
