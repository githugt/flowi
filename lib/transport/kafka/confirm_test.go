// SPDX-License-Identifier: Apache-2.0

package kafka_test

import (
	"slices"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/kafka"
)

func TestRun_Given_a_group_receive_to_confirm_When_one_is_not_confirmed_Then_the_group_reads_again_from_there(t *testing.T) {
	// Before: every record kept was committed when the receive ended, so one that could not be sent on was skipped.
	server := cluster(t)
	produce(t, server, "orders", "m1", "m2", "m3")
	op := transport.Operation{
		Server: server, Channel: "orders", Binding: map[string]string{"group": "g1", "offset": "earliest"},
		Receive: &transport.Receive{Count: 3, Timeout: 20 * time.Second,
			Confirm: func([]transport.Message) []bool { return []bool{true, false, true} }},
	}

	first, err1 := kafka.New().Run(t.Context(), op)
	op.Receive = &transport.Receive{Count: 2, Timeout: 20 * time.Second}
	second, err2 := kafka.New().Run(t.Context(), op)

	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if a, b := bodies(first.Received), bodies(second.Received); len(a) != 3 || !slices.Equal(b, []string{"m2", "m3"}) {
		t.Fatalf("first %v second %v", a, b)
	}
}
