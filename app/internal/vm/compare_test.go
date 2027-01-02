// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

// Before: nothing compared two different requests, pasted text, or list items by their id.

func response(status string, body any, headers ...engine.Header) CompareSide {
	return CompareSide{Title: "Saved send", Sub: "GET /orders", Root: "body", Status: status, Headers: headers, Value: body}
}

func rowsText(v CompareView) string {
	var out []string
	for _, r := range v.Rows {
		out = append(out, r.Kind+" "+r.Path+" "+r.Old+">"+r.New)
	}
	return strings.Join(out, "\n")
}

func TestCompareSides_Given_two_responses_When_compared_Then_status_headers_and_keyed_items_are_listed(t *testing.T) {
	// Arrange
	a := response("200 OK", map[string]any{"orders": []any{map[string]any{"id": "A-1", "total": 89.9}, map[string]any{"id": "A-0", "total": 1.0}}},
		engine.Header{Name: "Cache-Control", Value: "no-store"}, engine.Header{Name: "Date", Value: "then"}, engine.Header{Name: "Set-Cookie", Value: "s=abc123"})
	b := response("200 OK", map[string]any{"orders": []any{map[string]any{"id": "A-7", "total": 12.0}, map[string]any{"id": "A-1", "total": 98.89}}},
		engine.Header{Name: "Cache-Control", Value: "max-age=60"}, engine.Header{Name: "Date", Value: "now"})

	// Act
	v := CompareSides(a, b, CompareOptions{})

	// Assert
	want := "same status 200 OK>200 OK\nchanged headers.cache-control no-store>max-age=60\n" +
		"changed body.orders[id=A-1].total 89.9>98.89\nremoved body.orders[id=A-0] {\"id\":\"A-0\",\"total\":1}>\nadded body.orders[id=A-7] >{\"id\":\"A-7\",\"total\":12}"
	if got := rowsText(v); got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
	if v.Changed != 2 || v.OnlyA != 1 || v.OnlyB != 1 || v.List != "orders" || v.Key != "id" {
		t.Errorf("counts %+v", v)
	}
	if strings.Contains(v.Markdown, "abc123") || !strings.Contains(v.Markdown, "| body.orders[id=A-1].total | 89.9 | 98.89 |") {
		t.Errorf("markdown = %q", v.Markdown)
	}
}

func TestCompareSides_Given_ignored_places_When_compared_Then_they_are_counted_and_named(t *testing.T) {
	// Arrange
	a := response("200 OK", map[string]any{"at": "1", "v": 1.0}, engine.Header{Name: "Etag", Value: "a"})
	b := response("201 Created", map[string]any{"at": "2", "v": 1.0}, engine.Header{Name: "Etag", Value: "b"})

	// Act
	v := CompareSides(a, b, CompareOptions{Ignore: []string{"$.at", "header:etag", "status"}})

	// Assert
	if len(v.Rows) != 0 || v.Ignored != 3 || v.Left[0].Name != "body.at" || v.Left[1].Name != "headers.etag" {
		t.Errorf("rows %q ignored %d left %+v", rowsText(v), v.Ignored, v.Left)
	}
}

func TestCompareSides_Given_pasted_texts_When_compared_Then_lines_are_listed_and_credentials_hidden(t *testing.T) {
	// Arrange
	a := PastedSide("password=abc123&n=1")
	b := PastedSide("password=def456&n=2")

	// Act
	v := CompareSides(a, b, CompareOptions{})

	// Assert
	if len(v.Rows) == 0 || strings.Contains(rowsText(v), "abc123") || strings.Contains(rowsText(v), "def456") {
		t.Errorf("rows %q", rowsText(v))
	}
}

func TestCompareSides_Given_pasted_JSON_When_everything_is_asked_for_Then_equal_places_are_listed(t *testing.T) {
	// Act
	v := CompareSides(PastedSide(`{"a":1,"b":2}`), PastedSide(`{"a":1,"b":3}`), CompareOptions{All: true})

	// Assert
	if got := rowsText(v); got != "same a 1>1\nchanged b 2>3" {
		t.Errorf("rows %q", got)
	}
}
