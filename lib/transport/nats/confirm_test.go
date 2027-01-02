// SPDX-License-Identifier: Apache-2.0

package nats_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/nats"
)

func TestRun_Given_a_named_consumer_to_confirm_When_one_is_not_confirmed_Then_the_next_run_gets_it_again(t *testing.T) {
	// Before: a message was acknowledged as it was pulled, so one that could not be sent on was never offered again.
	url := startServer(t, nil)
	js := makeStream(t, url, "ORDERS", "orders.>")
	for i := 1; i <= 3; i++ {
		if _, err := js.Publish(t.Context(), "orders.placed", []byte(fmt.Sprint("m", i))); err != nil {
			t.Fatal(err)
		}
	}
	op := transport.Operation{
		Server: url, Channel: "orders.placed", Binding: map[string]string{"stream": "ORDERS", "consumer": "c1", "deliver": "all"},
		Receive: &transport.Receive{Count: 2, Timeout: 5 * time.Second, Confirm: func([]transport.Message) []bool { return []bool{false, true} }},
	}

	first, err1 := nats.New().Run(t.Context(), op)
	op.Receive = &transport.Receive{Count: 2, Timeout: 5 * time.Second}
	second, err2 := nats.New().Run(t.Context(), op)

	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if got := bodies(first.Received); !slices.Equal(got, []string{"m1", "m2"}) {
		t.Fatalf("first %v", got)
	}
	again := bodies(second.Received)
	slices.Sort(again)
	if !slices.Equal(again, []string{"m1", "m3"}) {
		t.Fatalf("second %v, want the unconfirmed m1 and the never taken m3", again)
	}
}
