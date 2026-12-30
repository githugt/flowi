// SPDX-License-Identifier: Apache-2.0

package respdocs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDocs_Lookup_should_prefer_the_exact_status_then_the_range_then_default(t *testing.T) {
	d := Docs{"200": {"application/json"}, "4XX": {"application/problem+json"}, "default": {}}
	cases := []struct {
		status int
		media  []string
		ok     bool
	}{
		{200, []string{"application/json"}, true},
		{404, []string{"application/problem+json"}, true},
		{503, []string{}, true}, // default
		{201, []string{}, true}, // default again: 2XX is not documented
	}
	for _, tc := range cases {
		got, ok := d.Lookup(tc.status)
		if ok != tc.ok || !slices.Equal(got, tc.media) && len(got)+len(tc.media) > 0 {
			t.Errorf("%d: got %v %v, want %v", tc.status, got, ok, tc.media)
		}
	}
	if _, ok := (Docs{"200": nil}).Lookup(500); ok {
		t.Error("500 is not documented without a range or a default")
	}
}

func TestMediaAllowed_should_ignore_parameters_and_honour_wildcards(t *testing.T) {
	cases := []struct {
		allowed     []string
		contentType string
		want        bool
	}{
		{[]string{"application/json"}, "application/json; charset=utf-8", true},
		{[]string{"application/json"}, "Application/JSON", true},
		{[]string{"application/json"}, "text/plain", false},
		{[]string{"application/*"}, "application/problem+json", true},
		{[]string{"*/*"}, "image/png", true},
		{nil, "application/json", false},
		{[]string{"application/json"}, "", false},
	}
	for _, tc := range cases {
		if got := MediaAllowed(tc.allowed, tc.contentType); got != tc.want {
			t.Errorf("%v vs %q: got %v", tc.allowed, tc.contentType, got)
		}
	}
}

func TestRead_should_round_trip_what_Encode_wrote_and_refuse_a_damaged_file(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pets.req.yaml")
	if err := os.MkdirAll(filepath.Join(dir, "pets.schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := Encode(Docs{"200": {"application/json"}, "404": {}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(file, "1"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(file, "2"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, ok := Read(file, "1")
	_, damaged := Read(file, "2")
	_, absent := Read(file, "3")

	if !ok || len(got) != 2 || damaged || absent {
		t.Errorf("got %v %v, damaged %v, absent %v", got, ok, damaged, absent)
	}
}

func TestValidKey_should_keep_statuses_ranges_and_default_only(t *testing.T) {
	for key, want := range map[string]bool{"200": true, "404": true, "2XX": true, "default": true, "600": false, "20": false, "2xx": false, "abc": false, "": false} {
		if got := ValidKey(key); got != want {
			t.Errorf("%q: got %v", key, got)
		}
	}
}

func TestDocs_Statuses_should_list_exact_statuses_and_ranges_in_order_and_default_last(t *testing.T) {
	d := Docs{"default": {}, "404": {}, "200": {"application/json"}, "4XX": {}, "201": {}}

	got := d.Statuses()

	if want := []string{"200", "201", "404", "4XX", "default"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if len(Docs(nil).Statuses()) != 0 {
		t.Error("no documentation should list nothing")
	}
}

func TestRead_should_say_nothing_is_kept_for_a_file_holding_null(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pets.req.yaml")
	if err := os.MkdirAll(filepath.Join(filepath.Dir(file), "pets.schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(file, "1"), []byte("null"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, ok := Read(file, "1")

	if ok || got != nil {
		t.Errorf("got %v %v", got, ok)
	}
}
