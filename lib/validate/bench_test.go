// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"fmt"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// BenchmarkValidate checks a workspace of 500 requests and 100 flows of 20 steps, which the app does after each edit.
func BenchmarkValidate(b *testing.B) {
	c := model.Collection{Root: "/w", Manifest: model.Manifest{Meta: model.Meta{ID: "01JD0000000000000000000001", Name: "big"}}}
	for i := range 500 {
		c.Requests = append(c.Requests, model.Request{Meta: model.Meta{ID: model.ID(fmt.Sprintf("R%025d", i))}, Path: fmt.Sprintf("g%d/r%d", i%20, i),
			File: fmt.Sprintf("/w/requests/r%d.req.yaml", i),
			Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/x/{{id}}", Body: model.Body{JSON: `{"a": "{{a}}"}`},
				Headers: []model.KeyValue{{Key: "Accept", Value: "application/json"}},
				Extract: []model.Extraction{{Name: "token", From: "body", Path: "$.token"}}}}})
	}
	for f := range 100 {
		fl := model.Flow{Meta: model.Meta{ID: model.ID(fmt.Sprintf("F%025d", f))}, Path: fmt.Sprintf("f%d", f), File: fmt.Sprintf("/w/flows/f%d.arazzo.yaml", f)}
		for n := range 20 {
			r := c.Requests[(f*20+n)%500]
			fl.Nodes = append(fl.Nodes, model.Node{ID: fmt.Sprintf("n%d", n), Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: r.ID}, With: []model.KeyValue{{Key: "a", Value: "1"}}}})
		}
		c.Flows = append(c.Flows, fl)
	}
	t := Target{Collections: []model.Collection{c}}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		Validate(t)
	}
}
