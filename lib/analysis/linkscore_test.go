// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestScoreLink_Given_only_a_common_name_matching_When_scored_Then_it_is_weak(t *testing.T) {
	// Arrange
	target := model.Request{Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/pets/{{id}}"}}}
	source := model.Request{Path: "b", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/owners"}}}

	// Act
	score, reasons := ScoreLink("id", target, SourceField{Name: "id"}, source, false)

	// Assert
	if BandOf(score) != "weak" || len(reasons) != 1 {
		t.Fatalf("score %d, reasons %v", score, reasons)
	}
}
