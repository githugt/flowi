// SPDX-License-Identifier: Apache-2.0

package k6gen

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: names went into // comments as written, so a flow name, a file name or a step id with a line break in it put
// code into the script k6 runs.
func TestGenerate_Given_names_with_line_breaks_Then_no_part_of_them_becomes_code(t *testing.T) {
	const evil = "x\nINJECTED()\u2028INJECTED()\rINJECTED()"
	req := model.Request{ID: "r", Path: evil, Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "https://a.test", Assert: []string{"body.a == 1"}}}}
	grpc := model.Request{ID: "g", Path: evil + "g", Versions: []model.RequestVersion{{Label: "1", GRPC: &model.GRPC{}}}}
	flow := model.Flow{
		Inputs: []model.Input{{Name: evil}},
		Nodes: []model.Node{
			{ID: evil, Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "r"}}},
			{ID: evil + "g", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "g"}}},
			{ID: evil + "n", Type: "note", Params: []model.Field{{Key: "text", Value: evil}}},
			{ID: evil + "d", Type: "delay", Params: []model.Field{{Key: "duration", Value: "1s"}}},
			{ID: evil + "s", Type: "set", Values: []model.SetValue{{Name: evil, From: "jsonpath", Value: "$"}}},
			{ID: evil + "u", Type: "approve"},
		},
	}

	got := Generate(Source{Title: evil, Collection: model.Collection{Requests: []model.Request{req, grpc}}, Flow: &flow})

	for _, line := range strings.FieldsFunc(got.Script, func(r rune) bool { return r == '\n' || r == '\r' || r == '\u2028' }) {
		if strings.HasPrefix(strings.TrimSpace(line), "INJECTED") {
			t.Fatalf("a name became code:\n%s", got.Script)
		}
	}
}
