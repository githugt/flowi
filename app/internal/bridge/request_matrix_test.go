// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func passed(status int) *vmtest.Sending {
	return &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: status}}}
}

func TestRequestMatrix_Given_the_request_has_unsaved_edits_Then_it_is_refused_and_nothing_is_sent(t *testing.T) {
	// Arrange
	reqs, node, b := openChecksRequest(t)
	reqs.SetURL(node, "{{env.base_url}}/changed") // an edit that is not saved: a matrix sends the file on disk

	// Act
	_, err := reqs.RunMatrix(node, []bridge.MatrixDimView{{Name: "env", Values: []string{"local"}}})
	_, choicesErr := reqs.MatrixChoices(node)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "save the request first") || choicesErr == nil || len(b.SendOpts) != 0 {
		t.Fatalf("run %v, choices %v, sends %d", err, choicesErr, len(b.SendOpts))
	}
}

func TestRequestMatrix_Given_the_request_is_not_open_Then_it_says_so(t *testing.T) {
	reqs, _, b := openChecksRequest(t)

	_, runErr := reqs.RunMatrix("r:nowhere", []bridge.MatrixDimView{{Name: "env", Values: []string{"local"}}})
	_, choicesErr := reqs.MatrixChoices("r:nowhere")

	if runErr == nil || choicesErr == nil || !strings.Contains(runErr.Error(), "not open") || len(b.SendOpts) != 0 {
		t.Fatalf("run %v, choices %v, sends %d", runErr, choicesErr, len(b.SendOpts))
	}
}

func TestRequestMatrix_Given_it_is_cancelled_midway_Then_the_cells_that_ran_come_back_marked_cancelled(t *testing.T) {
	// Arrange
	reqs, node, b := openChecksRequest(t)
	sent := 0
	b.SendFor = func(flowi.SendOptions) (*vmtest.Sending, error) {
		sent++
		if sent == 2 {
			reqs.CancelMatrix(node) // the person pressed Cancel while the second cell was running
		}
		return passed(200), nil
	}

	// Act
	got, err := reqs.RunMatrix(node, []bridge.MatrixDimView{{Name: "env", Values: []string{"local", "staging", "prod", "dev"}}})

	// Assert
	if err != nil || !got.Cancelled || got.Total != 4 || len(got.Cells) != 2 || got.Passed != 2 || sent != 2 {
		t.Fatalf("matrix %+v err %v sent %d", got, err, sent)
	}
}

func TestRequestMatrix_Given_one_is_already_running_Then_a_second_for_the_same_request_is_refused(t *testing.T) {
	// Arrange
	reqs, node, b := openChecksRequest(t)
	var second error
	b.SendFor = func(flowi.SendOptions) (*vmtest.Sending, error) {
		_, second = reqs.RunMatrix(node, []bridge.MatrixDimView{{Name: "env", Values: []string{"local"}}})
		return passed(200), nil
	}

	// Act
	_, first := reqs.RunMatrix(node, []bridge.MatrixDimView{{Name: "env", Values: []string{"local"}}})

	// Assert
	if first != nil || second == nil || !strings.Contains(second.Error(), "already running") {
		t.Fatalf("first %v second %v", first, second)
	}
}

func TestRequestMatrix_Given_a_cell_cannot_send_or_fails_Then_it_says_why_and_the_other_cells_still_run(t *testing.T) {
	// Arrange
	reqs, node, b := openChecksRequest(t)
	b.SendFor = func(o flowi.SendOptions) (*vmtest.Sending, error) {
		switch o.Env {
		case "staging":
			return nil, errors.New("no such environment")
		case "prod":
			return &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Record: &engine.Record{Status: 500}}}, nil
		}
		return passed(200), nil
	}

	// Act
	got, err := reqs.RunMatrix(node, []bridge.MatrixDimView{{Name: "env", Values: []string{"local", "staging", "prod"}}})

	// Assert
	if err != nil || len(got.Cells) != 3 || got.Passed != 1 {
		t.Fatalf("matrix %+v err %v", got, err)
	}
	if got.Cells[1].Status != "error" || !strings.Contains(got.Cells[1].Why, "no such environment") || got.Cells[2].Status != "failed" {
		t.Errorf("cells %+v", got.Cells)
	}
}

func TestRequestMatrix_Given_more_cells_than_the_limit_or_a_repeated_dimension_Then_it_is_refused_before_anything_is_sent(t *testing.T) {
	reqs, node, b := openChecksRequest(t)
	many := make([]string, 0, 11)
	for i := range 11 {
		many = append(many, string(rune('a'+i)))
	}
	tests := map[string][]bridge.MatrixDimView{
		"no dimension":               {},
		"a dimension without values": {{Name: "env"}},
		"a name used twice":          {{Name: "env", Values: []string{"local"}}, {Name: "env", Values: []string{"staging"}}},
		"too many cells":             {{Name: "env", Values: many}, {Name: "with.id", Values: many}, {Name: "overlay", Values: many}},
	}
	for name, dims := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := reqs.RunMatrix(node, dims)

			if err == nil || len(b.SendOpts) != 0 {
				t.Fatalf("err %v, sends %d", err, len(b.SendOpts))
			}
		})
	}
}
