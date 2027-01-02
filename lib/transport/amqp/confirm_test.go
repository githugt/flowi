// SPDX-License-Identifier: Apache-2.0

package amqp

import (
	"slices"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
)

func TestRun_Given_a_receive_to_confirm_When_one_is_not_confirmed_Then_only_the_others_are_acknowledged(t *testing.T) {
	// Before: every message was acknowledged as it was handed over, so one that could not be sent on was gone.
	// Arrange
	broker := startFakeBroker(t, "q")
	for _, b := range []string{"one", "skip", "two", "three"} {
		broker.seed("q", fakeMsg{body: []byte(b)})
	}
	o := op(broker, "q", map[string]string{"queue": "q"})
	var asked []string
	var ackedWhenAsked int
	o.Receive = &transport.Receive{Count: 2, Timeout: 5 * time.Second,
		Match: func(m transport.Message) (bool, error) { return string(m.Body) != "skip", nil },
		Confirm: func(kept []transport.Message) []bool {
			asked = bodies(kept)
			_, ackedWhenAsked, _ = broker.stats()
			return []bool{false, true}
		}}

	// Act
	res, err := New().Run(t.Context(), o)
	broker.waitClosed(t)

	// Assert
	if err != nil || len(res.Received) != 2 || !slices.Equal(asked, []string{"one", "two"}) || ackedWhenAsked != 0 {
		t.Fatalf("err %v received %v asked %v acked before asking %d", err, bodies(res.Received), asked, ackedWhenAsked)
	}
	_, acks, _ := broker.stats()
	if left := broker.queueBodies("q"); acks != 1 || !slices.Equal(left, []string{"one", "skip", "three"}) {
		t.Fatalf("acks %d, queue %v: only the confirmed message is consumed", acks, left)
	}
}
