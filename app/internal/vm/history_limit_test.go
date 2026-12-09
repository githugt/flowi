// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

func answered(body string) engine.SendResult {
	return engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Body: engine.Body{Text: body, Size: int64(len(body))}}}
}

func targetNamed(name string) flowi.RequestTarget {
	return flowi.RequestTarget{Collection: "C1", Request: model.ID(name)}
}

func sendsOf(h *vm.History, t flowi.RequestTarget) []int {
	var ids []int
	for _, ex := range h.Items() {
		if ex.Target == t {
			ids = append(ids, ex.ID)
		}
	}
	return ids
}

func TestHistory_Given_more_large_responses_than_it_holds_When_another_arrives_Then_the_oldest_are_dropped(t *testing.T) {
	// Before: every response of the session stayed in memory, so it grew with each send.
	// Arrange
	h := vm.NewHistory()
	mb := strings.Repeat("x", 1<<20)

	// Act
	for range 100 {
		h.Add(targetNamed("big"), "1", answered(mb), nil)
	}

	// Assert
	got := sendsOf(h, targetNamed("big"))
	if len(got) < 40 || len(got) > 50 || got[0] != 100 || got[len(got)-1] != 101-len(got) {
		t.Errorf("kept %d sends, ids %v: want the newest fifty megabytes' worth", len(got), got)
	}
}

func TestHistory_Given_a_full_history_When_it_drops_old_responses_Then_the_newest_two_of_each_request_stay(t *testing.T) {
	// The response on screen and the one its changes are marked against, however much others send.
	// Arrange
	h := vm.NewHistory()
	for range 3 {
		h.Add(targetNamed("quiet"), "1", answered("ok"), nil)
	}

	// Act
	huge := strings.Repeat("x", 30<<20)
	for range 4 {
		h.Add(targetNamed("huge"), "1", answered(huge), nil)
	}

	// Assert
	if got := sendsOf(h, targetNamed("quiet")); len(got) != 2 || got[0] != 3 {
		t.Errorf("quiet sends = %v, want the newest two", got)
	}
	if got := sendsOf(h, targetNamed("huge")); len(got) != 2 || got[0] != 7 {
		t.Errorf("huge sends = %v, want the newest two", got)
	}
}

func TestHistory_Given_many_tiny_responses_Then_their_number_is_bounded_too(t *testing.T) {
	// Arrange
	h := vm.NewHistory()

	// Act
	for range 700 {
		h.Add(targetNamed("ping"), "1", answered("ok"), nil)
	}

	// Assert
	if n := len(h.Items()); n != 500 || h.Items()[0].ID != 700 {
		t.Errorf("kept %d, newest %d", n, h.Items()[0].ID)
	}
}
