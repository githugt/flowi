// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestRequestInputs_Given_reads_in_url_query_and_body_When_listed_Then_each_names_where_it_is_read(t *testing.T) {
	// Arrange
	v := model.RequestVersion{
		Label:  "1",
		URL:    "{{env.base}}/orders/{{orderId}}",
		Query:  []model.KeyValue{{Key: "page", Value: "{{with.page}}"}},
		Body:   model.Body{JSON: `{"user": "{{vars.userId}}", "base": "{{env.base}}"}`},
		Assert: []string{"response.status == 200 && status == vars.expected"},
	}

	// Act
	got := RequestInputs("orders.req.yaml", v)

	// Assert
	want := []RequestInput{
		{Name: "orderId", Expr: "orderId", Where: "url"},
		{Name: "page", Expr: "with.page", Where: "query page"},
		{Name: "userId", Expr: "vars.userId", Where: "body"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("inputs = %+v, want %+v", got, want)
	}
}
