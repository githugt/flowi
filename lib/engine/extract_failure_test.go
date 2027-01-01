// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func TestSend_Given_an_extract_finds_nothing_in_the_response_Then_the_send_fails_naming_the_value_and_keeps_the_response(t *testing.T) {
	// Arrange
	f := newFixture(t)
	v := get("/echo/x")
	v.Extract = []model.Extraction{{Name: "token", From: "body", Path: "$.no.such.field"}}
	r := f.addRequest("x", v)

	// Act
	res, _ := f.send(f.input(r))

	// Assert
	if res.Status != StatusFailed || !hasCode(res.Diags, diag.CodeRunExtractEmpty) || !strings.Contains(res.Diags.Err().Error(), `"token"`) {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if res.Record == nil || res.Record.Status != 200 {
		t.Errorf("the response the person needs to see is gone: %+v", res.Record)
	}
}

// Kept values are held in memory in the clear, so a value that holds a secret is not kept.
func TestSend_Given_an_extract_with_keep_reads_a_secret_from_the_response_Then_it_is_not_kept_and_the_send_fails(t *testing.T) {
	// Arrange
	f := newFixture(t)
	f.saved = NewSaved()
	v := get("/echo-secret")
	v.Headers = []model.KeyValue{{Key: "X-A", Value: "{{secret.password}}"}} // reading the secret makes the run mask it
	v.Extract = []model.Extraction{{Name: "leaked", From: "body", Regex: "you sent (.*)", Keep: model.KeepCollection}}
	r := f.addRequest("x", v)

	// Act
	res, _ := f.send(f.input(r))

	// Assert
	if res.Status != StatusFailed || !strings.Contains(res.Diags.Err().Error(), "not kept") {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	for _, kept := range f.saved.List(f.coll().Manifest.ID, r.ID) {
		if kept.Name == "leaked" {
			t.Errorf("the secret was kept: %+v", kept)
		}
	}
}
