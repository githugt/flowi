// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

func TestOrderDesk_Given_four_sends_When_answered_Then_the_third_fails_and_the_rest_pass(t *testing.T) {
	var d orderDesk
	var got []engine.Status
	var codes []int

	for i := 0; i < 4; i++ {
		rec, status := d.answer(engine.Record{Status: 201})
		got, codes = append(got, status), append(codes, rec.Status)
	}

	want := []engine.Status{engine.StatusPassed, engine.StatusPassed, engine.StatusFailed, engine.StatusPassed}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("send %d: status %q, want %q", i+1, got[i], want[i])
		}
	}
	if codes[2] != 503 || codes[3] != 201 {
		t.Fatalf("status codes %v: the third should be 503 and the fourth 201 again", codes)
	}
}

func TestOrderDesk_Given_two_sends_When_answered_Then_the_id_differs_and_the_order_is_paid_with_a_discount(t *testing.T) {
	var d orderDesk

	first, _ := d.answer(engine.Record{Status: 201})
	second, _ := d.answer(engine.Record{Status: 201})

	a, b := first.Body.Parsed().(map[string]any), second.Body.Parsed().(map[string]any)
	if a["id"] == b["id"] {
		t.Fatalf("both sends answered with id %v: an id that never changes cannot be ignored", a["id"])
	}
	if a["status"] != "pending" || b["status"] != "paid" || b["discount"] != 4 {
		t.Fatalf("first %v, second %v", a, b)
	}
	if first.Body.Size == 0 {
		t.Fatal("the body has no size")
	}
}
