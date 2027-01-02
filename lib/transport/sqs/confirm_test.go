// SPDX-License-Identifier: Apache-2.0

package sqs_test

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/sqs"
)

func TestRun_Given_a_receive_to_confirm_When_one_is_not_confirmed_Then_it_is_returned_to_the_queue(t *testing.T) {
	// Before: every message kept was deleted when the receive ended, so one that could not be sent on was gone.
	f := startFakeSQS(t, "orders")
	f.put("orders", "one")
	f.put("orders", "two")
	op := operation(f, "orders", nil)
	op.Receive = recv(2, 10*time.Second)
	held := 0
	op.Receive.Confirm = func([]transport.Message) []bool {
		held = len(f.snapshot("orders"))
		return []bool{false, true}
	}

	res, err := sqs.New().Run(t.Context(), op)

	if err != nil || len(res.Received) != 2 || held != 2 {
		t.Fatalf("err %v, received %d, in the queue when asked %d", err, len(res.Received), held)
	}
	left := f.snapshot("orders")
	if len(left) != 1 || left[0].body != "one" || !f.visible(left[0]) {
		t.Fatalf("queue holds %+v, want only \"one\", visible again", left)
	}
}
