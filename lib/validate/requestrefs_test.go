// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func cleanupNode(id, request string) model.Node {
	return model.Node{ID: id, Type: "cleanup", Params: []model.Field{{Key: "request", Value: request}}}
}

// Before: a cleanup step could name a request that did not exist; the run found out when it reached the step, after it
// had created what the cleanup was meant to remove.
func TestValidate_Given_a_cleanup_step_naming_no_request_Then_FLW_RUN_036_at_its_request_field(t *testing.T) {
	// Arrange
	f := newFixture(t)
	c := f.collection("app")
	f.flow(&c, "checkout", cleanupNode("undo", "orders/delete"))

	// Act
	got := Validate(Target{Collections: []model.Collection{c}})

	// Assert
	d := only(t, got, diag.CodeRunStepRequestUnknown)
	if !strings.HasSuffix(d.Path, "request") || d.Args["request"] != "orders/delete" {
		t.Errorf("path %q, request %q", d.Path, d.Args["request"])
	}
}

func TestValidate_Given_a_cleanup_step_naming_a_request_or_a_template_Then_nothing_is_reported(t *testing.T) {
	// Arrange
	f := newFixture(t)
	c := f.collection("app")
	c.Requests = append(c.Requests, model.Request{Meta: model.Meta{ID: "R1", Name: "Delete"}, Path: "orders/delete"})
	f.flow(&c, "checkout", cleanupNode("a", "orders/delete"), cleanupNode("b", "{{vars.undo}}"))

	// Act
	got := Validate(Target{Collections: []model.Collection{c}})

	// Assert
	for _, d := range got {
		if d.Code == diag.CodeRunStepRequestUnknown {
			t.Errorf("unexpected %+v", d)
		}
	}
}

func paginateNode(id string, params ...any) model.Node {
	n := model.Node{ID: id, Type: "paginate"}
	for i := 0; i < len(params); i += 2 {
		n.Params = append(n.Params, model.Field{Key: params[i].(string), Value: params[i+1]})
	}
	return n
}

// Before: a paginate step with no way to find the next page ran one page and stopped without saying why.
func TestValidate_Given_a_paginate_step_in_cursor_style_without_next_Then_FLW_NODE_004_names_next(t *testing.T) {
	// Arrange
	f := newFixture(t)
	c := f.collection("app")
	c.Requests = append(c.Requests, model.Request{Meta: model.Meta{ID: "R1", Name: "List"}, Path: "orders/list"})
	f.flow(&c, "walk", paginateNode("cursor", "request", "orders/list", "items", "{{page.body.data}}"),
		paginateNode("offset", "request", "orders/list", "items", "{{page.body.data}}", "style", "offset"))

	// Act
	got := Validate(Target{Collections: []model.Collection{c}})

	// Assert: the default style needs next, offset does not
	var missing []string
	for _, d := range got {
		if d.Code == diag.CodeNodeMissingField {
			missing = append(missing, d.Args["field"]+" at "+d.Path)
		}
	}
	if len(missing) != 1 || !strings.HasPrefix(missing[0], "next at ") || !strings.Contains(missing[0], "[0]") {
		t.Fatalf("missing %v", missing)
	}
}

func TestValidate_Given_a_paginate_step_naming_no_request_Then_FLW_RUN_036(t *testing.T) {
	f := newFixture(t)
	c := f.collection("app")
	f.flow(&c, "walk", paginateNode("w", "request", "orders/list", "items", "{{page.body.data}}", "next", "{{page.body.next}}"))

	got := Validate(Target{Collections: []model.Collection{c}})

	if d := only(t, got, diag.CodeRunStepRequestUnknown); d.Args["request"] != "orders/list" || d.Args["node"] != "w" {
		t.Errorf("diag %+v", d)
	}
}
