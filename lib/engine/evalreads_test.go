// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestBodyReads_Given_extractions_checks_and_rules_When_listed_Then_each_value_read_is_named_with_its_reader(t *testing.T) {
	// Before: nothing said which values of a response the request depended on, so a value that a check relied on looked
	// like any other.
	v := model.RequestVersion{
		Extract: []model.Extraction{
			{Name: "sku", From: "body", Path: "$.items[0].sku"},
			{Name: "rid", From: "header", Header: "X-Request-Id"},
			{Name: "all", From: "body", Path: "$.items[*].sku"},
			{Name: "word", From: "body", Regex: "out_of_(\\w+)"},
			{Name: "gone", From: "body", Path: "$.nothing"},
		},
		Assert: []string{`response.body.error.code == "out_of_stock"`, "status == 422", "body.items[0].sku != empty"},
		Outcomes: []model.Outcome{
			{Name: "success"},
			{Name: "out-of-stock", When: `body.error.code == "out_of_stock"`},
			{Name: "paused", When: "body.items[0].sku == 1", Disabled: true},
			{Name: "typo", When: "body.error =="},
		},
	}

	got := BodyReads(storedResponse(), v)

	want := []BodyRead{
		{Path: "$['items'][0]['sku']", Kind: ReadExtract, By: "sku"},
		{Path: "$['items'][0]['sku']", Kind: ReadExtract, By: "all"},
		{Path: "$['error']['code']", Kind: ReadCheck, By: `response.body.error.code == "out_of_stock"`},
		{Path: "$['items'][0]['sku']", Kind: ReadCheck, By: "body.items[0].sku != empty"},
		{Path: "$['error']['code']", Kind: ReadOutcome, By: "out-of-stock"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("reads\n got %+v\nwant %+v", got, want)
	}
}

func TestBodyReads_Given_a_body_that_is_not_json_or_a_place_it_lacks_Then_nothing_is_marked(t *testing.T) {
	v := model.RequestVersion{Assert: []string{"body.missing.deeper == 1", "body.items.x == 1"}}
	text := Record{Body: Body{Text: "plain"}}

	onText := BodyReads(text, v)
	onJSON := BodyReads(storedResponse(), v)

	if len(onText) != 0 || len(onJSON) != 0 {
		t.Fatalf("text %+v json %+v", onText, onJSON)
	}
}

func TestBodyReads_Given_a_key_with_a_quote_Then_the_path_escapes_it(t *testing.T) {
	rec := Record{Body: Body{JSON: map[string]any{"it's": map[string]any{"ok": true}}}}
	v := model.RequestVersion{Extract: []model.Extraction{{Name: "ok", From: "body", Path: `$["it's"].ok`}}}

	got := BodyReads(rec, v)

	if len(got) != 1 || got[0].Path != `$['it\'s']['ok']` {
		t.Fatalf("reads %+v", got)
	}
}

func TestTryResult_should_carry_the_reads(t *testing.T) {
	v := model.RequestVersion{Extract: []model.Extraction{{Name: "sku", From: "body", Path: "$.items[0].sku"}}}

	got := TryResult(storedResponse(), StatusPassed, nil, v)

	if len(got.Reads) != 1 || got.Reads[0].By != "sku" {
		t.Fatalf("reads %+v", got.Reads)
	}
}

// XML bodies: an extraction reads one with an XML path (a path that starts with /), so a try shows what it takes.
// A check has no XML path in the expression language: it reads an XML body as text (body contains …).
func xmlResponse() Record {
	text := `<?xml version="1.0"?><order id="o-7"><item sku="A1">Tea</item><item sku="B2">Mug</item></order>`
	return Record{Status: 200, Body: Body{Text: text, ContentType: "application/xml"}}
}

func TestTryResult_Given_an_xml_body_When_extracting_with_an_xml_path_Then_the_value_is_found(t *testing.T) {
	v := model.RequestVersion{
		Extract: []model.Extraction{
			{Name: "id", From: "body", Path: "/order/@id"},
			{Name: "first", From: "body", Path: "/order/item[1]/@sku"},
			{Name: "all", From: "body", Path: "//item/@sku"},
			{Name: "none", From: "body", Path: "/order/missing"},
		},
		Assert: []string{`body contains "<item sku=\"A1\">"`},
	}

	got := TryResult(xmlResponse(), StatusPassed, nil, v)

	if !got.Extracts[0].Found || got.Extracts[0].Value != "o-7" || !got.Extracts[1].Found || got.Extracts[1].Value != "A1" {
		t.Fatalf("extracts %+v", got.Extracts)
	}
	if list, _ := got.Extracts[2].Value.([]any); !got.Extracts[2].Found || len(list) != 2 {
		t.Fatalf("a path that matches twice is a list: %+v", got.Extracts[2])
	}
	if got.Extracts[3].Found || got.Extracts[3].Note == "" {
		t.Fatalf("a path with no match says why: %+v", got.Extracts[3])
	}
	if got.Checks[0].Verdict != CheckPassed {
		t.Fatalf("check %+v", got.Checks[0])
	}
	if len(got.Reads) != 0 {
		t.Fatalf("an XML body has no JSON values to mark: %+v", got.Reads)
	}
}
