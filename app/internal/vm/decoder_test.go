// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// Before: there was nowhere to paste a value from a log or a ticket and read it.

func decodeNow() time.Time { return time.Date(2027, 1, 2, 12, 10, 0, 0, time.UTC) }

func chipTexts(d Decoded) string {
	var out []string
	for _, c := range d.Chips {
		out = append(out, c.Text)
	}
	return strings.Join(out, " | ")
}

func cardTexts(d Decoded) string {
	var out []string
	for _, c := range d.Cards {
		out = append(out, c.Title+": "+c.Text)
	}
	return strings.Join(out, "\n")
}

func TestDecode_Given_an_expired_token_When_read_Then_its_parts_and_age_are_shown(t *testing.T) {
	// Arrange
	enc := base64.RawURLEncoding.EncodeToString
	token := enc([]byte(`{"alg":"HS256"}`)) + "." + enc([]byte(`{"sub":"user-42","exp":1798881000}`)) + ".c2ln"

	// Act
	d := Decode("Bearer "+token, decodeNow())

	// Assert
	if got := chipTexts(d); got != "This is a JWT | expired 3 hours ago" {
		t.Errorf("chips = %q", got)
	}
	if d.Note != "The signature is not checked." || len(d.Cards) != 2 {
		t.Fatalf("note %q, %d cards", d.Note, len(d.Cards))
	}
	if d.Cards[0].Text != `{ "alg": "HS256" }` {
		t.Errorf("header = %q", d.Cards[0].Text)
	}
	if !strings.Contains(d.Cards[1].Text, `"exp": 1798881000   // 2027-01-02 09:10 UTC`) || strings.Contains(d.Cards[1].Copy, "//") {
		t.Errorf("claims = %q, copy %q", d.Cards[1].Text, d.Cards[1].Copy)
	}
}

func TestDecode_Given_nested_encodings_When_read_Then_each_step_is_undone(t *testing.T) {
	// Arrange
	packed := DecodeExamples(decodeNow())[1].Value

	// Act
	d := Decode(packed, decodeNow())

	// Assert
	if got := chipTexts(d); got != "Base64 → gzip → JSON" {
		t.Errorf("chips = %q", got)
	}
	if len(d.Cards) != 1 || !strings.Contains(d.Cards[0].Text, `"id": "A-1041"`) {
		t.Errorf("cards = %q", cardTexts(d))
	}
}

func TestDecode_Given_one_value_of_each_kind_When_read_Then_it_is_named(t *testing.T) {
	tests := []struct{ in, chips, card string }{
		{"1798881000", "This is a time | 3 hours ago", "2027-01-02 09:10:00 UTC"},
		{"1798881000000", "This is a time | 3 hours ago", "seconds       1798881000"},
		{"2027-01-02T09:10:00Z", "This is a time | 3 hours ago", "1798881000"},
		{"429", "This is an HTTP status | the request was refused", "429 Too Many Requests\nSlow down"},
		{"a%20b%26c", "URL encoding", "a b&c"},
		{"7b2261223a317d", "Hex → JSON", `{ "a": 1 }`},
		{"aGVsbG8gd29ybGQ=", "Base64", "hello world"},
		{`"{\"a\":1}"`, "This is a JSON string", `{ "a": 1 }`},
		{"flw-run-027", "This is a Flowi code | warning", "is announced as going away"},
	}
	for _, tt := range tests {
		// Act
		d := Decode(tt.in, decodeNow())

		// Assert
		if got := chipTexts(d); got != tt.chips {
			t.Errorf("%q: chips = %q, want %q", tt.in, got, tt.chips)
		}
		if !strings.Contains(cardTexts(d), tt.card) {
			t.Errorf("%q: cards = %q, want %q in them", tt.in, cardTexts(d), tt.card)
		}
	}
}

func TestDecode_Given_ordinary_words_When_read_Then_nothing_is_invented(t *testing.T) {
	// Arrange: words that happen to be valid Base64 or hex letters
	for _, in := range []string{"password", "true", "deadbeefdead", "hello there", "1234", "FLW-NOPE-999"} {
		// Act
		d := Decode(in, decodeNow())

		// Assert
		if len(d.Cards) != 0 || len(d.Chips) != 1 || d.Chips[0].Tone != "grey" {
			t.Errorf("%q: chips %q cards %q", in, chipTexts(d), cardTexts(d))
		}
	}
}

func TestDecode_Given_nothing_When_read_Then_the_page_is_empty(t *testing.T) {
	// Act
	d := Decode("  \n ", decodeNow())

	// Assert
	if len(d.Chips) != 0 || len(d.Cards) != 0 || d.Note != "" {
		t.Errorf("got %+v", d)
	}
}

func TestDecodeExamples_Given_the_examples_When_each_is_read_Then_it_is_understood(t *testing.T) {
	for _, e := range DecodeExamples(decodeNow()) {
		// Act
		d := Decode(e.Value, decodeNow())

		// Assert
		if len(d.Cards) == 0 {
			t.Errorf("%q is offered but not read: %q", e.Value, chipTexts(d))
		}
	}
}
