// SPDX-License-Identifier: Apache-2.0

package amqp

import (
	"context"
	"net"
	"time"

	amqp091 "github.com/rabbitmq/amqp091-go"

	"github.com/githugt/flowi/lib/transport"
)

// dialer is how the connection is made: the library's own dial, or, when the run is watched, one that notes the address.
// Like the library's, it bounds the handshake with a deadline that the library lifts once the connection is open.
func dialer(op transport.Operation) func(network, addr string) (net.Conn, error) {
	if op.Watch == nil {
		return amqp091.DefaultDial(dialTimeout)
	}
	dial := op.Watch.DialContext(&net.Dialer{Timeout: dialTimeout})
	return func(network, addr string) (net.Conn, error) {
		c, err := dial(context.Background(), network, addr)
		if err != nil {
			return nil, err
		}
		if err := c.SetDeadline(time.Now().Add(dialTimeout)); err != nil {
			_ = c.Close()
			return nil, err
		}
		return c, nil
	}
}
