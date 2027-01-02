// SPDX-License-Identifier: Apache-2.0

package amqp10

import (
	"slices"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
)

func TestRun_Given_a_receive_to_confirm_When_one_is_not_confirmed_Then_only_the_others_are_accepted(t *testing.T) {
	// Before: every message was accepted as it arrived, so one that could not be sent on was gone.
	// Arrange
	broker := startFakeBroker(t)
	for _, body := range []string{"one", "two"} {
		broker.seed("orders", fakeMsg{body: []byte(body)})
	}
	o := opOf(broker, "orders", nil)
	var asked []string
	var acceptedWhenAsked int
	o.Receive = &transport.Receive{Count: 2, Timeout: 5 * time.Second, Confirm: func(kept []transport.Message) []bool {
		asked = bodiesOf(kept)
		_, acceptedWhenAsked = broker.stats()
		return []bool{false, true}
	}}

	// Act
	res, err := New().Run(t.Context(), o)
	broker.waitClosed(t)

	// Assert
	if err != nil || len(res.Received) != 2 || !slices.Equal(asked, []string{"one", "two"}) || acceptedWhenAsked != 0 {
		t.Fatalf("err %v received %v asked %v accepted before asking %d", err, bodiesOf(res.Received), asked, acceptedWhenAsked)
	}
	_, accepted := broker.stats()
	if left := broker.queueBodies("orders"); accepted != 1 || !slices.Equal(left, []string{"one"}) {
		t.Fatalf("accepted %d, queue %v: only the confirmed message is consumed", accepted, left)
	}
}
